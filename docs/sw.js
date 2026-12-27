/* 늘 최신 화면을 받고, 인터넷이 끊겼을 때만 저장해 둔 화면을 쓴다. */
var CACHE = 'homepad';
self.addEventListener('install', function () { self.skipWaiting(); });
self.addEventListener('activate', function (e) { e.waitUntil(self.clients.claim()); });
self.addEventListener('fetch', function (e) {
  var req = e.request;
  if (req.method !== 'GET' || new URL(req.url).origin !== self.location.origin) { return; }
  e.respondWith(fetch(req.url, { cache: 'no-cache' }).then(function (res) {
    if (!res.ok) { return res; }
    var copy = res.clone();
    return caches.open(CACHE).then(function (c) { return c.put(req.url, copy); }).then(function () { return res; }, function () { return res; });
  }).catch(function () {
    return caches.match(req.url).then(function (hit) { return hit || Response.error(); });
  }));
});
