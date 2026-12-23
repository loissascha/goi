// Only serve the packaged files. Never cache user data or third-party requests.
const prefix = `goi:${self.registration.scope}:`;
const version = prefix + "BUILD_VERSION";
const routes = false;
const assets = ["./", "app.wasm", "wasm_exec.js", "app.webmanifest", "icon-192.png", "icon-512.png"]
  .map(path => new URL(path, self.registration.scope).href);
self.addEventListener("install", event => {
  event.waitUntil(caches.open(version).then(cache =>
    cache.addAll(assets.map(url => new Request(url, {cache: "reload"})))));
});
self.addEventListener("activate", event => {
  event.waitUntil((async () => {
    for (const key of await caches.keys()) {
      if (key.startsWith(prefix) && key !== version) await caches.delete(key);
    }
    await self.clients.claim();
  })());
});
self.addEventListener("fetch", event => {
  const {request} = event;
  if (request.method !== "GET") return;
  const url = request.url === self.registration.scope + "index.html" ? assets[0] : request.url;
  if (routes && request.mode === "navigate" && url.startsWith(self.registration.scope)) {
    event.respondWith(fetch(request).catch(async () => (await caches.open(version)).match(assets[0])));
    return;
  }
  if (assets.includes(url)) {
    // A development server can host a different example at this URL on
    // the next launch. Prefer fresh files; the versioned set is for offline.
    event.respondWith(fetch(request).catch(async () => (await caches.open(version)).match(url)));
  }
});
