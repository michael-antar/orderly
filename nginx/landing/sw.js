self.addEventListener('install', (event) => event.waitUntil(self.skipWaiting()));

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      // Only retire the old root Workbox precache, not the new app's cache.
      await caches.delete(`workbox-precache-v2-${self.registration.scope}`);
      const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
      await self.registration.unregister();
      await Promise.allSettled(
        windows.flatMap((client) => {
          const { pathname, search, hash } = new URL(client.url);
          return pathname === '/' || pathname === '/index.html' ? [client.navigate('/app/' + search + hash)] : [];
        }),
      );
    })(),
  );
});
