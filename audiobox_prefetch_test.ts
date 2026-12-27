import { assertEquals } from "@std/assert";
import { NextTrack } from "./audiobox_prefetch.ts";

/** A fetch the test answers by hand, and object URLs it can count. */
function harness() {
  const asked: string[] = [];
  const revoked: string[] = [];
  const signals: AbortSignal[] = [];
  const answer: ((ok: boolean) => void)[] = [];
  let made = 0;
  const next = new NextTrack({
    fetch: (url, signal) => {
      asked.push(url);
      signals.push(signal);
      return new Promise((resolve, reject) =>
        answer.push((ok) => ok ? resolve(new Blob(["x"])) : reject(new Error("offline")))
      );
    },
    create: () => `blob:${++made}`,
    revoke: (u) => revoked.push(u),
  });
  const settle = () => new Promise((r) => setTimeout(r, 0));
  return { next, asked, revoked, signals, answer, settle };
}

Deno.test("NextTrack - a downloaded track is played from the copy", async () => {
  const h = harness();
  h.next.want("/a", true);
  h.next.want("/a", true);
  assertEquals(h.asked, ["/a"]);
  h.answer[0](true);
  await h.settle();
  assertEquals(h.next.take("/a"), "blob:1");
  assertEquals(h.next.take("/a"), "blob:1", "replaying it keeps the copy");
  assertEquals(h.revoked, []);
});

Deno.test("NextTrack - the copy is freed once something else plays", async () => {
  const h = harness();
  h.next.want("/a", true);
  h.answer[0](true);
  await h.settle();
  h.next.take("/a");
  assertEquals(h.next.take("/b"), "/b");
  assertEquals(h.revoked, ["blob:1"]);
});

Deno.test("NextTrack - not ready or failed means stream it", async () => {
  const h = harness();
  h.next.want("/a", true);
  assertEquals(h.next.take("/a"), "/a");
  assertEquals(h.signals[0].aborted, true);
  h.next.want("/b", true);
  h.answer[1](false);
  await h.settle();
  h.next.want("/b", true);
  assertEquals(h.asked, ["/a", "/b"], "a failure is not retried at once");
  assertEquals(h.next.take("/b"), "/b");
});

Deno.test("NextTrack - a track that is no longer next is dropped", async () => {
  const h = harness();
  h.next.want("/a", true);
  h.next.want("/b", false);
  assertEquals(h.signals[0].aborted, true);
  assertEquals(h.asked, ["/a"], "nothing starts until the current track can play through");
  h.next.want("/b", true);
  h.answer[1](true);
  await h.settle();
  h.next.want(null, true);
  assertEquals(h.revoked, ["blob:1"]);
});

Deno.test("NextTrack - a late answer for a dropped download makes no copy", async () => {
  const h = harness();
  h.next.want("/a", true);
  h.next.want(null, true);
  h.answer[0](true);
  await h.settle();
  assertEquals(h.next.take("/a"), "/a");
});
