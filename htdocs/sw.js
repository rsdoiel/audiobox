// audiobox service worker. It keeps the player's own files, so a listener on
// another device can open the player with the server out of reach. The server
// is always asked first: a kept copy is used only when there is no answer. The
// copies are kept under the audiobox version, which the server writes in here,
// so a new release replaces them. Everything under /api/ (including audio,
// which is fetched with Range requests) is left to the browser untouched.
//
// The owner, at localhost, has nothing kept: with the server stopped there is
// nothing to do but start it.
const PREFIX = "audiobox-shell-";
const CACHE = PREFIX + "__AUDIOBOX_VERSION__";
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
const KEEPS = !["localhost", "127.0.0.1", "[::1]"].includes(self.location.hostname);
// How long the server has to answer before the kept copy is used, for a phone
// that is away from its network.
const WAIT_MS = 5000;

const OFFLINE_PAGE = `<!DOCTYPE html>
<html lang="en"><head><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>audiobox</title>
<style>body{font-family:system-ui,sans-serif;margin:3em auto;max-width:30em;padding:0 1em}</style></head>
<body><h1>audiobox is not running</h1>
<p>Start audiobox on this computer (or the one you share from), then reload this window.</p>
<p><button onclick="location.reload()">Reload</button></p></body></html>`;

// keep stores a good answer; a refusal or an error is never kept.
async function keep(path, response) {
  if (response.status === 200) {
    const cache = await caches.open(CACHE);
    await cache.put(path, response);
  }
}

async function fill() {
  if (!KEEPS) return;
  // One file that cannot be had does not lose the others.
  await Promise.allSettled(
    SHELL.map(async (path) => keep(path, await fetch(path, { cache: "reload" }))),
  );
}

async function drop() {
  const old = (await caches.keys()).filter((n) => n.startsWith(PREFIX) && n !== CACHE);
  await Promise.all(old.map((n) => caches.delete(n)));
}

async function serverFirst(request, path) {
  const cache = await caches.open(CACHE);
  const kept = await cache.match(path, { ignoreVary: true });
  try {
    const response = await fetch(
      request,
      kept ? { signal: AbortSignal.timeout(WAIT_MS) } : undefined,
    );
    await keep(path, response.clone()).catch(() => {}); // storage may be full
    return response;
  } catch (e) {
    if (kept) return kept;
    throw e;
  }
}

const offlinePage = () =>
  new Response(OFFLINE_PAGE, {
    status: 503,
    headers: { "Content-Type": "text/html; charset=utf-8" },
  });

self.addEventListener("install", (event) => {
  self.skipWaiting();
  event.waitUntil(fill());
});
self.addEventListener("activate", (event) =>
  event.waitUntil(drop().then(() => self.clients.claim())));

self.addEventListener("fetch", (event) => {
  const request = event.request;
  const path = new URL(request.url).pathname;
  if (request.method !== "GET" || path.startsWith("/api/")) return;
  const navigation = request.mode === "navigate";
  if (KEEPS && SHELL.includes(path)) {
    const answer = serverFirst(request, path);
    event.respondWith(navigation ? answer.catch(offlinePage) : answer);
  } else if (navigation) {
    event.respondWith(fetch(request).catch(offlinePage));
  }
});
