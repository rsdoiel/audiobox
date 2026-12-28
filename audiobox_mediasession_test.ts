import { assertEquals } from "@std/assert";
import {
  MediaControls,
  mediaDetails,
  type MediaSessionIO,
} from "./audiobox_mediasession.ts";

/** A media session that records what it is told. refuse lists actions this
 * pretend browser does not know, which a real one reports by throwing. */
function harness(refuse: string[] = []) {
  const handlers = new Map<string, (d: MediaSessionActionDetails) => void>();
  const positions: (MediaPositionState | undefined)[] = [];
  const session: MediaSessionIO = {
    metadata: null,
    playbackState: "none",
    setActionHandler: (action, handler) => {
      if (refuse.includes(action)) throw new TypeError("not supported");
      if (handler) handlers.set(action, handler);
    },
    setPositionState: (s) => positions.push(s),
  };
  const calls: string[] = [];
  const player = {
    duration: 100,
    position: 50,
    rate: 1,
    play: () => calls.push("play"),
    pause: () => calls.push("pause"),
    previous: () => calls.push("previous"),
    next: () => calls.push("next"),
    seek: (s: number) => calls.push(`seek ${s}`),
  };
  const media = new MediaControls(player, session, (d) => d as MediaMetadata);
  const press = (action: MediaSessionAction, extra = {}) =>
    handlers.get(action)!({ action, ...extra });
  return { media, session, handlers, positions, calls, player, press };
}

Deno.test("mediaDetails - names the track, artists and album", () => {
  const d = mediaDetails({
    Name: "Song",
    ByArtist: [{ name: "A" }, { name: "B" }],
    InAlbum: "Disc",
  });
  assertEquals([d.title, d.artist, d.album], ["Song", "A, B", "Disc"]);
  assertEquals(d.artwork!.map((a) => a.sizes), ["192x192", "512x512"]);
  assertEquals(mediaDetails({}).title, "(untitled)");
});

Deno.test("MediaControls - lock screen buttons drive the player", () => {
  const h = harness();
  h.press("play");
  h.press("pause");
  h.press("previoustrack");
  h.press("nexttrack");
  h.press("seekbackward");
  h.press("seekforward", { seekOffset: 30 });
  h.press("seekto", { seekTime: 12 });
  assertEquals(h.calls, [
    "play",
    "pause",
    "previous",
    "next",
    "seek 40",
    "seek 80",
    "seek 12",
  ]);
});

Deno.test("MediaControls - a seek stays inside the track", () => {
  const h = harness();
  h.press("seekbackward", { seekOffset: 500 });
  h.press("seekforward", { seekOffset: 500 });
  assertEquals(h.calls, ["seek 0", "seek 100"]);
});

Deno.test("MediaControls - an unknown action does not lose the others", () => {
  const h = harness(["seekto"]);
  assertEquals(h.handlers.has("seekto"), false);
  assertEquals(h.handlers.has("nexttrack"), true);
});

Deno.test("MediaControls - track and state are passed on, and cleared", () => {
  const h = harness();
  h.media.track({ Name: "Song" });
  h.media.playing(true);
  assertEquals(h.session.metadata?.title, "Song");
  assertEquals(h.session.playbackState, "playing");
  h.media.playing(false);
  assertEquals(h.session.playbackState, "paused");
  h.media.track(null);
  assertEquals(h.session.metadata, null);
  assertEquals(h.session.playbackState, "none");
});

Deno.test("MediaControls - position is reported only when it makes sense", () => {
  const h = harness();
  h.media.position();
  h.player.duration = NaN;
  h.media.position();
  h.player.duration = Infinity;
  h.media.position();
  assertEquals(h.positions, [{ duration: 100, position: 50, playbackRate: 1 }]);
});

Deno.test("MediaControls - a browser without media sessions is fine", () => {
  const h = harness();
  const media = new MediaControls(h.player, undefined);
  media.track({ Name: "Song" });
  media.playing(true);
  media.position();
  media.track(null);
});
