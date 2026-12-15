import type {
  AlbumEntry,
  Comparison,
  CompareFile,
  DuplicatePair,
  DuplicatesReport,
  KeepPlan,
  MergePlan,
  MergeResult,
} from "./audiobox_api.ts";

// ---------------------------------------------------------------------------
// The curation view (audiobox/DS-0005): find the likely duplicate albums and
// repeated tracks, open a pair side by side, choose which to keep, read the
// plan, and confirm. The controller holds the state and hands HTML to a render
// callback; the player owns the DOM and wires clicks to the controller. It
// knows nothing about playback, so opening, using and closing it cannot
// interrupt the music.
// ---------------------------------------------------------------------------

/** escapeHtml escapes text for use as HTML content or a double-quoted attribute. */
export function escapeHtml(s: string): string {
  return String(s)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

/** CurationApi is the part of AudioInfoAPI the view uses; a test passes a fake. */
export interface CurationApi {
  listDuplicates(): Promise<DuplicatesReport>;
  compare(a: string, b: string): Promise<Comparison>;
  planMerge(keep: string, drop: string): Promise<MergePlan>;
  merge(keep: string, drop: string): Promise<MergeResult>;
  planKeep(keep: string, drop: string): Promise<KeepPlan>;
  keep(keep: string, drop: string): Promise<MergeResult>;
}

type Side = "a" | "b";
type Subject = { kind: "pair" | "repeat"; index: number };

/** RepeatItem is one decision about a repeated track: the first file against
 * one other. A track held three times gives two items.
 */
interface RepeatItem {
  album: AlbumEntry;
  title: string;
  a: string;
  b: string;
  reasons: string[];
  byteIdentical: boolean;
}

function repeatItems(rep: DuplicatesReport): RepeatItem[] {
  const out: RepeatItem[] = [];
  for (const r of rep.repeats ?? []) {
    const files = r.files ?? [];
    for (let i = 1; i < files.length; i++) {
      out.push({
        album: r.album,
        title: r.title,
        a: files[0],
        b: files[i],
        reasons: r.reasons ?? [],
        // The reasons describe the whole set; with three files the reason may hold for two of them only.
        byteIdentical: files.length === 2 && (r.reasons ?? []).some((x) => x.includes("byte-identical")),
      });
    }
  }
  return out;
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** CurationController is the state and the HTML of the curation view.
 *
 * Parameters:
 *   api     (CurationApi)          — where the report, comparisons, plans and merges come from
 *   render  ((html: string) => void) — receives the whole view each time it changes
 *   onClose (() => void)           — called when the author leaves the view
 *   onPlay  ((id: string) => void) — optional; called to play one file so the author can listen while comparing
 *
 * Example:
 *   const c = new CurationController(api, (h) => (body.innerHTML = h), () => hide());
 *   await c.open();
 */
export class CurationController {
  private report: DuplicatesReport = { pairs: [], repeats: [] };
  private items: RepeatItem[] = [];
  private mode: "list" | "compare" = "list";
  private subject: Subject | null = null;
  private comparison: Comparison | null = null;
  private selected: Side | null = null;
  private plan: MergePlan | KeepPlan | null = null;
  private planning = false;
  private busy = false;
  private loading = false;
  private message = "";
  private messageKind: "" | "ok" | "error" = "";
  /** Lengths in seconds measured while a file played, by file id. */
  private heard = new Map<string, number>();
  /** Counts choices, so a plan that arrives after the choice changed is dropped. */
  private ticket = 0;

  constructor(
    private api: CurationApi,
    private render: (html: string) => void,
    private onClose: () => void,
    private onPlay?: (id: string) => void,
  ) {}

  // ---- actions -------------------------------------------------------------

  /** open loads the report and shows the list. */
  async open(): Promise<void> {
    this.resetChoice();
    this.mode = "list";
    this.message = "";
    this.messageKind = "";
    await this.fetchReport();
  }

  /** openPair opens pair i of the report as a side-by-side comparison. */
  async openPair(i: number): Promise<void> {
    const p = this.report.pairs[i];
    if (!p) return;
    await this.openComparison({ kind: "pair", index: i }, p.a.dir, p.b.dir);
  }

  /** openRepeat opens repeat item i (a repeated track that differs) as a comparison of two files. */
  async openRepeat(i: number): Promise<void> {
    const it = this.items[i];
    if (!it) return;
    await this.openComparison({ kind: "repeat", index: i }, it.a, it.b);
  }

  /** choose picks which side to keep and asks for the plan; nothing is chosen
   * until it is called. item names a quick row (a byte-identical repeat) to
   * choose in; without it the choice is in the open comparison.
   */
  async choose(side: Side, item?: number): Promise<void> {
    if (item !== undefined) {
      if (!this.items[item]) return;
      this.subject = { kind: "repeat", index: item };
      this.mode = "list";
    }
    const pair = this.targets();
    if (!pair || this.busy) return;
    if (this.subject?.kind === "pair" && this.report.pairs[this.subject.index].class !== "duplicate") return;
    const ticket = ++this.ticket;
    this.selected = side;
    this.plan = null;
    this.planning = true;
    this.message = "";
    this.messageKind = "";
    this.draw();
    const [keep, drop] = side === "a" ? [pair.a, pair.b] : [pair.b, pair.a];
    try {
      const plan = this.subject!.kind === "pair" ? await this.api.planMerge(keep, drop) : await this.api.planKeep(keep, drop);
      if (ticket !== this.ticket) return;
      this.plan = plan;
    } catch (e) {
      if (ticket !== this.ticket) return;
      this.message = errorText(e);
      this.messageKind = "error";
    }
    this.planning = false;
    this.draw();
  }

  /** confirm does what the shown plan says. It does nothing without a plan. */
  async confirm(): Promise<void> {
    const pair = this.targets();
    if (!pair || !this.plan || !this.selected || this.busy) return;
    const [keep, drop] = this.selected === "a" ? [pair.a, pair.b] : [pair.b, pair.a];
    const isPair = this.subject!.kind === "pair";
    const keepName = isPair ? (this.plan as MergePlan).keep.displayName : keep;
    this.busy = true;
    this.draw();
    let res: MergeResult | null = null;
    let failure = "";
    try {
      res = isPair ? await this.api.merge(keep, drop) : await this.api.keep(keep, drop);
    } catch (e) {
      failure = errorText(e);
    }
    this.busy = false;
    if (res === null) {
      this.message = failure;
      this.messageKind = "error";
      this.draw();
      return;
    }
    const parts: string[] = [];
    if (res.moved > 0) parts.push(`Moved ${plural(res.moved, "file", "files")} into ${keepName}.`);
    parts.push(`Moved ${plural(res.held, "file", "files")} to the holding folder.`);
    if (res.blocked > 0) parts.push(`${plural(res.blocked, "file was", "files were")} left where ${plural(res.blocked, "it is", "they are")}: a file by that name was already there.`);
    if ((res.errors ?? []).length > 0) parts.push(`Not done: ${res.errors.join("; ")}.`);
    this.resetChoice();
    this.mode = "list";
    this.message = parts.join(" ");
    this.messageKind = (res.errors ?? []).length > 0 ? "error" : "ok";
    await this.fetchReport();
  }

  /** back returns from a comparison to the list and forgets the choice. */
  back(): void {
    this.resetChoice();
    this.mode = "list";
    this.draw();
  }

  /** close leaves the view; the player hides it and shows the page again. */
  close(): void {
    this.resetChoice();
    this.mode = "list";
    this.onClose();
  }

  /** noteDuration records how long a file turned out to be when it was played,
   * and shows it beside that file in the comparison. A file shorter than its
   * twin is cut short or encoded differently. A length that is not a positive
   * number is ignored.
   */
  noteDuration(id: string, seconds: number): void {
    if (!id || !Number.isFinite(seconds) || seconds <= 0) return;
    if (this.heard.get(id) === seconds) return;
    this.heard.set(id, seconds);
    if (this.comparison) this.draw();
  }

  /** act is the entry point for the player's delegated click and change
   * handler: action is a data-action value, data the element's data attributes.
   */
  async act(action: string, data: Record<string, string | undefined>): Promise<void> {
    const n = (v: string | undefined) => (v === undefined || v === "" ? undefined : parseInt(v, 10));
    switch (action) {
      case "compare-pair":
        return this.openPair(n(data.index) ?? -1);
      case "compare-repeat":
        return this.openRepeat(n(data.index) ?? -1);
      case "choose":
        return this.choose(data.side === "b" ? "b" : "a", n(data.item));
      case "play":
        if (data.id) this.onPlay?.(data.id);
        return;
      case "confirm":
        return this.confirm();
      case "back":
        return this.back();
      case "close":
        return this.close();
    }
  }

  // ---- internals -----------------------------------------------------------

  private resetChoice(): void {
    this.ticket++;
    this.subject = null;
    this.comparison = null;
    this.selected = null;
    this.plan = null;
    this.planning = false;
  }

  private async fetchReport(): Promise<void> {
    this.loading = true;
    this.draw();
    try {
      this.report = await this.api.listDuplicates();
      this.report = { pairs: this.report.pairs ?? [], repeats: this.report.repeats ?? [] };
      this.items = repeatItems(this.report);
    } catch (e) {
      this.message = errorText(e);
      this.messageKind = "error";
    }
    this.loading = false;
    this.draw();
  }

  private async openComparison(subject: Subject, a: string, b: string): Promise<void> {
    this.resetChoice();
    this.subject = subject;
    this.mode = "compare";
    this.message = "";
    this.messageKind = "";
    this.loading = true;
    this.draw();
    try {
      this.comparison = await this.api.compare(a, b);
    } catch (e) {
      this.message = errorText(e);
      this.messageKind = "error";
      this.mode = "list";
      this.subject = null;
    }
    this.loading = false;
    this.draw();
  }

  /** targets are the two things a choice is between: album folders or files. */
  private targets(): { a: string; b: string } | null {
    if (!this.subject) return null;
    if (this.subject.kind === "pair") {
      const p = this.report.pairs[this.subject.index];
      return p ? { a: p.a.dir, b: p.b.dir } : null;
    }
    const it = this.items[this.subject.index];
    return it ? { a: it.a, b: it.b } : null;
  }

  private draw(): void {
    this.render(this.mode === "compare" && this.comparison ? this.renderCompare(this.comparison) : this.renderList());
  }

  // ---- HTML ----------------------------------------------------------------

  private messageHtml(): string {
    if (!this.message) return "";
    return `<div class="curate-message ${this.messageKind}">${escapeHtml(this.message)}</div>`;
  }

  private renderList(): string {
    let html = this.messageHtml();
    if (this.loading && this.report.pairs.length === 0 && this.items.length === 0) {
      return html + '<div class="list-empty">Loading…</div>';
    }
    const pairs = this.report.pairs;
    if (pairs.length === 0 && this.items.length === 0) {
      return html + '<div class="list-empty">No duplicate albums found.</div>';
    }
    if (pairs.length > 0) {
      html += `<div class="search-group"><div class="search-group-header"><span class="search-group-label">Album pairs (${pairs.length})</span></div>`;
      pairs.forEach((p, i) => (html += this.renderPair(p, i)));
      html += "</div>";
    }
    if (this.items.length > 0) {
      html += `<div class="search-group"><div class="search-group-header"><span class="search-group-label">Repeated inside one album (${this.items.length})</span></div>`;
      this.items.forEach((it, i) => (html += this.renderRepeat(it, i)));
      html += "</div>";
    }
    return html;
  }

  private renderPair(p: DuplicatePair, i: number): string {
    const reasons = (p.reasons ?? []).map((r) => `<div class="list-item-sub">${escapeHtml(r)}</div>`).join("");
    const note = p.class === "duplicate" ? "" : `<div class="list-item-sub">Probably two releases you want both of; merge will not join them.</div>`;
    return `<div class="list-item duplicate-pair"><div class="list-item-main">` +
      `<div class="list-item-title">${escapeHtml(p.a.displayName)} and ${escapeHtml(p.b.displayName)}</div>` +
      `<div class="list-item-sub">${escapeHtml(p.class)}, score ${p.score}</div>` + reasons + note +
      `</div><button class="lib-btn" data-action="compare-pair" data-index="${i}">Compare</button></div>`;
  }

  private renderRepeat(it: RepeatItem, i: number): string {
    const reasons = it.reasons.map((x) => `<div class="list-item-sub">${escapeHtml(x)}</div>`).join("");
    let html = `<div class="list-item duplicate-repeat"><div class="list-item-main">` +
      `<div class="list-item-title">${escapeHtml(it.album.displayName)}: ${escapeHtml(it.title)}</div>`;
    if (it.byteIdentical) {
      const mine = this.subject?.kind === "repeat" && this.subject.index === i;
      html += reasons + this.radios(it.a, it.b, mine ? this.selected : null, i);
      if (mine) html += this.planBlock();
      html += "</div></div>";
    } else {
      html += `<div class="list-item-sub">${escapeHtml(it.a)}</div><div class="list-item-sub">${escapeHtml(it.b)}</div>` + reasons +
        `</div><button class="lib-btn" data-action="compare-repeat" data-index="${i}">Compare</button></div>`;
    }
    return html;
  }

  /** radios are the two "keep this one" choices. None is checked unless the
   * author chose it: there is no default.
   */
  private radios(aLabel: string, bLabel: string, selected: Side | null, item?: number): string {
    const name = item === undefined ? "curate-keep" : `curate-keep-${item}`;
    const extra = item === undefined ? "" : ` data-item="${item}"`;
    const one = (side: Side, label: string) =>
      `<label class="curate-choice"><input type="radio" name="${name}" value="${side}" data-action="choose" data-side="${side}"${extra}${
        selected === side ? " checked" : ""
      }> Keep ${escapeHtml(label)}</label>`;
    return `<div class="curate-choices">${one("a", aLabel)}${one("b", bLabel)}</div>`;
  }

  /** planBlock shows the plan (or "planning") and the confirm button. */
  private planBlock(): string {
    let body = "";
    if (this.planning) body = '<div class="list-item-sub">Working out the plan…</div>';
    else if (this.plan) body = this.subject?.kind === "pair" ? this.mergePlanHtml(this.plan as MergePlan) : this.keepPlanHtml(this.plan as KeepPlan);
    const label = this.subject?.kind === "pair" ? "Merge" : "Keep this file";
    const ready = this.plan !== null && !this.busy;
    return `<div class="curate-plan">${body}${this.messageHtmlInline()}` +
      `<button class="lib-btn curate-confirm" data-action="confirm"${ready ? "" : " disabled"}>${this.busy ? "Working…" : label}</button></div>`;
  }

  private messageHtmlInline(): string {
    return this.message && this.mode === "compare" ? this.messageHtml() : "";
  }

  private mergePlanHtml(p: MergePlan): string {
    const keep = escapeHtml(p.keep.displayName);
    const drop = escapeHtml(p.drop.displayName);
    const line = (s: string) => `<div class="list-item-sub">${s}</div>`;
    let h = line(`Merge <b>${drop}</b> into <b>${keep}</b>. Files that are not moved go to the holding folder <code>${escapeHtml(p.holding)}</code>.`);
    if (p.namesDiffer) {
      h += `<div class="curate-warn">The folder names differ: the album will be called ${keep} (the one you chose to keep). Check that is the right name.</div>`;
    }
    if ((p.onlyInKeep ?? []).length > 0) h += line(`Only in ${keep} (${drop} lacks them): ${p.onlyInKeep.map(escapeHtml).join(", ")}.`);
    if ((p.onlyInDrop ?? []).length > 0) h += line(`Only in ${drop} (${keep} lacks them): ${p.onlyInDrop.map(escapeHtml).join(", ")}.`);
    h += line(
      `${plural((p.moves ?? []).length, "file moves", "files move")} into ${keep}; ` +
        `${plural((p.skips ?? []).length, "file is", "files are")} already there and go to the holding folder; ` +
        `${(p.blocked ?? []).length} blocked.`,
    );
    if ((p.playlists ?? []).length > 0) {
      h += line(`Playlist entries pointed at the kept tracks: ${p.playlists.map((x) => `${escapeHtml(x.name)} (${x.entries})`).join(", ")}.`);
    }
    return h + line("Nothing is deleted.");
  }

  private keepPlanHtml(p: KeepPlan): string {
    const line = (s: string) => `<div class="list-item-sub">${s}</div>`;
    let h = line(`Keep <b>${escapeHtml(p.keep.file)}</b> and set aside <b>${escapeHtml(p.drop.file)}</b> (${escapeHtml(p.why)}).`);
    h += line(`The set-aside file moves to <code>${escapeHtml(p.heldAt)}</code>.`);
    if ((p.playlists ?? []).length > 0) {
      h += line(`Playlist entries pointed at the kept file: ${p.playlists.map((x) => `${escapeHtml(x.name)} (${x.entries})`).join(", ")}.`);
    }
    return h + line("Nothing is deleted.");
  }

  private cell(files: CompareFile[]): string {
    if (files.length === 0) return '<td class="curate-absent">(not in this album)</td>';
    return "<td>" + files.map((f) => {
      const pos = f.track > 0 ? `${Math.max(f.disc, 1)}-${f.track} ` : "";
      const dur = f.duration ? `, ${escapeHtml(f.duration)}` : "";
      const play = f.id
        ? `<button class="lib-btn curate-play" data-action="play" data-id="${escapeHtml(f.id)}" title="Play this file">▶</button> `
        : "";
      return `<div class="curate-file">${play}${pos}${escapeHtml(f.file.split("/").pop() ?? f.file)}${this.lengthHtml(f.id)}<span class="list-item-sub">${f.size} bytes${dur}, ${
        escapeHtml(f.checksum ? f.checksum.slice(0, 12) : "no checksum")
      }</span></div>`;
    }).join("") + "</td>";
  }

  private lengthHtml(id: string): string {
    const secs = this.heard.get(id);
    if (secs === undefined) return "";
    const h = Math.floor(secs / 3600);
    const m = Math.floor((secs % 3600) / 60);
    const sec = Math.floor(secs % 60);
    const text = h > 0 ? `${h}:${String(m).padStart(2, "0")}:${String(sec).padStart(2, "0")}` : `${m}:${String(sec).padStart(2, "0")}`;
    return ` <span class="curate-length" title="Length measured while playing">${text}</span>`;
  }

  private renderCompare(c: Comparison): string {
    const nameA = escapeHtml(c.a.album.displayName);
    const nameB = escapeHtml(c.b.album.displayName);
    let html = `<div class="curate-head"><button class="lib-btn" data-action="back">← Back to the list</button>` +
      `<span class="curate-title">${nameA} and ${nameB}</span></div>` + this.messageHtmlOutsidePlan();
    html += (c.reasons ?? []).map((r) => `<div class="list-item-sub">${escapeHtml(r)}</div>`).join("");
    const marks = (m: string[]) => (m ?? []).length > 0 ? ` <span class="list-item-sub">(${m.map(escapeHtml).join(", ")})</span>` : "";
    html += `<div class="curate-table-wrap"><table class="curate-table"><thead><tr><th>Recording</th>` +
      `<th>${nameA}${marks(c.a.markers)}<div class="list-item-sub">${c.kind === "files" ? "file" : plural(c.a.tracks, "track", "tracks")}</div></th>` +
      `<th>${nameB}${marks(c.b.markers)}<div class="list-item-sub">${c.kind === "files" ? "file" : plural(c.b.tracks, "track", "tracks")}</div></th></tr></thead><tbody>`;
    for (const r of c.rows ?? []) {
      html += `<tr><td>${escapeHtml(r.title)}${r.artist ? `<div class="list-item-sub">${escapeHtml(r.artist)}</div>` : ""}</td>${this.cell(r.a ?? [])}${this.cell(r.b ?? [])}</tr>`;
    }
    html += "</tbody></table></div>";
    if (c.class !== "duplicate") {
      html += `<div class="list-item-sub">These look like two releases; merge will not join them, so there is nothing to choose.</div>`;
    } else {
      html += this.radios(c.a.album.displayName, c.b.album.displayName, this.selected) + this.planBlock();
    }
    return html;
  }

  private messageHtmlOutsidePlan(): string {
    return this.mode === "compare" ? "" : this.messageHtml();
  }
}

function errorText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}
