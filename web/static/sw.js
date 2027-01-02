// Service worker: keeps the app shell available offline and shows the last data seen when there's no signal.
const VERSION = "fm-v90";
// Never kept in the browser: the website shop's customers (their details are encrypted on the laptop), and keys.
const PRIVATE = /\/(shop|buyers|orders|members|ai|ai-key|picture-key)(\/|$)|\/qr/;
const SHELL = [
  "./", "styles.css", "stickers.ttf", "manifest.webmanifest", "icon-192.png", "icon-512.png",
  "js/app.js", "js/api.js", "js/ui.js", "js/swipe.js", "js/words.js", "js/state.js", "js/scene.js", "js/location.js", "js/label.js", "js/waiting.js",
  "js/pages/auth.js", "js/pages/dashboard.js", "js/pages/animals.js", "js/pages/events.js", "js/pages/breeding.js", "js/pages/breedplan.js",
  "js/pages/health.js", "js/pages/money.js", "js/pages/stock.js", "js/pages/feed.js", "js/pages/growth.js", "js/pages/fish.js", "js/pages/farm.js", "js/pages/scan.js", "js/pages/crops.js", "js/pages/plants.js", "js/pages/apiary.js", "js/pages/stores.js", "js/pages/notes.js", "js/pages/written.js",
  "js/pages/alerts.js", "js/pages/correct.js", "js/pages/worklog.js", "js/pages/family.js", "js/pages/plotcrops.js", "js/pages/trees.js", "js/pages/help.js", "js/pages/ask.js", "js/pages/housing.js", "js/pages/planland.js", "js/pages/planning.js", "js/pages/improve.js", "js/pages/shop.js", "js/pages/markets.js",
];

self.addEventListener("install", (e) => {
  e.waitUntil(caches.open(VERSION).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (e) => {
  e.waitUntil(caches.keys().then((keys) => Promise.all(keys.filter((k) => k !== VERSION).map((k) => caches.delete(k)))).then(() => self.clients.claim()));
});

self.addEventListener("fetch", (e) => {
  const req = e.request;
  if (req.method !== "GET") return;
  const url = new URL(req.url);
  if (url.origin !== location.origin) return;

  if (url.pathname.startsWith("/api/")) {
    // Network first; fall back to the last copy so the farm can still be viewed offline.
    e.respondWith(fetch(req).then((res) => {
      if (res.ok && !PRIVATE.test(url.pathname)) {
        const copy = res.clone();
        caches.open(VERSION + "-data").then((c) => c.put(req, copy));
      }
      return res;
    }).catch(() => caches.open(VERSION + "-data").then((c) => c.match(req)).then((r) => r || new Response(JSON.stringify({ error: "You're offline and this page wasn't saved yet." }), { status: 503, headers: { "Content-Type": "application/json" } }))));
    return;
  }

  // App files: network first so updates arrive, cache when offline.
  e.respondWith(fetch(req).then((res) => {
    if (res.ok) { const copy = res.clone(); caches.open(VERSION).then((c) => c.put(req, copy)); }
    return res;
  }).catch(() => caches.match(req).then((r) => r || caches.match("index.html"))));
});
