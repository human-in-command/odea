// Served at legacy /v2/ui/sw.js to purge old agora-shell-* caches and unregister itself without touching the root SW cache.
self.addEventListener('install', () => self.skipWaiting());

self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    for (const key of await caches.keys())
      if (key.startsWith('agora-shell')) await caches.delete(key);
    await self.registration.unregister();
  })());
});
