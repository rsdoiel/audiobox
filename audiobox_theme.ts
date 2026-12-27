// The player's light or dark display. The choice is kept in this browser, so
// localhost and a remote listener's address each remember their own.

export type Theme = "light" | "dark";

/** THEME_KEY is the localStorage key; index.html reads it before first paint. */
export const THEME_KEY = "audiobox.theme";

type Store = Pick<Storage, "getItem" | "setItem">;

function browserStore(): Store | undefined {
  try {
    return globalThis.localStorage;
  } catch (_e) {
    return undefined;
  }
}

/** readTheme returns the saved theme, "light" when none is saved or storage
 * is not available.
 *
 * Example:
 *   const theme = readTheme();
 */
export function readTheme(store: Store | undefined = browserStore()): Theme {
  try {
    return store?.getItem(THEME_KEY) === "dark" ? "dark" : "light";
  } catch (_e) {
    return "light";
  }
}

/** saveTheme remembers the theme; a browser that refuses storage keeps it
 * only until the page is reloaded.
 *
 * Example:
 *   saveTheme("dark");
 */
export function saveTheme(theme: Theme, store: Store | undefined = browserStore()): void {
  try {
    store?.setItem(THEME_KEY, theme);
  } catch (_e) {
    // nothing to do: the display has already changed
  }
}

/** nextTheme is the theme the button switches to. */
export function nextTheme(theme: Theme): Theme {
  return theme === "dark" ? "light" : "dark";
}

/** themeButtonLabel names the theme the button switches to. */
export function themeButtonLabel(theme: Theme): string {
  return theme === "dark" ? "☀ Light" : "☾ Dark";
}
