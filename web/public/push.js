// Dimuat oleh service worker. Isi pesannya dibuat di internal/jobs/notify.go.
self.addEventListener('push', (event) => {
  const m = event.data.json()
  event.waitUntil(self.registration.showNotification(m.title, { body: m.body, tag: m.tag, renotify: true, icon: '/icon-192.png', data: m.url }))
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const url = new URL(event.notification.data, location.origin).href
  // Halaman lain tidak dipindahkan, karena mungkin memuat tulisan yang belum disimpan.
  event.waitUntil(clients.matchAll({ type: 'window', includeUncontrolled: true }).then((all) => all.find((c) => c.url === url)?.focus() ?? clients.openWindow(url)))
})
