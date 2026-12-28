// TEMPORARY: goes with audiobox_playlog.ts.
import { assertEquals, assertStringIncludes } from "@std/assert";
import { PlayLog } from "./audiobox_playlog.ts";

function memory() {
  const kept = new Map<string, string>();
  return {
    getItem: (k: string) => kept.get(k) ?? null,
    setItem: (k: string, v: string) => void kept.set(k, v),
  };
}

const at = () => new Date(2026, 0, 1, 9, 5, 3, 7);

Deno.test("PlayLog - lines are timed and outlive the page", () => {
  const store = memory();
  new PlayLog(store, at).add("pause t=1.0");
  const again = new PlayLog(store, at);
  again.add("play");
  assertEquals(again.text(), "09:05:03.007 pause t=1.0\n09:05:03.007 play");
});

Deno.test("PlayLog - only the newest lines are kept", () => {
  const log = new PlayLog(memory(), at, 3);
  for (let i = 1; i <= 5; i++) log.add(`n${i}`);
  assertEquals(log.text().split("\n").length, 3);
  assertStringIncludes(log.text(), "n5");
  assertEquals(log.text().includes("n2"), false);
});

Deno.test("PlayLog - clear empties it; refused storage still logs", () => {
  const log = new PlayLog({
    getItem: () => {
      throw new Error("no");
    },
    setItem: () => {
      throw new Error("no");
    },
  }, at);
  log.add("x");
  assertStringIncludes(log.text(), "x");
  log.clear();
  assertEquals(log.text(), "");
});
