import { assert, assertEquals } from "@std/assert";
import { nextTheme, readTheme, saveTheme, themeButtonLabel } from "./audiobox_theme.ts";

function memory(): Pick<Storage, "getItem" | "setItem"> {
  const m = new Map<string, string>();
  return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v) };
}

const blocked: Pick<Storage, "getItem" | "setItem"> = {
  getItem: () => {
    throw new Error("blocked");
  },
  setItem: () => {
    throw new Error("blocked");
  },
};

Deno.test("theme - light until a choice is saved", () => {
  const store = memory();
  assertEquals(readTheme(store), "light");
  saveTheme("dark", store);
  assertEquals(readTheme(store), "dark");
  saveTheme("light", store);
  assertEquals(readTheme(store), "light");
});

Deno.test("theme - blocked storage is light and does not throw", () => {
  assertEquals(readTheme(blocked), "light");
  saveTheme("dark", blocked);
  assertEquals(readTheme(undefined), "light");
});

Deno.test("theme - the button names the other theme", () => {
  assertEquals(nextTheme("light"), "dark");
  assertEquals(nextTheme("dark"), "light");
  assert(themeButtonLabel("light").includes("Dark"));
  assert(themeButtonLabel("dark").includes("Light"));
});
