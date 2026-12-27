const $ = (id) => document.getElementById(id);
const log = (m) => { $("log").textContent += m + "\n"; };
const server = () => $("server").value.trim().replace(/\/+$/, "");
$("server").value = localStorage.getItem("abtest.server") || "";

// Chrome needs to be told a plain http address is on the local network.
const get = (path) => {
  localStorage.setItem("abtest.server", server());
  const init = server().startsWith("http:") ? { targetAddressSpace: "local" } : {};
  return fetch(server() + path, init).then((r) => {
    if (!r.ok) throw new Error("HTTP " + r.status);
    return r;
  });
};

const db = () => new Promise((res, rej) => {
  const q = indexedDB.open("audiobox-offline-test", 1);
  q.onupgradeneeded = () => q.result.createObjectStore("tracks");
  q.onsuccess = () => res(q.result);
  q.onerror = () => rej(q.error);
});
const run = async (mode, fn) => {
  const tx = (await db()).transaction("tracks", mode);
  const q = fn(tx.objectStore("tracks"));
  return new Promise((res, rej) => {
    tx.oncomplete = () => res(q.result);
    tx.onerror = tx.onabort = () => rej(tx.error);
  });
};

const firstTrack = async () => {
  const tracks = await (await get("/api/tracks")).json();
  if (!tracks.length) throw new Error("the server has no tracks");
  return tracks[0].id || tracks[0].ID;
};

const step = (id, name, fn) => $(id).addEventListener("click", async () => {
  try { log(name + ": " + await fn()); }
  catch (e) { log(name + " FAILED: " + e.name + ": " + e.message); }
});

step("status", "contact", async () => {
  const s = await (await get("/api/status")).json();
  return `ok, audiobox ${s.version}, ${s.track_count} track(s), writable: ${s.writable}`;
});
step("save", "save", async () => {
  const id = await firstTrack();
  const blob = await (await get("/api/audio/" + encodeURIComponent(id))).blob();
  await run("readwrite", (s) => s.put(blob, "test"));
  // Firefox asks the user about this, so do not wait for the answer.
  navigator.storage?.persist?.().then((kept) => log("persistent storage: " + kept));
  return `ok, ${blob.size} bytes`;
});
step("play", "play saved", async () => {
  const blob = await run("readonly", (s) => s.get("test"));
  if (!blob) throw new Error("nothing saved yet");
  $("audio").src = URL.createObjectURL(blob);
  await $("audio").play();
  return "ok, playing the saved copy";
});
step("stream", "stream", async () => {
  $("audio").src = server() + "/api/audio/" + encodeURIComponent(await firstTrack());
  await $("audio").play();
  return "ok, playing from " + $("audio").src;
});

log(`${location.origin} secure: ${isSecureContext}\n${navigator.userAgent}`);
navigator.serviceWorker?.register("sw.js").then(
  () => log("offline copy: registered"),
  (e) => log("offline copy FAILED: " + e.message),
);
