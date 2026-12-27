import { assert, assertEquals, assertRejects } from "@std/assert";
import type { AudioInfo } from "./audiobox_api.ts";
import { BrowserPlaylists, memoryBackend } from "./audiobox_playlists.ts";

function track(id: string, name: string): AudioInfo {
  return { ID: id, Name: name } as AudioInfo;
}

Deno.test("BrowserPlaylists - a saved playlist is listed and loads in order", async () => {
  const lists = new BrowserPlaylists(memoryBackend());
  const id = await lists.save("Morning", [track("b", "B"), track("a", "A")]);
  const [info] = await lists.list();
  assertEquals([info.id, info.name, info.trackCount], [id, "Morning", 2]);
  assertEquals((await lists.load(id)).map((t) => t.ID), ["b", "a"]);
});

Deno.test("BrowserPlaylists - newest is listed first, and names may repeat", async () => {
  let now = 0;
  const lists = new BrowserPlaylists(memoryBackend(), () => new Date(++now * 1000));
  const first = await lists.save("Mix", [track("a", "A")]);
  const second = await lists.save("Mix", [track("b", "B")]);
  assert(first !== second);
  assertEquals((await lists.list()).map((p) => p.id), [second, first]);
});

Deno.test("BrowserPlaylists - delete removes only that playlist; a missing one cannot be loaded", async () => {
  const lists = new BrowserPlaylists(memoryBackend());
  const gone = await lists.save("Gone", [track("a", "A")]);
  const stays = await lists.save("Stays", [track("b", "B")]);
  await lists.delete(gone);
  assertEquals((await lists.list()).map((p) => p.id), [stays]);
  await assertRejects(() => lists.load(gone));
});

Deno.test("BrowserPlaylists - playable lists only those whose every track is held", async () => {
  const lists = new BrowserPlaylists(memoryBackend());
  const t = (ID: string) => ({ ID } as AudioInfo);
  await lists.save("all held", [t("a"), t("b")]);
  await lists.save("one missing", [t("a"), t("z")]);
  await lists.save("empty", []);
  const held = new Set(["a", "b"]);
  assertEquals((await lists.playable((id) => held.has(id))).map((p) => p.name), ["all held"]);
});
