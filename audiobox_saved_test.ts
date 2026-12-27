import { assert, assertEquals, assertRejects } from "@std/assert";
import type { AudioInfo } from "./audiobox_api.ts";
import { memoryStore, upgradeStores } from "./audiobox_db.ts";
import { type SavedList, SavedLists, type SavedTrack } from "./audiobox_saved.ts";

const track = (id: string) => ({ ID: id, Name: id } as AudioInfo);

function setup() {
  const lists = memoryStore<SavedList>();
  const tracks = memoryStore<SavedTrack>();
  const fetched: string[] = [];
  let now = 0;
  const saved = new SavedLists(lists, tracks, () => new Date(++now * 1000));
  /** Each track's audio is as many bytes as its id is long. */
  const audio = (t: AudioInfo) => {
    fetched.push(t.ID);
    return Promise.resolve(new Blob(["x".repeat(t.ID.length)]));
  };
  const save = (key: string, ...ids: string[]) =>
    saved.save({ id: key, kind: "album", name: key, tracks: ids.map(track) }, audio);
  const stored = async () => (await tracks.all()).map((t) => t.id).sort();
  return { saved, lists, tracks, fetched, audio, save, stored };
}

Deno.test("SavedLists - a saved list keeps its tracks in order, their audio and its size", async () => {
  const s = setup();
  const progress: string[] = [];
  await s.saved.save(
    { id: "album:a", kind: "album", name: "A", tracks: [track("bb"), track("a")] },
    s.audio,
    (done, total) => progress.push(`${done}/${total}`),
  );
  const [l] = await s.saved.list();
  assertEquals([l.id, l.name, l.size, l.tracks.map((t) => t.ID)], ["album:a", "A", 3, ["bb", "a"]]);
  assertEquals([...(await s.saved.audio()).keys()].sort(), ["a", "bb"]);
  assertEquals(progress, ["0/2", "1/2", "2/2"]);
});

Deno.test("SavedLists - a track two lists share is fetched and stored once", async () => {
  const s = setup();
  await s.save("one", "a", "b");
  await s.save("two", "b", "c", "c");
  assertEquals(s.fetched, ["a", "b", "c"]);
  assertEquals(await s.stored(), ["a", "b", "c"]);
  assertEquals(await s.saved.size(), 3);
});

Deno.test("SavedLists - removing a list drops only the audio nothing else uses", async () => {
  const s = setup();
  await s.save("one", "a", "b");
  await s.save("two", "b", "c");
  await s.saved.remove("one");
  assertEquals((await s.saved.list()).map((l) => l.id), ["two"]);
  assertEquals(await s.stored(), ["b", "c"]);
});

Deno.test("SavedLists - saving again takes the new tracks and drops the old", async () => {
  const s = setup();
  await s.save("one", "a", "b");
  await s.save("one", "b", "c");
  assertEquals(s.fetched, ["a", "b", "c"]);
  assertEquals(await s.stored(), ["b", "c"]);
  assertEquals((await s.saved.list()).length, 1);
});

Deno.test("SavedLists - a download that fails leaves nothing behind", async () => {
  const s = setup();
  await s.save("one", "a");
  await assertRejects(() =>
    s.saved.save({ id: "two", kind: "playlist", name: "two", tracks: ["a", "b", "c"].map(track) }, (t) =>
      t.ID === "c" ? Promise.reject(new TypeError("NetworkError")) : s.audio(t))
  );
  assertEquals((await s.saved.list()).map((l) => l.id), ["one"]);
  assertEquals(await s.stored(), ["a"]);
});

Deno.test("SavedLists - a save the browser refuses leaves nothing behind", async () => {
  for (const refuse of ["track", "list"]) {
    const s = setup();
    const full = () => Promise.reject(new DOMException("full", "QuotaExceededError"));
    if (refuse === "track") {
      const put = s.tracks.put;
      s.tracks.put = (r) => r.id === "b" ? full() : put(r);
    } else s.lists.put = full;
    await assertRejects(() => s.save("one", "a", "b"), DOMException);
    assertEquals(await s.saved.list(), [], refuse);
    assertEquals(await s.stored(), [], refuse);
  }
});

Deno.test("SavedLists - two saves at once: one failing does not take the other's audio", async () => {
  const s = setup();
  const bad = s.saved.save({ id: "bad", kind: "album", name: "bad", tracks: ["a", "z"].map(track) }, (t) =>
    t.ID === "z" ? Promise.reject(new Error("no")) : s.audio(t));
  const good = s.save("good", "a", "b");
  await assertRejects(() => bad);
  await good;
  assertEquals(await s.stored(), ["a", "b"]);
});

Deno.test("SavedLists - sweep clears audio an interrupted save left", async () => {
  const s = setup();
  await s.save("one", "a");
  await s.tracks.put({ id: "orphan", audio: new Blob(["xx"]) });
  await s.saved.sweep();
  assertEquals(await s.stored(), ["a"]);
});

Deno.test("SavedLists - a list with no tracks is not saved", async () => {
  const s = setup();
  await assertRejects(() => s.save("empty"));
  assertEquals(await s.saved.list(), []);
});

Deno.test("upgradeStores - version 2 keeps playlists and episodes and gains the two new stores", () => {
  const made: [string, string][] = [];
  const have = ["playlists", "episodes"];
  upgradeStores({
    objectStoreNames: { contains: (n: string) => have.includes(n) },
    createObjectStore: (name: string, o: { keyPath: string }) => made.push([name, o.keyPath]),
  });
  assertEquals(made, [["saved", "id"], ["tracks", "id"]]);
  assert(true);
});
