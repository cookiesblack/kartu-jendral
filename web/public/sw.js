// Hanya ada supaya Chrome di Android mau menawarkan pemasangan ke layar utama.
// Tidak menyimpan apa pun, jadi halaman selalu versi terbaru dari server.
// WebSocket dan semua alamat /api/ tidak lewat sini.
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

const offline = `<!doctype html><html lang="id"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Jendral</title>
<body style="margin:0;min-height:100vh;display:grid;place-content:center;gap:16px;padding:24px;text-align:center;background:#230b11;color:#fbf4e4;font:18px system-ui">
<p>Belum ada internet. Sambungkan dulu, lalu coba lagi.</p><a href="" style="color:#f0b43c">Coba lagi</a></body></html>`;

self.addEventListener("fetch", (e) => {
  if (e.request.mode !== "navigate" || new URL(e.request.url).pathname.startsWith("/api/")) return;
  e.respondWith(fetch(e.request).catch(() => new Response(offline, { status: 503, headers: { "Content-Type": "text/html; charset=utf-8" } })));
});
