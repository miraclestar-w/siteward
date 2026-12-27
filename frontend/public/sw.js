// SiteWard Offline App Shell Service Worker
// Enables field inspectors in offline weak-current rooms to reload or reopen the PWA
// and continue saving inspection drafts/photos into IndexedDB until connectivity returns.
const CACHE_NAME = 'siteward-shell-v3';

async function precacheBuild(cache) {
  const response = await fetch('/precache-manifest.json', { cache: 'no-store' });
  if (!response.ok) throw new Error('Build manifest unavailable');
  const manifest = await response.json();
  const urls = new Set(APP_SHELL_URLS);
  for (const entry of Object.values(manifest)) {
    for (const file of [entry.file, ...(entry.css || []), ...(entry.assets || [])]) {
      if (typeof file === 'string' && file.startsWith('assets/') && !file.includes('..')) urls.add('/' + file);
    }
  }
  await cache.addAll([...urls]);
}

const APP_SHELL_URLS = ['/', '/index.html', '/manifest.webmanifest', '/siteward-icon.svg'];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then((cache) => precacheBuild(cache))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k))),
      )
      .then(() => self.clients.claim()),
  );
});

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;

  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;

  // Stale-while-revalidate for /catalog/assets/ device faceplates & icons
  if (url.pathname.startsWith('/catalog/assets/')) {
    event.respondWith(
      caches.match(req).then((cached) => {
        const net = fetch(req)
          .then((res) => {
            if (res.ok) {
              const copy = res.clone();
              caches.open(CACHE_NAME).then((c) => c.put(req, copy));
            }
            return res;
          })
          .catch(() => cached);
        return cached || net;
      }),
    );
    return;
  }

  // Never cache dynamic API, metrics, health, or WebSocket endpoints.
  if (
    url.pathname.startsWith('/api/') ||
    url.pathname === '/metrics' ||
    url.pathname === '/healthz' ||
    url.pathname === '/readyz' ||
    url.pathname === '/precache-manifest.json'
  ) {
    return;
  }

  // SPA navigation requests: Network-First with cached index.html fallback when offline.
  if (req.mode === 'navigate') {
    event.respondWith(
      fetch(req)
        .then((res) => {
          if (res.ok) {
            const copy = res.clone();
            event.waitUntil(caches.open(CACHE_NAME).then(async (cache) => {
              await precacheBuild(cache);
              await cache.put('/index.html', copy);
            }).catch(() => undefined));
          }
          return res;
        })
        .catch(async () => {
          const cached = await caches.match('/index.html');
          if (cached) return cached;
          return new Response('SiteWard offline cache unavailable', {
            status: 503,
            headers: { 'Content-Type': 'text/plain; charset=utf-8' },
          });
        }),
    );
    return;
  }

  // Hashed static assets: Cache-First with network populate.
  if (
    url.pathname.startsWith('/assets/') ||
    url.pathname === '/manifest.webmanifest' ||
    url.pathname === '/siteward-icon.svg'
  ) {
    event.respondWith(
      caches.match(req).then((cached) => {
        if (cached) return cached;
        return fetch(req).then((res) => {
          if (res.ok && res.type === 'basic') {
            const copy = res.clone();
            void caches.open(CACHE_NAME).then((cache) => cache.put(req, copy));
          }
          return res;
        });
      }),
    );
  }
});
