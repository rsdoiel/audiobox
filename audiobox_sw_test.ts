// htdocs/sw.js run against a fake browser: its cache, its network and its events.
import { assert, assertEquals } from "@std/assert";

const SHELL = [
  "/",
  "/module/audiobox.js",
  "/manifest.webmanifest",
  "/favicon-32.png",
  "/apple-touch-icon.png",
  "/icon-192.png",
  "/icon-512.png",
  "/icon-maskable-512.png",
];

interface Net {
  up: boolean;
  /** What the server now answers for a path. */
  body: (path: string) => string;
  status: number;
  asked: string[];
}

async function worker(origin = "https://harvey.local:8443", version = "1.0.0", stores = new Map<string, Map<string, string>>()) {
  const net: Net = { up: true, status: 200, asked: [], body: (p) => `${version} ${p}` };
  const pathOf = (r: string | Request) => new URL(typeof r === "string" ? r : r.url, origin).pathname;
  const fetcher = (r: string | Request) => {
    net.asked.push(pathOf(r));
    return net.up
      ? Promise.resolve(new Response(net.body(pathOf(r)), { status: net.status }))
      : Promise.reject(new TypeError("NetworkError"));
  };
  const open = (name: string) => {
    const s = stores.get(name) ?? new Map<string, string>();
    stores.set(name, s);
    return Promise.resolve({
      match: (r: string | Request) => {
        const b = s.get(pathOf(r));
        return Promise.resolve(b === undefined ? undefined : new Response(b));
      },
      put: async (r: string | Request, resp: Response) => void s.set(pathOf(r), await resp.text()),
    });
  };
  const caches = {
    open,
    keys: () => Promise.resolve([...stores.keys()]),
    delete: (name: string) => Promise.resolve(stores.delete(name)),
  };
  const handlers = new Map<string, (e: unknown) => void>();
  const self = {
    location: new URL(origin),
    addEventListener: (type: string, fn: (e: unknown) => void) => handlers.set(type, fn),
    skipWaiting: () => Promise.resolve(),
    clients: { claim: () => Promise.resolve() },
  };
  const src = (await Deno.readTextFile(new URL("./htdocs/sw.js", import.meta.url)))
    .replaceAll("__AUDIOBOX_VERSION__", version);
  new Function("self", "caches", "fetch", src)(self, caches, fetcher);

  const lifecycle = async (type: string) => {
    const waits: Promise<unknown>[] = [];
    handlers.get(type)!({ waitUntil: (p: Promise<unknown>) => waits.push(p) });
    await Promise.all(waits);
  };
  /** get sends a request through the worker; null when it is left alone. */
  const get = async (path: string, mode = "no-cors", method = "GET") => {
    let answer: Promise<Response> | null = null;
    handlers.get("fetch")!({
      request: { url: origin + path, mode, method },
      respondWith: (r: Promise<Response>) => answer = r,
    });
    return answer === null ? null : await (answer as Promise<Response>);
  };
  return {
    net,
    stores,
    get,
    start: async () => {
      await lifecycle("install");
      await lifecycle("activate");
    },
  };
}

Deno.test("sw - the player's files are kept on install, under the version", async () => {
  const w = await worker();
  await w.start();
  assertEquals([...w.stores.keys()], ["audiobox-shell-1.0.0"]);
  assertEquals([...w.stores.get("audiobox-shell-1.0.0")!.keys()].sort(), [...SHELL].sort());
});

Deno.test("sw - with the server gone, the page and its files still come", async () => {
  const w = await worker();
  await w.start();
  w.net.up = false;
  const page = await w.get("/", "navigate");
  assertEquals(await page!.text(), "1.0.0 /");
  assertEquals(await (await w.get("/module/audiobox.js"))!.text(), "1.0.0 /module/audiobox.js");
});

Deno.test("sw - the server is asked first, and what it gives is kept", async () => {
  const w = await worker();
  await w.start();
  w.net.body = () => "rebuilt";
  assertEquals(await (await w.get("/module/audiobox.js"))!.text(), "rebuilt");
  w.net.up = false;
  assertEquals(await (await w.get("/module/audiobox.js"))!.text(), "rebuilt");
});

Deno.test("sw - a refusal from the server is passed on and not kept", async () => {
  const w = await worker();
  await w.start();
  w.net.status = 403;
  w.net.body = () => "refused";
  assertEquals((await w.get("/", "navigate"))!.status, 403);
  w.net.up = false;
  assertEquals(await (await w.get("/", "navigate"))!.text(), "1.0.0 /");
});

Deno.test("sw - a new version drops the old copies and no other cache", async () => {
  const stores = new Map([["saved-music", new Map<string, string>()]]);
  await (await worker(undefined, "1.0.0", stores)).start();
  await (await worker(undefined, "1.1.0", stores)).start();
  assertEquals([...stores.keys()].sort(), ["audiobox-shell-1.1.0", "saved-music"]);
});

Deno.test("sw - the API, writes and other pages' files are left alone", async () => {
  const w = await worker();
  await w.start();
  assertEquals(await w.get("/api/status"), null);
  assertEquals(await w.get("/api/audio/x"), null);
  assertEquals(await w.get("/", "navigate", "POST"), null);
  assertEquals(await w.get("/albums.md"), null);
});

Deno.test("sw - another page, offline, is not answered with the player", async () => {
  const w = await worker();
  await w.start();
  w.net.up = false;
  const r = await w.get("/albums.md", "navigate");
  assertEquals(r!.status, 503);
  assert((await r!.text()).includes("audiobox is not running"));
});

Deno.test("sw - the owner at localhost has nothing kept and sees what was seen before", async () => {
  for (const origin of ["http://localhost:8010", "http://127.0.0.1:8010", "http://[::1]:8010"]) {
    const w = await worker(origin);
    await w.start();
    assertEquals([...w.stores.keys()], [], origin);
    assertEquals(await w.get("/module/audiobox.js"), null, origin);
    w.net.up = false;
    const r = await w.get("/", "navigate");
    assertEquals(r!.status, 503, origin);
    assert((await r!.text()).includes("audiobox is not running"), origin);
  }
});
