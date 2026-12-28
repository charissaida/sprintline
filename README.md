# Sprintline

Manajemen proyek yang ringan: satu binary Go, SQLite bawaan (PostgreSQL opsional), dan PWA Svelte.

## Menjalankan lewat DevCatz

1. Pasang library dan bangun frontend sekali:

   ```sh
   cd web
   npm install
   npm run build
   ```

2. Salin `.env.example` menjadi `.env`, lalu isi nilai yang diberi catatan "DevCatz".
3. Di DevCatz, tambahkan folder proyek ini sebagai site, lalu jalankan. DevCatz menjalankan dua proses: Vite di `https://sprintline.localhost` dan server Go di `https://api.sprintline.localhost`. Perubahan di `web/` langsung terlihat.
4. Buka <https://sprintline.localhost>. Email pendaftaran dan undangan muncul di menu Mail DevCatz.

Notifikasi push berfungsi lewat DevCatz karena alamatnya HTTPS, asalkan server dapat mengakses internet. PWA dan mode offline hanya aktif pada hasil build. Untuk mencobanya, buka `https://api.sprintline.localhost` setelah `npm run build`, lalu jalankan ulang site.

Tanpa DevCatz: jalankan `go run ./cmd/sprintline` dengan `BASE_URL=http://localhost:8080`. Jika `SMTP_HOST` kosong, email disimpan di `data/outbox`.

Komponen tampilan memakai [shadcn-svelte](https://shadcn-svelte.com) di `web/src/lib/components/ui`, dan gaya Sprintline diatur di `web/src/app.css`. Untuk menambah komponen, jalankan `npx shadcn-svelte@1.8.2 add <nama>` di `web/`. Jika ditanya apakah berkas yang ada boleh ditimpa, jawab tidak, karena sebagian sudah disesuaikan. Muat komponen berbasis Bits UI (misalnya Popover, Command, Sheet) lewat `import()` agar halaman awal tetap ringan.

Tampilan tersedia dalam bahasa Indonesia dan Inggris. Teks ditulis dalam bahasa Indonesia di dalam `t('...')`, dan terjemahannya diisi di `web/src/lib/en.ts`. `npm run check` menolak teks di dalam `t()` yang belum diterjemahkan. Terjemahan pesan server ada di `internal/api/lang.go`, dan email di `internal/jobs/worker.go`.

Untuk mengerjakan frontend dengan muat ulang otomatis, jalankan server Go, lalu `npm run dev` di `web/`, dan buka <http://localhost:5173>.

## Memakai PostgreSQL

Atur `DB_DRIVER=postgres` dan `DATABASE_URL` di `.env`. Tabel dibuat otomatis saat aplikasi mulai. Untuk memindahkan data SQLite yang sudah ada:

1. Hentikan aplikasi dan salin folder `data` sebagai backup.
2. Dengan `.env` masih `DB_DRIVER=sqlite`, jalankan `go run ./cmd/sprintline db copy "postgres://..."`. Database tujuan harus kosong. Alamatnya juga bisa diisi lewat `COPY_TO_DATABASE_URL`.
3. Ubah `DB_DRIVER` dan `DATABASE_URL`, lalu jalankan aplikasi. Berkas SQLite tidak diubah.

Lampiran selalu disimpan di `data/files`, juga saat memakai PostgreSQL. Kunci notifikasi push dibuat otomatis di `data/vapid.pem`. Sertakan keduanya dalam setiap backup, dan jangan pernah membagikan `vapid.pem`. Jika kunci itu hilang, tiap perangkat mendaftar ulang sendiri saat aplikasi dibuka.

## Pengujian

```sh
go test ./...
cd web && npm run check
```

Pengujian SQLite selalu berjalan. Untuk PostgreSQL, isi `TEST_POSTGRES_URL`. Tiap pengujian memakai schema sementara yang dihapus setelahnya. Jalankan keduanya sebelum merilis, karena sebagian race condition hanya muncul di PostgreSQL.

## Build produksi

```sh
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/sprintline ./cmd/sprintline
```

Jalankan di belakang reverse proxy HTTPS dengan `BASE_URL=https://...`, SMTP yang nyata, dan `TRUSTED_PROXIES` berisi IP proxy.

## Struktur

| Folder | Isi |
|---|---|
| `cmd/sprintline` | Titik masuk (`serve`, `migrate`, `db copy`) |
| `internal/api` | HTTP, hak akses, pembatasan percobaan, pengujian keamanan |
| `internal/store` | Satu-satunya tempat SQL ditulis |
| `internal/storage` | Berkas lampiran di disk |
| `internal/auth` | Password dan token |
| `internal/jobs` | Email, ringkasan notifikasi, dan push di latar belakang |
| `internal/push` | Pengiriman Web Push |
| `migrations` | Skema per database |
| `web` | Frontend dan PWA |

## Lisensi

[MIT](LICENSE)
