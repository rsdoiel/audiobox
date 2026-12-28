// TEMPORARY: a log of playback events, read on the phone, to find why music
// stops while the screen is locked. Remove it, its test, and the parts of the
// player marked TEMPORARY once the cause is known.

const PLAYLOG_KEY = "audiobox.playlog";

type Store = Pick<Storage, "getItem" | "setItem">;

/** PlayLog keeps the newest lines, in the browser's storage so they survive
 * the page being closed by the phone.
 *
 * Example:
 *   const log = new PlayLog(localStorage);
 *   log.add("pause");
 */
export class PlayLog {
  private lines: string[] = [];

  constructor(
    private store: Store | undefined,
    private now: () => Date = () => new Date(),
    private max = 300,
  ) {
    try {
      this.lines = store?.getItem(PLAYLOG_KEY)?.split("\n").filter(Boolean) ??
        [];
    } catch (_e) {
      // start empty
    }
  }

  /** add records line with the time of day. */
  add(line: string): void {
    const d = this.now();
    const two = (n: number) => String(n).padStart(2, "0");
    const time =
      `${two(d.getHours())}:${two(d.getMinutes())}:${two(d.getSeconds())}.` +
      String(d.getMilliseconds()).padStart(3, "0");
    this.lines = [...this.lines, `${time} ${line}`].slice(-this.max);
    this.save();
  }

  /** text is the whole log, oldest line first. */
  text(): string {
    return this.lines.join("\n");
  }

  /** clear empties the log. */
  clear(): void {
    this.lines = [];
    this.save();
  }

  private save(): void {
    try {
      this.store?.setItem(PLAYLOG_KEY, this.text());
    } catch (_e) {
      // the lines are still held until the page is reloaded
    }
  }
}
