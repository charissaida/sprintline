# Sprintline

Sprintline adalah aplikasi manajemen proyek untuk tim yang bisa dipasang di server sendiri. Tim dapat mencatat tugas, membaginya ke dalam sprint, menyusun jadwal, dan menulis dokumentasi di satu tempat.

Aplikasinya dibuat seringan mungkin: server berupa satu berkas program Go dengan database SQLite, tanpa layanan lain yang wajib dipasang. Tampilannya dapat dipasang di HP dan komputer sebagai PWA.

## Fitur

**Tugas**
- Status yang dapat diatur per proyek, prioritas, penanggung jawab, label, poin, tanggal, dan tugas induk
- Deskripsi dengan format teks, komentar, `@sebutan`, riwayat perubahan, dan lampiran (maksimal 10 MB per berkas, 1 GB per ruang kerja, 5 GB per orang)
- Perubahan dari anggota lain langsung terlihat tanpa memuat ulang halaman

**Tampilan**
- Daftar, papan Kanban, tabel, kalender, dan Gantt
- Saringan gabungan yang dapat disimpan dan dibagikan ke tim

**Perencanaan**
- Sprint dengan grafik burndown
- Modul untuk mengelompokkan pekerjaan besar
- Ringkasan proyek: tugas yang perlu perhatian, beban per orang, dan aktivitas terbaru

**Dokumentasi dan data**
- Halaman dengan tabel, perintah `/`, dan penguncian. Teksnya dapat dijadikan tugas.
- Impor dari CSV dengan pencocokan kolom, serta ekspor ke CSV dan JSON

**Tim dan akses**
- Ruang kerja dengan peran admin, anggota, dan tamu, serta proyek privat
- Undangan lewat email atau tautan
- Notifikasi di aplikasi, email, dan push ke perangkat

**Kenyamanan**
- Bahasa Indonesia dan Inggris, mode terang dan gelap
- Data yang pernah dibuka tetap dapat dibaca saat offline

## Teknologi

| Bagian | Yang dipakai |
|---|---|
| Server | Go, `net/http` |
| Database | SQLite (bawaan) atau PostgreSQL |
| Tampilan | Svelte 5, Tailwind CSS, shadcn-svelte, Tiptap |

## Menjalankan di komputer sendiri

Yang diperlukan: [Go](https://go.dev/dl/) 1.27.5 atau lebih baru, dan [Node.js](https://nodejs.org) versi LTS 22.12 atau lebih baru.

```sh
git clone https://github.com/charissaida/sprintline.git
cd sprintline

# Bangun tampilan
cd web
npm ci
npm run build
cd ..

# Jalankan server
go run ./cmd/sprintline
```

Buka <http://localhost:8080>, lalu buat akun. Selama email belum diatur, tautan pendaftaran tidak dikirim, tetapi disimpan sebagai berkas di `data/outbox`. Buka berkas terbaru di folder itu dan ikuti tautannya.

Database dan tabelnya dibuat otomatis di folder `data`.

## Pengaturan

Tanpa pengaturan apa pun, aplikasi berjalan di `localhost:8080` dengan SQLite. Untuk mengubahnya, salin `.env.example` menjadi `.env`, atau pakai environment variable.

| Nama | Bawaan | Kegunaan |
|---|---|---|
| `BASE_URL` | `http://localhost:8080` | Alamat yang dibuka pengguna, dipakai juga untuk tautan di email. Wajib `https://` selain untuk localhost. |
| `LISTEN_HOST`, `PORT` | `127.0.0.1`, `8080` | Alamat dan port server |
| `DATA_DIR` | `./data` | Folder database, lampiran, dan kunci push |
| `DB_DRIVER` | `sqlite` | `sqlite` atau `postgres` |
| `DATABASE_URL` | `DATA_DIR/sprintline.db` | Wajib diisi untuk PostgreSQL |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD` | port `587` | Pengiriman email. Jika `SMTP_HOST` kosong, email disimpan di `DATA_DIR/outbox`. |
| `MAIL_FROM` | `Sprintline <no-reply@localhost>` | Pengirim email |
| `TRUSTED_PROXIES` | kosong | IP atau CIDR reverse proxy, dipisah koma |

### Memakai PostgreSQL

Atur `DB_DRIVER=postgres` dan `DATABASE_URL`. Jika PostgreSQL berada di server lain, `DATABASE_URL` wajib memakai `sslmode=verify-full`. Tabel dibuat otomatis saat aplikasi mulai. Untuk memindahkan data SQLite yang sudah ada:

1. Hentikan aplikasi dan salin folder `data` sebagai cadangan.
2. Dengan `DB_DRIVER=sqlite`, jalankan `go run ./cmd/sprintline db copy "postgres://..."`. Database tujuan harus kosong. Alamatnya juga bisa diisi lewat `COPY_TO_DATABASE_URL`.
3. Ubah `DB_DRIVER` dan `DATABASE_URL`, lalu jalankan aplikasi. Berkas SQLite tidak diubah.

## Memasang di server

```sh
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/sprintline ./cmd/sprintline
```

Hasilnya satu berkas program yang sudah berisi tampilannya. Jalankan di belakang reverse proxy HTTPS, dengan `BASE_URL=https://...`, SMTP yang aktif, dan `TRUSTED_PROXIES` berisi IP proxy. Pemasangan sebagai PWA dan notifikasi push memerlukan HTTPS, kecuali di localhost.

**Cadangan.** Hentikan aplikasi, lalu salin seluruh folder `data`. Jika memakai PostgreSQL, cadangkan juga databasenya, karena lampiran (`data/files`) dan kunci push (`data/vapid.pem`) tetap disimpan di folder itu. Jangan pernah membagikan `vapid.pem`.

## Mengembangkan

Jalankan server Go, lalu di terminal lain:

```sh
cd web
npm run dev
```

Buka <http://localhost:5173>. Perubahan di `web/` langsung terlihat. Tautan di email tetap mengarah ke `BASE_URL`. PWA dan mode offline hanya aktif pada hasil `npm run build`.

Periksa perubahan sebelum mengirimnya:

```sh
go test ./...
cd web && npm run check
```

Pengujian SQLite selalu berjalan. Untuk ikut menguji PostgreSQL, isi `TEST_POSTGRES_URL`. Tiap pengujian memakai schema sementara yang dihapus setelahnya. Jalankan keduanya sebelum merilis, karena sebagian race condition hanya muncul di PostgreSQL.

**Struktur kode**

| Folder | Isi |
|---|---|
| `cmd/sprintline` | Titik masuk (`serve`, `migrate`, `db copy`) |
| `internal/api` | HTTP, hak akses, dan pembatasan percobaan |
| `internal/store` | Satu-satunya tempat SQL ditulis |
| `internal/storage` | Berkas lampiran di disk |
| `internal/auth` | Password dan token |
| `internal/jobs` | Email, ringkasan notifikasi, dan push di latar belakang |
| `internal/push` | Pengiriman Web Push |
| `migrations` | Skema untuk SQLite dan PostgreSQL |
| `web` | Tampilan dan PWA |

**Teks dan terjemahan.** Teks tampilan ditulis dalam bahasa Indonesia di dalam `t('...')`, dan terjemahan Inggrisnya di `web/src/lib/en.ts`. `npm run check` menolak teks yang belum diterjemahkan. Terjemahan pesan server ada di `internal/api/lang.go`, dan email di `internal/jobs/worker.go`.

**Komponen tampilan.** Komponen dasar dari [shadcn-svelte](https://shadcn-svelte.com) ada di `web/src/lib/components/ui`, dan gaya Sprintline di `web/src/app.css`. Untuk menambah komponen, jalankan `npx shadcn-svelte@1.8.2 add <nama>` di `web/`. Jangan menimpa berkas yang sudah ada, karena sebagian sudah disesuaikan. Muat komponen berbasis Bits UI (misalnya Popover, Command, Sheet) lewat `import()` agar halaman awal tetap ringan.

## Lisensi

[MIT](LICENSE)
