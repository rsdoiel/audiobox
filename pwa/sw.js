// Keeps the test page itself for offline use. Server requests are not touched.
const CACHE = "abtest-1";
const SHELL = ["./", "index.html", "app.js", "manifest.webmanifest", "icon-192.png", "icon-512.png"];
self.addEventListener("install", (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));
self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (!url.href.startsWith(self.registration.scope)) return;
  e.respondWith(fetch(e.request).catch(() => caches.match(e.request)));
});
