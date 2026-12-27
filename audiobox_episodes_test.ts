import { assertEquals, assertRejects } from "@std/assert";
import type { PodcastEpisode } from "./audiobox_api.ts";
import { memoryEpisodes, SavedEpisodes } from "./audiobox_episodes.ts";

const ep = (id: string) => ({ ID: id, Title: id, ShowLabel: "Show" } as PodcastEpisode);
const audio = (n: number) => new Blob(["x".repeat(n)]);

Deno.test("SavedEpisodes - a saved episode is listed, unlistened, with its audio", async () => {
  const saved = new SavedEpisodes(memoryEpisodes());
  await saved.save(ep("a"), audio(3));
  const [rec] = await saved.list();
  assertEquals([rec.id, rec.episode.Title, rec.listened, rec.audio.size], ["a", "a", false, 3]);
});

Deno.test("SavedEpisodes - newest first; saving again keeps one copy", async () => {
  let now = 0;
  const saved = new SavedEpisodes(memoryEpisodes(), () => new Date(++now * 1000));
  await saved.save(ep("a"), audio(1));
  await saved.save(ep("b"), audio(1));
  await saved.save(ep("a"), audio(2));
  assertEquals((await saved.list()).map((r) => r.id), ["a", "b"]);
});

Deno.test("SavedEpisodes - sweep removes the listened copies and only those", async () => {
  const saved = new SavedEpisodes(memoryEpisodes());
  for (const id of ["a", "b", "c"]) await saved.save(ep(id), audio(1));
  await saved.setListened("a", true);
  await saved.setListened("b", true);
  await saved.setListened("b", false);
  await saved.setListened("never-saved", true);
  assertEquals(await saved.sweep(), 1);
  assertEquals((await saved.list()).map((r) => r.id).sort(), ["b", "c"]);
  await saved.remove("b");
  assertEquals((await saved.list()).map((r) => r.id), ["c"]);
});

Deno.test("SavedEpisodes - a refused save is reported and stores nothing", async () => {
  const backend = memoryEpisodes();
  backend.put = () => Promise.reject(new Error("QuotaExceededError"));
  const saved = new SavedEpisodes(backend);
  await assertRejects(() => saved.save(ep("a"), audio(1)));
  assertEquals(await saved.list(), []);
});
