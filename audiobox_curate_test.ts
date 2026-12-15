import { assertEquals } from "@std/assert";
import { DOMParser } from "deno-dom";
import type { DuplicatesReport } from "./audiobox_api.ts";
import { CurationController, type CurationApi } from "./audiobox_curate.ts";

// ---------------------------------------------------------------------------
// The curation view (audiobox/DS-0005, PL-0003 phase 5). The controller holds
// the state and renders HTML; the player wires clicks to it. A fake API stands
// in for the server, so the tests show what the view asks for and when.
// ---------------------------------------------------------------------------

const album = (dir: string, displayName: string) => ({ name: displayName, displayName, dir });

const fondPair = {
  a: album("Albums/Fond", "Fond"),
  b: album("Albums/Fondo", "Fondo"),
  class: "duplicate" as const,
  score: 95,
  reasons: ["11 of 11 recordings are in both"],
};
const releasePair = {
  a: album("Albums/801-Live", "801 Live"),
  b: album("Albums/801-Live-(American-Release)", "801 Live (American Release)"),
  class: "release" as const,
  score: 70,
  reasons: ["the track lists differ"],
};
const sameBytes = {
  album: album("Albums/Help", "Help"),
  title: "Ticket To Ride",
  files: ["Albums/Help/07 Ticket.mp3", "Albums/Help/07 Ticket(1).mp3"],
  reasons: ["the files are byte-identical"],
};
const differs = {
  album: album("Albums/Fond", "Fond"),
  title: "Fafa",
  files: ["Albums/Fond/01 Fafa.wav", "Albums/Fond/01 Fafa(1).wav"],
  reasons: ["same title at the same disc and track number"],
};

function report(): DuplicatesReport {
  return { pairs: [fondPair, releasePair], repeats: [sameBytes, differs] };
}

const comparison = (kind: "albums" | "files", cls: "duplicate" | "release", a: string, b: string) => ({
  kind,
  a: { album: album(a, a), tracks: 12, markers: [] as string[] },
  b: { album: album(b, b), tracks: 11, markers: [] as string[] },
  class: cls,
  reasons: ["11 of 11 recordings are in both"],
  rows: [{
    title: "Fafa",
    artist: "Vieux Farka Touré",
    a: [{ id: "1", file: `${a}/01 Fafa.wav`, size: 1234, disc: 0, track: 1, title: "Fafa", artist: "V", checksum: "x", duration: "" }],
    b: [{ id: "2", file: `${b}/01 Fafa.wav`, size: 1200, disc: 0, track: 1, title: "Fafa", artist: "V", checksum: "y", duration: "" }],
  }],
});

interface Call {
  fn: string;
  args: string[];
}

/** fakeApi records every call. A call named in hold waits for release(). */
function fakeApi(opts: { rep?: () => DuplicatesReport; fail?: string } = {}) {
  const calls: Call[] = [];
  const waiting: Array<() => void> = [];
  let hold = "";
  let rep = opts.rep ?? report;
  const gate = async (fn: string) => {
    if (hold === fn) await new Promise<void>((r) => waiting.push(r));
    if (opts.fail === fn) throw new Error("server said no");
  };
  const api: CurationApi = {
    listDuplicates: () => {
      calls.push({ fn: "listDuplicates", args: [] });
      return Promise.resolve(rep());
    },
    compare: (a, b) => {
      calls.push({ fn: "compare", args: [a, b] });
      return Promise.resolve(
        a.endsWith(".wav") || a.endsWith(".mp3")
          ? comparison("files", "duplicate", a, b)
          : comparison("albums", a.includes("801") ? "release" : "duplicate", a, b),
      );
    },
    planMerge: async (keep, drop) => {
      calls.push({ fn: "planMerge", args: [keep, drop] });
      await gate("planMerge");
      return {
        keep: album(keep, keep.split("/").pop()!), drop: album(drop, drop.split("/").pop()!),
        class: "duplicate", moves: [], skips: new Array(11).fill({}), blocked: [], playlists: [{ id: "p", name: "Road", entries: 2 }],
        holding: "/home/u/Audio-merged", namesDiffer: true, onlyInKeep: ["Bonus Track"], onlyInDrop: [],
      };
    },
    merge: async (keep, drop) => {
      calls.push({ fn: "merge", args: [keep, drop] });
      await gate("merge");
      return { moved: 0, held: 11, repointed: 2, blocked: 0, errors: [], holding: "/home/u/Audio-merged" };
    },
    planKeep: async (keep, drop) => {
      calls.push({ fn: "planKeep", args: [keep, drop] });
      await gate("planKeep");
      return {
        keep: { id: "1", file: keep }, drop: { id: "2", file: drop }, why: "same recording",
        heldAt: "/home/u/Audio-merged/" + drop, holding: "/home/u/Audio-merged", playlists: [],
      };
    },
    keep: async (keep, drop) => {
      calls.push({ fn: "keep", args: [keep, drop] });
      await gate("keep");
      return { moved: 0, held: 1, repointed: 0, blocked: 0, errors: [], holding: "/home/u/Audio-merged" };
    },
  };
  return {
    api,
    calls,
    holdOn: (fn: string) => (hold = fn),
    release: () => {
      hold = "";
      waiting.splice(0).forEach((r) => r());
    },
    setReport: (r: () => DuplicatesReport) => (rep = r),
    callsOf: (fn: string) => calls.filter((c) => c.fn === fn),
  };
}

function view() {
  const fake = fakeApi();
  let html = "";
  let closed = 0;
  const c = new CurationController(fake.api, (h) => (html = h), () => closed++);
  return { c, fake, html: () => html, closed: () => closed, doc: () => new DOMParser().parseFromString(`<html><body>${html}</body></html>`, "text/html")! };
}

const radios = (doc: ReturnType<ReturnType<typeof view>["doc"]>) => Array.from(doc.querySelectorAll('input[type="radio"]'));
// deno-lint-ignore no-explicit-any
const confirmBtn = (doc: any) => doc.querySelector('button[data-action="confirm"]');

Deno.test("open - asks for the duplicates report and lists pairs and repeats, with no radio button chosen", async () => {
  const v = view();
  await v.c.open();
  assertEquals(v.fake.callsOf("listDuplicates").length, 1);
  const text = v.html();
  for (const want of ["Fond", "Fondo", "801 Live", "Ticket To Ride", "Fafa"]) {
    assertEquals(text.includes(want), true, `missing ${want}`);
  }
  assertEquals(radios(v.doc()).filter((r) => r.hasAttribute("checked")).length, 0);
});

Deno.test("open - a byte-identical repeat is a quick row with a radio button per file; a differing one opens a comparison", async () => {
  const v = view();
  await v.c.open();
  const quick = v.doc().querySelectorAll('input[type="radio"][data-item]');
  assertEquals(quick.length, 2); // only the byte-identical repeat has them
  const compareButtons = Array.from(v.doc().querySelectorAll('button[data-action="compare-repeat"]'));
  assertEquals(compareButtons.length, 1); // the differing one
  assertEquals(confirmBtn(v.doc()), null);
});

Deno.test("openPair - a duplicate pair asks for the comparison and shows one column per album with two unselected radio buttons and a disabled confirm", async () => {
  const v = view();
  await v.c.open();
  await v.c.openPair(0);
  assertEquals(v.fake.callsOf("compare")[0].args, ["Albums/Fond", "Albums/Fondo"]);
  const doc = v.doc();
  assertEquals(radios(doc).length, 2);
  assertEquals(radios(doc).filter((r) => r.hasAttribute("checked")).length, 0);
  assertEquals(confirmBtn(doc)?.hasAttribute("disabled"), true);
  assertEquals(v.fake.callsOf("planMerge").length, 0); // nothing planned until the author chooses
  assertEquals(v.html().includes("Fafa"), true);
});

Deno.test("openPair - a release pair is shown for information, with no radio buttons and no confirm", async () => {
  const v = view();
  await v.c.open();
  await v.c.openPair(1);
  assertEquals(radios(v.doc()).length, 0);
  assertEquals(confirmBtn(v.doc()), null);
  assertEquals(v.html().includes("two releases"), true);
});

Deno.test("choose - asks for the plan with the chosen album as KEEP, shows it, and enables the confirm", async () => {
  const v = view();
  await v.c.open();
  await v.c.openPair(0);
  await v.c.choose("b");
  assertEquals(v.fake.callsOf("planMerge")[0].args, ["Albums/Fondo", "Albums/Fond"]);
  const doc = v.doc();
  assertEquals(confirmBtn(doc)?.hasAttribute("disabled"), false);
  const chosen = radios(doc).filter((r) => r.hasAttribute("checked"));
  assertEquals(chosen.length, 1);
  assertEquals(chosen[0].getAttribute("value"), "b");
  const text = v.html();
  for (const want of ["will be called Fondo", "Bonus Track", "Road", "/home/u/Audio-merged", "nothing is deleted"]) {
    assertEquals(text.toLowerCase().includes(want.toLowerCase()), true, `plan lacks ${want}`);
  }
});

Deno.test("choose - changing the radio button discards the plan until the new one arrives", async () => {
  const v = view();
  await v.c.open();
  await v.c.openPair(0);
  await v.c.choose("a");
  assertEquals(confirmBtn(v.doc())?.hasAttribute("disabled"), false);
  v.fake.holdOn("planMerge");
  const second = v.c.choose("b"); // the plan for B is on its way
  assertEquals(confirmBtn(v.doc())?.hasAttribute("disabled"), true);
  assertEquals(v.html().includes("will be called"), false);
  v.fake.release();
  await second;
  assertEquals(confirmBtn(v.doc())?.hasAttribute("disabled"), false);
  assertEquals(v.fake.callsOf("planMerge").map((c) => c.args[0]), ["Albums/Fond", "Albums/Fondo"]);
});

Deno.test("choose - a plan that arrives after the choice changed is ignored", async () => {
  const v = view();
  await v.c.open();
  await v.c.openPair(0);
  v.fake.holdOn("planMerge");
  const first = v.c.choose("a"); // slow
  const second = v.c.choose("b"); // also held
  v.fake.release();
  await Promise.all([first, second]);
  const chosen = radios(v.doc()).filter((r) => r.hasAttribute("checked"));
  assertEquals(chosen.map((r) => r.getAttribute("value")), ["b"]);
  assertEquals(v.html().includes("will be called Fondo"), true); // B's plan, not A's
});

Deno.test("confirm - does nothing without a plan", async () => {
  const v = view();
  await v.c.open();
  await v.c.openPair(0);
  await v.c.confirm();
  assertEquals(v.fake.callsOf("merge").length, 0);
});

Deno.test("confirm - merges with the plan's KEEP and DROP, refreshes in place and says what happened", async () => {
  const v = view();
  await v.c.open();
  await v.c.openPair(0);
  await v.c.choose("b");
  v.fake.setReport(() => ({ pairs: [releasePair], repeats: [sameBytes, differs] })); // Fond/Fondo is gone
  await v.c.confirm();
  assertEquals(v.fake.callsOf("merge")[0].args, ["Albums/Fondo", "Albums/Fond"]);
  assertEquals(v.fake.callsOf("listDuplicates").length, 2); // re-fetched, no reload
  const text = v.html();
  assertEquals(text.includes("Moved 11 files to the holding folder"), true, text);
  assertEquals(text.includes("Albums/Fondo"), false); // the finished pair is dropped from the list
  assertEquals(radios(v.doc()).filter((r) => r.hasAttribute("checked")).length, 0);
  assertEquals(v.closed(), 0); // the view stays open
});

Deno.test("confirm - lists the files a merge could not do", async () => {
  const fake = fakeApi();
  fake.api.merge = () => Promise.resolve({ moved: 0, held: 10, repointed: 0, blocked: 0, errors: ["Albums/Fond/x.wav: busy"], holding: "/h" });
  let html = "";
  const c = new CurationController(fake.api, (h) => (html = h), () => {});
  await c.open();
  await c.openPair(0);
  await c.choose("a");
  await c.confirm();
  assertEquals(html.includes("busy"), true);
});

Deno.test("a repeat that differs opens a comparison of the two files and keeps through the keep routes", async () => {
  const v = view();
  await v.c.open();
  await v.c.openRepeat(1);
  assertEquals(v.fake.callsOf("compare")[0].args, ["Albums/Fond/01 Fafa.wav", "Albums/Fond/01 Fafa(1).wav"]);
  assertEquals(radios(v.doc()).length, 2);
  await v.c.choose("a");
  assertEquals(v.fake.callsOf("planKeep")[0].args, ["Albums/Fond/01 Fafa.wav", "Albums/Fond/01 Fafa(1).wav"]);
  await v.c.confirm();
  assertEquals(v.fake.callsOf("keep")[0].args, ["Albums/Fond/01 Fafa.wav", "Albums/Fond/01 Fafa(1).wav"]);
  assertEquals(v.fake.callsOf("merge").length, 0);
  assertEquals(v.html().includes("Moved 1 file to the holding folder"), true);
});

Deno.test("a byte-identical repeat is decided in its own row: choose shows the plan below it and the confirm keeps", async () => {
  const v = view();
  await v.c.open();
  await v.c.choose("b", 0); // the quick row of repeat 0
  assertEquals(v.fake.callsOf("compare").length, 0); // nothing to compare
  assertEquals(v.fake.callsOf("planKeep")[0].args, ["Albums/Help/07 Ticket(1).mp3", "Albums/Help/07 Ticket.mp3"]);
  await v.c.confirm();
  assertEquals(v.fake.callsOf("keep")[0].args, ["Albums/Help/07 Ticket(1).mp3", "Albums/Help/07 Ticket.mp3"]);
});

Deno.test("choosing in one quick row discards the choice in another", async () => {
  const fake = fakeApi({ rep: () => ({ pairs: [], repeats: [sameBytes, { ...sameBytes, title: "Help!", files: ["a/1.mp3", "a/1(1).mp3"] }] }) });
  let html = "";
  const c = new CurationController(fake.api, (h) => (html = h), () => {});
  await c.open();
  await c.choose("a", 0);
  await c.choose("b", 1);
  const doc = new DOMParser().parseFromString(`<html><body>${html}</body></html>`, "text/html")!;
  const checked = Array.from(doc.querySelectorAll('input[type="radio"]')).filter((r) => r.hasAttribute("checked"));
  assertEquals(checked.length, 1);
  assertEquals(checked[0].getAttribute("data-item"), "1");
});

Deno.test("back returns from a comparison to the list and forgets the choice; close tells the player", async () => {
  const v = view();
  await v.c.open();
  await v.c.openPair(0);
  await v.c.choose("a");
  v.c.back();
  assertEquals(v.html().includes("Albums/Fond"), true);
  assertEquals(radios(v.doc()).filter((r) => r.hasAttribute("checked")).length, 0);
  assertEquals(confirmBtn(v.doc()), null);
  v.c.close();
  assertEquals(v.closed(), 1);
});

Deno.test("an API failure is shown, not thrown, and the confirm stays off", async () => {
  const fake = fakeApi({ fail: "planMerge" });
  let html = "";
  const c = new CurationController(fake.api, (h) => (html = h), () => {});
  await c.open();
  await c.openPair(0);
  await c.choose("a");
  assertEquals(html.includes("server said no"), true);
  const doc = new DOMParser().parseFromString(`<html><body>${html}</body></html>`, "text/html")!;
  assertEquals(confirmBtn(doc)?.hasAttribute("disabled"), true);
});

Deno.test("nothing found says so", async () => {
  const fake = fakeApi({ rep: () => ({ pairs: [], repeats: [] }) });
  let html = "";
  const c = new CurationController(fake.api, (h) => (html = h), () => {});
  await c.open();
  assertEquals(html.includes("No duplicate albums found."), true);
});

Deno.test("text from tags and folders is escaped everywhere", async () => {
  const evil = `<img src=x onerror=alert(1)> "q"`;
  const fake = fakeApi({
    rep: () => ({
      pairs: [{ a: album(evil, evil), b: album("B", "B"), class: "duplicate", score: 1, reasons: [evil] }],
      repeats: [{ album: album(evil, evil), title: evil, files: [evil + ".wav", evil + "(1).wav"], reasons: [evil] }],
    }),
  });
  let html = "";
  const c = new CurationController(fake.api, (h) => (html = h), () => {});
  await c.open();
  assertEquals(html.includes("<img"), false);
  await c.openPair(0);
  assertEquals(html.includes("<img"), false);
  await c.choose("a");
  assertEquals(html.includes("<img"), false);
});

Deno.test("the controller never touches the audio element", async () => {
  const src = await Deno.readTextFile(new URL("./audiobox_curate.ts", import.meta.url));
  for (const word of ["audioEl", "<audio", ".pause(", ".play(", ".load(", "querySelector"]) {
    assertEquals(src.includes(word), false, `audiobox_curate.ts mentions ${word}`);
  }
});

// ---------------------------------------------------------------------------
// Listening while comparing: every file in a comparison has a play button.
// ---------------------------------------------------------------------------

function viewWithPlay() {
  const fake = fakeApi();
  let html = "";
  const played: string[] = [];
  const c = new CurationController(fake.api, (h) => (html = h), () => {}, (id) => played.push(id));
  return { c, played, doc: () => new DOMParser().parseFromString(`<html><body>${html}</body></html>`, "text/html")! };
}

Deno.test("a comparison of two files has a play button for each, naming the file's id", async () => {
  const v = viewWithPlay();
  await v.c.open();
  await v.c.openRepeat(1);
  const buttons = Array.from(v.doc().querySelectorAll('button[data-action="play"]'));
  assertEquals(buttons.map((b) => b.getAttribute("data-id")), ["1", "2"]);
  for (const b of buttons) assertEquals((b.getAttribute("title") ?? "").length > 0, true);
});

Deno.test("a comparison of two albums has a play button on every file, and they stay when a choice is made", async () => {
  const v = viewWithPlay();
  await v.c.open();
  await v.c.openPair(0);
  assertEquals(v.doc().querySelectorAll('button[data-action="play"]').length, 2); // one recording, a file on each side
  await v.c.choose("a");
  assertEquals(v.doc().querySelectorAll('button[data-action="play"]').length, 2);
});

Deno.test("play hands the file's id to the player and changes nothing else", async () => {
  const v = viewWithPlay();
  await v.c.open();
  await v.c.openRepeat(1);
  await v.c.act("play", { id: "2" });
  assertEquals(v.played, ["2"]);
  assertEquals(v.doc().querySelectorAll('input[type="radio"][checked]').length, 0); // playing is not choosing
  await v.c.act("play", { id: "" }); // no id, nothing to play
  assertEquals(v.played, ["2"]);
});

Deno.test("a release pair's comparison can be listened to as well", async () => {
  const v = viewWithPlay();
  await v.c.open();
  await v.c.openPair(1);
  assertEquals(v.doc().querySelectorAll('button[data-action="play"]').length > 0, true);
});

// ---------------------------------------------------------------------------
// Lengths measured while listening: a file that is shorter than its twin is
// cut short, or encoded differently, and the comparison should show it.
// ---------------------------------------------------------------------------

Deno.test("noteDuration - shows the measured length beside that file, and only that file", async () => {
  const v = viewWithPlay();
  await v.c.open();
  await v.c.openRepeat(1);
  assertEquals(v.doc().querySelectorAll(".curate-length").length, 0); // nothing heard yet
  v.c.noteDuration("1", 201);
  v.c.noteDuration("2", 187.4);
  const lengths = Array.from(v.doc().querySelectorAll(".curate-length")).map((e) => e.textContent?.trim());
  assertEquals(lengths, ["3:21", "3:07"]);
});

Deno.test("noteDuration - keeps the choice and the plan, and ignores a bad length or an unknown file", async () => {
  const v = viewWithPlay();
  await v.c.open();
  await v.c.openRepeat(1);
  await v.c.choose("a");
  v.c.noteDuration("1", 201);
  v.c.noteDuration("1", NaN);
  v.c.noteDuration("1", 0);
  v.c.noteDuration("nope", 99);
  assertEquals(v.doc().querySelectorAll('input[type="radio"][checked]').length, 1);
  assertEquals(v.doc().querySelector('button[data-action="confirm"]')?.hasAttribute("disabled"), false);
  assertEquals(Array.from(v.doc().querySelectorAll(".curate-length")).map((e) => e.textContent?.trim()), ["3:21"]);
});

Deno.test("noteDuration - long files show hours and the length is escaped text", async () => {
  const v = viewWithPlay();
  await v.c.open();
  await v.c.openRepeat(1);
  v.c.noteDuration("1", 3725);
  assertEquals(v.doc().querySelector(".curate-length")?.textContent?.trim(), "1:02:05");
});

Deno.test("a repeat of three files is never a quick row, because the byte-identical reason is about two of them", async () => {
  const three = { ...sameBytes, files: ["a/1.mp3", "a/1(1).mp3", "a/1(2).mp3"] };
  const fake = fakeApi({ rep: () => ({ pairs: [], repeats: [three] }) });
  let html = "";
  const c = new CurationController(fake.api, (h) => (html = h), () => {});
  await c.open();
  const doc = new DOMParser().parseFromString(`<html><body>${html}</body></html>`, "text/html")!;
  assertEquals(doc.querySelectorAll('input[type="radio"]').length, 0);
  assertEquals(doc.querySelectorAll('button[data-action="compare-repeat"]').length, 2); // first against each other
});
