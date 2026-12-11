// audiobox service worker. It exists so browsers offer to install audiobox as
// an app, and to say something useful when the server is not running. It caches
// nothing: the page and player come from the audiobox binary, so a cached copy
// could only be stale. Everything under /api/ (including audio, which is
// fetched with Range requests) is left to the browser untouched.
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));

const OFFLINE_PAGE = `<!DOCTYPE html>
<html lang="en"><head><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>audiobox</title>
<style>body{font-family:system-ui,sans-serif;margin:3em auto;max-width:30em;padding:0 1em}</style></head>
<body><h1>audiobox is not running</h1>
<p>Start audiobox on this computer (or the one you share from), then reload this window.</p>
<p><button onclick="location.reload()">Reload</button></p></body></html>`;

self.addEventListener("fetch", (event) => {
  const url = new URL(event.request.url);
  if (url.pathname.startsWith("/api/")) return;
  if (event.request.mode === "navigate") {
    event.respondWith(
      fetch(event.request).catch(() =>
        new Response(OFFLINE_PAGE, {
          status: 503,
          headers: { "Content-Type": "text/html; charset=utf-8" },
        })
      ),
    );
  }
});
