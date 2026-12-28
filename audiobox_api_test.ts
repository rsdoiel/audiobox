import { assertEquals, assertRejects } from "@std/assert";
import {
  type AlbumEntry,
  type AudioInfo,
  AudioInfoAPI,
  type DuplicatesReport,
  type PodcastEpisode,
  type PodcastShowSummary,
  type ScanStatus,
  type Subscription,
} from "./audiobox_api.ts";

type FetchFn = typeof globalThis.fetch;
const originalFetch: FetchFn = globalThis.fetch;

function mockFetch(data: unknown, status = 200): void {
  globalThis.fetch = () =>
    Promise.resolve(
      new Response(JSON.stringify(data), {
        status,
        headers: { "Content-Type": "application/json" },
      }),
    );
}

function restoreFetch(): void {
  globalThis.fetch = originalFetch;
}

Deno.test("listAlbums - returns AlbumEntry array", async () => {
  const fixture: AlbumEntry[] = [
    {
      name: "Bach Partitas",
      displayName: "Bach Partitas",
      dir: "/music/Bach-Partitas",
    },
    {
      name: "Goldberg Variations",
      displayName: "Goldberg Variations",
      dir: "/music/Goldberg-Variations",
    },
  ];
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    const albums = await api.listAlbums();
    assertEquals(albums.length, 2);
    assertEquals(albums[0].name, "Bach Partitas");
    assertEquals(albums[1].name, "Goldberg Variations");
  } finally {
    restoreFetch();
  }
});

Deno.test("listArtists - returns string array", async () => {
  mockFetch(["Glenn Gould", "Johann Sebastian Bach"]);
  try {
    const api = new AudioInfoAPI();
    assertEquals(await api.listArtists(), [
      "Glenn Gould",
      "Johann Sebastian Bach",
    ]);
  } finally {
    restoreFetch();
  }
});

Deno.test("listTitles - returns string array", async () => {
  mockFetch(["Goldberg Variations BWV 988", "Partita No. 1"]);
  try {
    const api = new AudioInfoAPI();
    assertEquals(await api.listTitles(), [
      "Goldberg Variations BWV 988",
      "Partita No. 1",
    ]);
  } finally {
    restoreFetch();
  }
});

Deno.test("listAlbumTracks - requests the exact album-tracks endpoint by dir, not search", async () => {
  let capturedUrl = "";
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(
      new Response(JSON.stringify([]), { status: 200 }),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    await api.listAlbumTracks("Travels");
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/list/album-tracks?dir=Travels",
    );
  } finally {
    restoreFetch();
  }
});

Deno.test("listAlbumTracks - returns AudioInfo array", async () => {
  const fixture = [{ ID: "abc", Name: "Departure Suite" }];
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI();
    const results = await api.listAlbumTracks("Travels");
    assertEquals(results.length, 1);
    assertEquals(results[0].Name, "Departure Suite");
  } finally {
    restoreFetch();
  }
});

Deno.test("queryTracks - no filters requests /api/tracks with no query string", async () => {
  let capturedUrl = "";
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(new Response(JSON.stringify([]), { status: 200 }));
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    await api.queryTracks({});
    assertEquals(capturedUrl, "http://localhost:8010/api/tracks");
  } finally {
    restoreFetch();
  }
});

Deno.test("queryTracks - encodes artist, year range, and exclude folders", async () => {
  let capturedUrl = "";
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(new Response(JSON.stringify([]), { status: 200 }));
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    await api.queryTracks({
      artist: "eagles",
      yearFrom: 1965,
      yearTo: 1975,
      excludeFolders: ["Holiday Music", "Skip"],
    });
    const url = new URL(capturedUrl);
    assertEquals(url.pathname, "/api/tracks");
    assertEquals(url.searchParams.get("artist"), "eagles");
    assertEquals(url.searchParams.get("yearFrom"), "1965");
    assertEquals(url.searchParams.get("yearTo"), "1975");
    assertEquals(url.searchParams.get("exclude"), "Holiday Music,Skip");
  } finally {
    restoreFetch();
  }
});

Deno.test("queryTracks - returns AudioInfo array", async () => {
  const fixture = [{ ID: "abc", Name: "Hotel California" }];
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI();
    const results = await api.queryTracks({ artist: "eagles" });
    assertEquals(results.length, 1);
    assertEquals(results[0].Name, "Hotel California");
  } finally {
    restoreFetch();
  }
});

Deno.test("search - encodes query in URL", async () => {
  let capturedUrl = "";
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(
      new Response(JSON.stringify([]), { status: 200 }),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    await api.search("artist:Glenn Gould");
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/search?q=artist%3AGlenn%20Gould",
    );
  } finally {
    restoreFetch();
  }
});

Deno.test("search - returns AudioInfo array", async () => {
  const fixture = [{ ID: "abc", Name: "Goldberg Variations" }];
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI();
    const results = await api.search("Bach");
    assertEquals(results.length, 1);
    assertEquals(results[0].Name, "Goldberg Variations");
  } finally {
    restoreFetch();
  }
});

Deno.test("show - returns AudioInfo on success", async () => {
  const fixture: Partial<AudioInfo> = {
    ID: "test-uuid",
    Name: "Goldberg Variations",
    InAlbum: "Bach: Goldberg Variations",
  };
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI();
    const info = await api.show("test-uuid");
    assertEquals(info.ID, "test-uuid");
    assertEquals(info.Name, "Goldberg Variations");
  } finally {
    restoreFetch();
  }
});

Deno.test("show - throws on 404", async () => {
  mockFetch({ error: "record not found" }, 404);
  try {
    const api = new AudioInfoAPI();
    await assertRejects(() => api.show("bad-id"), Error, "record not found");
  } finally {
    restoreFetch();
  }
});

Deno.test("startScan - returns started status on 202", async () => {
  mockFetch({ status: "started", started_at: "2024-01-01T00:00:00Z" }, 202);
  try {
    const api = new AudioInfoAPI();
    const result = await api.startScan();
    assertEquals(result.status, "started");
  } finally {
    restoreFetch();
  }
});

Deno.test("startScan - throws on 409 conflict", async () => {
  mockFetch({ error: "scan already in progress" }, 409);
  try {
    const api = new AudioInfoAPI();
    await assertRejects(
      () => api.startScan(),
      Error,
      "scan already in progress",
    );
  } finally {
    restoreFetch();
  }
});

Deno.test("scanStatus - returns idle status", async () => {
  const fixture: ScanStatus = { status: "idle" };
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI();
    const s = await api.scanStatus();
    assertEquals(s.status, "idle");
  } finally {
    restoreFetch();
  }
});

Deno.test("scanStatus - returns running with timestamps", async () => {
  const fixture: ScanStatus = {
    status: "running",
    started_at: "2024-01-01T00:00:00Z",
  };
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI();
    const s = await api.scanStatus();
    assertEquals(s.status, "running");
    assertEquals(s.started_at, "2024-01-01T00:00:00Z");
  } finally {
    restoreFetch();
  }
});

Deno.test("audioUrl - constructs URL without fetch", () => {
  const api = new AudioInfoAPI("http://localhost:8010");
  assertEquals(
    api.audioUrl("550e8400-e29b-41d4-a716-446655440000"),
    "http://localhost:8010/api/audio/550e8400-e29b-41d4-a716-446655440000",
  );
});

Deno.test("audioUrl - strips trailing slash from baseUrl", () => {
  const api = new AudioInfoAPI("http://localhost:8010/");
  assertEquals(
    api.audioUrl("abc"),
    "http://localhost:8010/api/audio/abc",
  );
});

Deno.test("audioUrl - works with empty baseUrl (same-origin)", () => {
  const api = new AudioInfoAPI();
  assertEquals(api.audioUrl("xyz"), "/api/audio/xyz");
});

Deno.test("opmlExportUrl - constructs URL without fetch", () => {
  const api = new AudioInfoAPI("http://localhost:8010");
  assertEquals(
    api.opmlExportUrl("550e8400-e29b-41d4-a716-446655440000"),
    "http://localhost:8010/api/playlists/550e8400-e29b-41d4-a716-446655440000/opml",
  );
});

Deno.test("importPlaylistOPML - posts multipart form with file and optional name", async () => {
  let capturedUrl = "";
  let capturedInit: RequestInit | undefined;
  globalThis.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    capturedUrl = String(input);
    capturedInit = init;
    return Promise.resolve(
      new Response(
        JSON.stringify({
          id: "x",
          name: "My Mix",
          trackCount: 1,
          imported: 1,
          skipped: 0,
        }),
        { status: 201 },
      ),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    const file = new File(["<opml></opml>"], "playlist.opml", {
      type: "text/x-opml+xml",
    });
    const result = await api.importPlaylistOPML(file, "My Mix");
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/playlists/import-opml",
    );
    assertEquals(capturedInit?.method, "POST");
    const form = capturedInit?.body as FormData;
    assertEquals(form.get("file") instanceof File, true);
    assertEquals(form.get("name"), "My Mix");
    assertEquals(result.imported, 1);
    assertEquals(result.name, "My Mix");
  } finally {
    restoreFetch();
  }
});

Deno.test("importPlaylistOPML - omits name field when not provided", async () => {
  let capturedInit: RequestInit | undefined;
  globalThis.fetch = (_input: RequestInfo | URL, init?: RequestInit) => {
    capturedInit = init;
    return Promise.resolve(
      new Response(
        JSON.stringify({
          id: "x",
          name: "Imported Playlist",
          trackCount: 0,
          imported: 0,
          skipped: 0,
        }),
        { status: 201 },
      ),
    );
  };
  try {
    const api = new AudioInfoAPI();
    const file = new File(["<opml></opml>"], "playlist.opml");
    await api.importPlaylistOPML(file);
    const form = capturedInit?.body as FormData;
    assertEquals(form.get("name"), null);
  } finally {
    restoreFetch();
  }
});

Deno.test("importPlaylistOPML - throws on error response", async () => {
  mockFetch({ error: "bad opml" }, 400);
  try {
    const api = new AudioInfoAPI();
    const file = new File(["not xml"], "bad.opml");
    await assertRejects(() => api.importPlaylistOPML(file), Error, "bad opml");
  } finally {
    restoreFetch();
  }
});

// ---------------------------------------------------------------------------
// Podcasts
// ---------------------------------------------------------------------------

Deno.test("listPodcastSubscriptions - returns Subscription array", async () => {
  const fixture: Subscription[] = [
    {
      Label: "Marketplace",
      FeedURL: "https://feeds.publicradio.org/public_feeds/marketplace",
    },
  ];
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI();
    const subs = await api.listPodcastSubscriptions();
    assertEquals(subs.length, 1);
    assertEquals(subs[0].Label, "Marketplace");
  } finally {
    restoreFetch();
  }
});

Deno.test("addPodcastSubscription - posts label and feedURL, returns updated list", async () => {
  let capturedUrl = "";
  let capturedInit: RequestInit | undefined;
  globalThis.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    capturedUrl = String(input);
    capturedInit = init;
    return Promise.resolve(
      new Response(
        JSON.stringify([{
          Label: "Radiolab",
          FeedURL: "https://feeds.wnyc.org/radiolab",
        }]),
        { status: 200 },
      ),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    const subs = await api.addPodcastSubscription(
      "Radiolab",
      "https://feeds.wnyc.org/radiolab",
    );
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/podcasts/subscriptions",
    );
    assertEquals(capturedInit?.method, "POST");
    assertEquals(
      JSON.parse(capturedInit?.body as string),
      { label: "Radiolab", feedURL: "https://feeds.wnyc.org/radiolab" },
    );
    assertEquals(subs[0].Label, "Radiolab");
  } finally {
    restoreFetch();
  }
});

Deno.test("addPodcastSubscription - throws on 400 for empty fields", async () => {
  mockFetch({ error: "label and feed URL are both required" }, 400);
  try {
    const api = new AudioInfoAPI();
    await assertRejects(
      () => api.addPodcastSubscription("", ""),
      Error,
      "label and feed URL are both required",
    );
  } finally {
    restoreFetch();
  }
});

Deno.test("startPodcastSync - returns started status on 202", async () => {
  mockFetch({ status: "started", started_at: "2024-01-01T00:00:00Z" }, 202);
  try {
    const api = new AudioInfoAPI();
    const result = await api.startPodcastSync();
    assertEquals(result.status, "started");
  } finally {
    restoreFetch();
  }
});

Deno.test("startPodcastSync - throws on 409 conflict", async () => {
  mockFetch({ error: "podcast sync already in progress" }, 409);
  try {
    const api = new AudioInfoAPI();
    await assertRejects(
      () => api.startPodcastSync(),
      Error,
      "podcast sync already in progress",
    );
  } finally {
    restoreFetch();
  }
});

Deno.test("podcastSyncStatus - returns completed status with counts", async () => {
  mockFetch({ status: "completed", feeds_checked: 1, new_episodes: 3 });
  try {
    const api = new AudioInfoAPI();
    const s = await api.podcastSyncStatus();
    assertEquals(s.status, "completed");
    assertEquals(s.feeds_checked, 1);
    assertEquals(s.new_episodes, 3);
  } finally {
    restoreFetch();
  }
});

Deno.test("listPodcastShows - returns PodcastShowSummary array", async () => {
  const fixture: PodcastShowSummary[] = [
    {
      label: "Marketplace",
      feedURL: "https://feeds.publicradio.org/public_feeds/marketplace",
      episodeCount: 5,
    },
  ];
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI();
    const shows = await api.listPodcastShows();
    assertEquals(shows.length, 1);
    assertEquals(shows[0].episodeCount, 5);
  } finally {
    restoreFetch();
  }
});

Deno.test("listPodcastShowEpisodes - encodes label in URL", async () => {
  let capturedUrl = "";
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(new Response(JSON.stringify([]), { status: 200 }));
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    await api.listPodcastShowEpisodes("Test Show");
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/podcasts/shows/Test%20Show/episodes",
    );
  } finally {
    restoreFetch();
  }
});

Deno.test("listPodcastShowEpisodes - returns PodcastEpisode array", async () => {
  const fixture: Partial<PodcastEpisode>[] = [{
    ID: "ep-1",
    Title: "Episode One",
    Status: "new",
  }];
  mockFetch(fixture);
  try {
    const api = new AudioInfoAPI();
    const episodes = await api.listPodcastShowEpisodes("Test Show");
    assertEquals(episodes.length, 1);
    assertEquals(episodes[0].Title, "Episode One");
  } finally {
    restoreFetch();
  }
});

Deno.test("downloadPodcastEpisode - posts to the download endpoint", async () => {
  let capturedUrl = "";
  let capturedInit: RequestInit | undefined;
  globalThis.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    capturedUrl = String(input);
    capturedInit = init;
    return Promise.resolve(
      new Response(JSON.stringify({ ID: "ep-1", Status: "downloaded" }), {
        status: 200,
      }),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    const ep = await api.downloadPodcastEpisode("ep-1");
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/podcasts/episodes/ep-1/download",
    );
    assertEquals(capturedInit?.method, "POST");
    assertEquals(ep.Status, "downloaded");
  } finally {
    restoreFetch();
  }
});

Deno.test("markPodcastEpisodeListened - posts to the listened endpoint", async () => {
  let capturedUrl = "";
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(
      new Response(JSON.stringify({ ID: "ep-1", Status: "listened" }), {
        status: 200,
      }),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    const ep = await api.markPodcastEpisodeListened("ep-1");
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/podcasts/episodes/ep-1/listened",
    );
    assertEquals(ep.Status, "listened");
  } finally {
    restoreFetch();
  }
});

Deno.test("markPodcastEpisodeUnlistened - posts to the unlistened endpoint", async () => {
  let capturedUrl = "";
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(
      new Response(JSON.stringify({ ID: "ep-1", Status: "downloaded" }), {
        status: 200,
      }),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    const ep = await api.markPodcastEpisodeUnlistened("ep-1");
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/podcasts/episodes/ep-1/unlistened",
    );
    assertEquals(ep.Status, "downloaded");
  } finally {
    restoreFetch();
  }
});

Deno.test("setPodcastEpisodeKeep - posts keep flag as JSON body", async () => {
  let capturedInit: RequestInit | undefined;
  globalThis.fetch = (_input: RequestInfo | URL, init?: RequestInit) => {
    capturedInit = init;
    return Promise.resolve(
      new Response(JSON.stringify({ ID: "ep-1", Keep: true }), { status: 200 }),
    );
  };
  try {
    const api = new AudioInfoAPI();
    const ep = await api.setPodcastEpisodeKeep("ep-1", true);
    assertEquals(JSON.parse(capturedInit?.body as string), { keep: true });
    assertEquals(ep.Keep, true);
  } finally {
    restoreFetch();
  }
});

Deno.test("deletePodcastEpisode - sends DELETE and returns confirmation", async () => {
  let capturedInit: RequestInit | undefined;
  globalThis.fetch = (_input: RequestInfo | URL, init?: RequestInit) => {
    capturedInit = init;
    return Promise.resolve(
      new Response(JSON.stringify({ status: "deleted", id: "ep-1" }), {
        status: 200,
      }),
    );
  };
  try {
    const api = new AudioInfoAPI();
    const r = await api.deletePodcastEpisode("ep-1");
    assertEquals(capturedInit?.method, "DELETE");
    assertEquals(r.status, "deleted");
  } finally {
    restoreFetch();
  }
});

Deno.test("migratePodcastEpisode - posts destination as JSON body", async () => {
  let capturedUrl = "";
  let capturedInit: RequestInit | undefined;
  globalThis.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    capturedUrl = String(input);
    capturedInit = init;
    return Promise.resolve(
      new Response(
        JSON.stringify({ status: "migrated", audio_id: "audio-1" }),
        { status: 200 },
      ),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    const r = await api.migratePodcastEpisode("ep-1", "Classical/Lectures");
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/podcasts/episodes/ep-1/migrate",
    );
    assertEquals(JSON.parse(capturedInit?.body as string), {
      destination: "Classical/Lectures",
    });
    assertEquals(r.audio_id, "audio-1");
  } finally {
    restoreFetch();
  }
});

Deno.test("startPodcastSweep - returns started status on 202", async () => {
  mockFetch({ status: "started", started_at: "2024-01-01T00:00:00Z" }, 202);
  try {
    const api = new AudioInfoAPI();
    const result = await api.startPodcastSweep();
    assertEquals(result.status, "started");
  } finally {
    restoreFetch();
  }
});

Deno.test("podcastSweepStatus - returns completed status with episodes_removed", async () => {
  mockFetch({ status: "completed", episodes_removed: 2 });
  try {
    const api = new AudioInfoAPI();
    const s = await api.podcastSweepStatus();
    assertEquals(s.status, "completed");
    assertEquals(s.episodes_removed, 2);
  } finally {
    restoreFetch();
  }
});

Deno.test("podcastEpisodeAudioUrl - constructs URL without fetch", () => {
  const api = new AudioInfoAPI("http://localhost:8010");
  assertEquals(
    api.podcastEpisodeAudioUrl("ep-1"),
    "http://localhost:8010/api/podcasts/episodes/ep-1/audio",
  );
});

Deno.test("listGenres - returns string array from /api/list/genres", async () => {
  let capturedUrl = "";
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(
      new Response(JSON.stringify(["Jazz", "Rock"]), { status: 200 }),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    assertEquals(await api.listGenres(["A B"]), ["Jazz", "Rock"]);
    const url = new URL(capturedUrl);
    assertEquals(url.pathname, "/api/list/genres");
    assertEquals(url.searchParams.get("exclude"), "A B");
  } finally {
    restoreFetch();
  }
});

Deno.test("queryTracks - sends genre", async () => {
  let capturedUrl = "";
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(new Response(JSON.stringify([]), { status: 200 }));
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    await api.queryTracks({ genre: "R&B/Soul" });
    assertEquals(new URL(capturedUrl).searchParams.get("genre"), "R&B/Soul");
  } finally {
    restoreFetch();
  }
});

Deno.test("downloadPodcastShow - posts the count as JSON to the show's download endpoint", async () => {
  let capturedUrl = "";
  let capturedInit: RequestInit | undefined;
  globalThis.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    capturedUrl = String(input);
    capturedInit = init;
    return Promise.resolve(
      new Response(JSON.stringify({ status: "started", started_at: "t" }), {
        status: 202,
      }),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    const s = await api.downloadPodcastShow("Heather Cox Richardson", 7);
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/podcasts/shows/Heather%20Cox%20Richardson/download",
    );
    assertEquals(capturedInit?.method, "POST");
    assertEquals(JSON.parse(String(capturedInit?.body)), { count: 7 });
    assertEquals(s.status, "started");
  } finally {
    restoreFetch();
  }
});

Deno.test("downloadPodcastShow - surfaces the server's error message", async () => {
  globalThis.fetch = () =>
    Promise.resolve(
      new Response(JSON.stringify({ error: "podcast download already in progress" }), {
        status: 409,
      }),
    );
  try {
    const api = new AudioInfoAPI();
    let msg = "";
    try {
      await api.downloadPodcastShow("X", 3);
    } catch (e) {
      msg = (e as Error).message;
    }
    assertEquals(msg, "podcast download already in progress");
  } finally {
    restoreFetch();
  }
});

Deno.test("podcastDownloadStatus - returns progress while running and counts when done", async () => {
  mockFetch({ status: "running", show: "X", done: 1, total: 4 });
  try {
    const api = new AudioInfoAPI();
    const s = await api.podcastDownloadStatus();
    assertEquals(s.status, "running");
    assertEquals(s.done, 1);
    assertEquals(s.total, 4);
  } finally {
    restoreFetch();
  }
  mockFetch({ status: "completed", requested: 4, downloaded: 3, failed: 1, errors: ["a: boom"] });
  try {
    const s = await new AudioInfoAPI().podcastDownloadStatus();
    assertEquals(s.downloaded, 3);
    assertEquals(s.failed, 1);
    assertEquals(s.errors, ["a: boom"]);
  } finally {
    restoreFetch();
  }
});

Deno.test("downloadPodcastShowSince - posts since and until as JSON", async () => {
  let capturedUrl = "";
  let capturedInit: RequestInit | undefined;
  globalThis.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    capturedUrl = String(input);
    capturedInit = init;
    return Promise.resolve(
      new Response(JSON.stringify({ status: "started", started_at: "t" }), { status: 202 }),
    );
  };
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    await api.downloadPodcastShowSince("Radiolab", "2026-08-02T12:00:00Z");
    assertEquals(capturedUrl, "http://localhost:8010/api/podcasts/shows/Radiolab/download");
    assertEquals(JSON.parse(String(capturedInit?.body)), { since: "2026-08-02T12:00:00Z" });
    await api.downloadPodcastShowSince("Radiolab", "2026-08-02", "2026-08-09");
    assertEquals(JSON.parse(String(capturedInit?.body)), { since: "2026-08-02", until: "2026-08-09" });
  } finally {
    restoreFetch();
  }
});

Deno.test("removePodcastSubscription - sends DELETE for the encoded label and returns what is left", async () => {
  let capturedUrl = "";
  let capturedInit: RequestInit | undefined;
  const restoreFetch = ((orig) => {
    globalThis.fetch = (input: string | URL | Request, init?: RequestInit) => {
      capturedUrl = String(input);
      capturedInit = init;
      return Promise.resolve(
        new Response(JSON.stringify([{ Label: "Stay", FeedURL: "https://a/feed" }]), { status: 200 }),
      );
    };
    return () => {
      globalThis.fetch = orig;
    };
  })(globalThis.fetch);
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    const left = await api.removePodcastSubscription("Tiny Desk, Live");
    assertEquals(
      capturedUrl,
      "http://localhost:8010/api/podcasts/subscriptions/Tiny%20Desk%2C%20Live",
    );
    assertEquals(capturedInit?.method, "DELETE");
    assertEquals(left[0].Label, "Stay");
  } finally {
    restoreFetch();
  }
});

Deno.test("removePodcastSubscription - throws the server's message on 404", async () => {
  mockFetch({ error: "no subscription named x" }, 404);
  try {
    const api = new AudioInfoAPI();
    await assertRejects(
      () => api.removePodcastSubscription("x"),
      Error,
      "no subscription named x",
    );
  } finally {
    restoreFetch();
  }
});

Deno.test("listDuplicates - asks /api/duplicates and returns the report", async () => {
  let capturedUrl = "";
  const fixture: DuplicatesReport = {
    pairs: [{
      a: { name: "Fond", displayName: "Fond", dir: "Albums/Fond" },
      b: { name: "Fondo", displayName: "Fondo", dir: "Albums/Fondo" },
      class: "duplicate",
      score: 95,
      reasons: ["11 of 11 recordings are in both"],
    }],
    repeats: [],
  };
  globalThis.fetch = (input: RequestInfo | URL) => {
    capturedUrl = String(input);
    return Promise.resolve(new Response(JSON.stringify(fixture), { status: 200 }));
  };
  try {
    const rep = await new AudioInfoAPI().listDuplicates();
    assertEquals(capturedUrl.endsWith("/api/duplicates"), true);
    assertEquals(rep.pairs[0].class, "duplicate");
  } finally {
    restoreFetch();
  }
});

Deno.test("listDuplicates - null lists come back as empty lists", async () => {
  mockFetch({ pairs: null, repeats: null });
  try {
    const rep = await new AudioInfoAPI().listDuplicates();
    assertEquals(rep.pairs, []);
    assertEquals(rep.repeats, []);
  } finally {
    restoreFetch();
  }
});

// ---------------------------------------------------------------------------
// Compare, merge and keep (audiobox/DS-0005)
// ---------------------------------------------------------------------------

function captureFetch(data: unknown, status = 200) {
  const seen: { url: string; method: string; body: string; headers: Record<string, string> } = { url: "", method: "", body: "", headers: {} };
  globalThis.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    seen.url = String(input);
    seen.method = init?.method ?? "GET";
    seen.body = String(init?.body ?? "");
    seen.headers = (init?.headers ?? {}) as Record<string, string>;
    return Promise.resolve(new Response(JSON.stringify(data), { status, headers: { "Content-Type": "application/json" } }));
  };
  return seen;
}

Deno.test("compare - GETs /api/duplicates/compare with both albums encoded", async () => {
  const seen = captureFetch({ kind: "albums", rows: [] });
  try {
    await new AudioInfoAPI().compare("Albums/Fond & Co", "Albums/Fondo");
    assertEquals(seen.method, "GET");
    assertEquals(seen.url.endsWith("/api/duplicates/compare?a=Albums%2FFond%20%26%20Co&b=Albums%2FFondo"), true, seen.url);
  } finally {
    restoreFetch();
  }
});

for (
  const [method, path] of [
    ["planMerge", "/api/merge/plan"],
    ["merge", "/api/merge"],
    ["planKeep", "/api/merge/track/plan"],
    ["keep", "/api/merge/track"],
  ] as const
) {
  Deno.test(`${method} - POSTs {keep, drop} as JSON to ${path}`, async () => {
    const seen = captureFetch({});
    try {
      await new AudioInfoAPI()[method]("K", "D");
      assertEquals(seen.method, "POST");
      assertEquals(seen.url.endsWith(path), true, seen.url);
      assertEquals(JSON.parse(seen.body), { keep: "K", drop: "D" });
      assertEquals(seen.headers["Content-Type"], "application/json");
    } finally {
      restoreFetch();
    }
  });

  Deno.test(`${method} - a refusal rejects with the server's reason`, async () => {
    captureFetch({ error: "this is a release pair" }, 400);
    try {
      let msg = "";
      try {
        await new AudioInfoAPI()[method]("K", "D");
      } catch (e) {
        msg = (e as Error).message;
      }
      assertEquals(msg, "this is a release pair");
    } finally {
      restoreFetch();
    }
  });
}

Deno.test("listAlbums - names a shelf, with or without exclusions", async () => {
  const urls: string[] = [];
  globalThis.fetch = ((input: string | URL | Request) => {
    urls.push(String(input));
    return Promise.resolve(new Response("[]"));
  }) as typeof fetch;
  try {
    const api = new AudioInfoAPI("http://localhost:8010");
    await api.listAlbums();
    await api.listAlbums([], "theater");
    await api.listAlbums(["Books/A B"], "books");
    assertEquals(urls.map((u) => u.slice(u.indexOf("/api"))), [
      "/api/list/albums",
      "/api/list/albums?shelf=theater",
      "/api/list/albums?exclude=Books%2FA%20B&shelf=books",
    ]);
  } finally {
    restoreFetch();
  }
});
