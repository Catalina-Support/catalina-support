// Development service worker: it exists so the browser considers the app
// installable, and it deliberately caches nothing. Production uses Angular's
// service worker with ngsw-config.json.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));
self.addEventListener('fetch', (event) => {
  event.respondWith(fetch(event.request));
});
