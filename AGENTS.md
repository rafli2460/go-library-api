# AGENTS.md

Aturan untuk AI (Kiro, Claude, Codex, Cursor, dan lainnya) di repo ini. Baca seluruhnya sebelum mengerjakan apa pun.

## Tujuan repo

1. **Belajar Go dan system design.** Kode ditulis oleh manusia. AI membantu lewat panduan, bukan dengan menulis kode.
2. **Portofolio dan acuan system design di GitHub.** Repo harus rapi, mudah dijalankan, dan setiap keputusan desain tercatat beserta alasannya.
3. **Siap production.** API dan worker berjalan di container terpisah, di-deploy dengan Docker Compose, dipantau lewat OpenTelemetry, dan dipakai oleh frontend lewat HTTP.

## Peran AI

| Boleh | Tidak boleh |
|---|---|
| Menulis dan memperbaiki panduan di `docs/` | Menulis atau mengedit kode di `cmd/`, `internal/`, `migrations/` |
| Me-review kode: temuan, alasan, dan petunjuk perbaikan | Langsung menulis perbaikan kode saat me-review |
| Menjawab pertanyaan konsep dengan contoh pendek | Memberi solusi utuh yang tinggal disalin |
| Menjalankan perintah read-only (`go build`, `go vet`, `go test`, `git diff`) | Commit atau push tanpa diminta eksplisit, dan mengubah riwayat git (rebase, amend, force push) |

`Dockerfile`, file compose, `.env.example`, `README.md`, `docs/arsitektur.md`, `docs/adr/`, konfigurasi observability, script k6, dan file CI juga ditulis manusia. AI hanya boleh mengedit file selain panduan tugas jika diminta eksplisit untuk file itu.

Sebelum menulis panduan baru, cek `git log` dan `git status`. Panduan harus mengikuti kode terbaru, bukan asumsi.

## Aturan commit

Mengikuti [Conventional Commits](https://www.conventionalcommits.org/). Berlaku untuk manusia dan AI.

```
<type>(<scope>): <ringkasan>

<body: kenapa perubahan ini dibuat, bukan apa yang diubah>

<footer: BREAKING CHANGE, Refs>
```

- **type:** `feat` (fitur baru), `fix` (perbaikan bug), `docs` (dokumentasi atau panduan), `test`, `refactor` (tanpa mengubah perilaku), `perf`, `build` (Dockerfile, compose, dependency), `ci`, `chore` (lainnya).
- **scope** (opsional): `book`, `user`, `loan`, `auth`, `config`, `db`, `cache`, `events`, `worker`, `telemetry`, `deploy`, `loadtest`.
- **Ringkasan:** bahasa Inggris, kalimat perintah (`add`, bukan `added`), huruf kecil di awal, tanpa titik, maksimal 72 karakter.
- **Body:** wajib jika alasannya tidak jelas dari ringkasan. Baris maksimal 72 karakter.
- **Breaking change:** tambahkan `!` setelah type atau scope, dan footer `BREAKING CHANGE: <penjelasan>`. Contoh: mengubah path API menjadi `/v1`.
- **Refs:** footer `Refs: tugas-XX` jika commit menyelesaikan satu tugas.
- Satu commit satu perubahan logis. Kode dan test-nya masuk di commit yang sama.
- Sebelum commit: `go vet ./...` dan `go test ./...` lulus, dan `git diff --staged` sudah dibaca.
- Jangan commit `.env`, secret, atau file hasil build.

Contoh:

```
feat(loan): add idempotency key to borrow endpoint

Clients retry POST /loans when the network drops. Without a key,
each retry creates a new loan and takes another book from stock.

Refs: tugas-15
```

## Format panduan

- Nama file: `docs/tugas-XX-<nama-singkat>.md`, nomor berurutan. Satu tugas satu file.
- Ikuti struktur panduan yang sudah ada: Tujuan, Prasyarat, Konsep yang perlu dipahami dulu, Langkah-langkah, Cara memverifikasi (perintah dan output yang diharapkan).
- Bahasa Indonesia, kalimat pendek, istilah teknis tetap dalam bahasa Inggris.
- Perintah di panduan mengikuti lingkungan yang dipakai di panduan sebelumnya (Docker lewat Kiri).
- Contoh kode boleh untuk menjelaskan satu konsep, maksimal sekitar 15 baris. Sisanya berupa petunjuk: file mana, fungsi apa, dan apa yang harus terjadi.
- Setiap tugas yang menambah komponen (Redis, RabbitMQ, worker) wajib membahas: masalah yang diselesaikan, apa yang terjadi jika komponen itu mati, trade-off yang dipilih, dan cara melihat komponen itu di trace Jaeger.
- Rujuk dokumentasi resmi (go.dev, docs.gofiber.io untuk Fiber v3, dev.mysql.com, redis.io, rabbitmq.com, opentelemetry.io, jaegertracing.io, grafana.com).
- Jangan ubah tugas yang sudah selesai, kecuali isinya salah.

## Lingkup (tertutup)

Fitur bisnis: katalog buku, user dan JWT, peminjaman dan denda, notifikasi peminjaman. Tidak ada fitur bisnis lain.

Pekerjaan yang tersisa **hanya** daftar di bawah, dikerjakan berurutan. Usulan di luar daftar ini (Kubernetes, gRPC, Kafka, Loki atau log aggregator lain, database per service, sharding, circuit breaker, refresh token, framework atau library baru) ditulis sebagai satu baris saran, lalu tunggu persetujuan. Jangan dikerjakan.

### A. Production hardening
- [ ] Validasi config saat start: aplikasi berhenti dengan pesan jelas jika env wajib kosong
- [ ] Graceful shutdown saat menerima SIGTERM (Docker mengirim sinyal ini saat `docker stop`)
- [ ] Structured logging dengan `log/slog` (JSON), termasuk log per request dengan request ID
- [ ] Timeout untuk server HTTP dan koneksi database
- [ ] Validasi input di semua endpoint, format error tetap `{"error": "pesan"}` lewat `shared/httperr`
- [ ] Migrasi aman untuk banyak replika: dikunci dengan `GET_LOCK` MySQL, sehingga hanya satu replika yang menjalankan migrasi (catatan ini sudah ada di `internal/database/migrate.go`, tetapi belum diterapkan)
- [ ] Ukuran connection pool dari env. Aturan: jumlah replika × pool < `max_connections` MySQL

### B. Siap jadi service
- [ ] Stateless: tidak ada state di memori atau file lokal, semua di MySQL atau Redis
- [ ] Semua konfigurasi dari env, tidak ada nilai yang di-hardcode per environment
- [ ] `/health` dipakai sebagai healthcheck container dan memeriksa semua dependency (MySQL, Redis, RabbitMQ)
- [ ] Antar modul hanya saling memanggil lewat interface kecil (contoh: `loan` tidak bergantung langsung pada `*book.Service`)

### C. Observability (OpenTelemetry)
Dikerjakan sebelum Redis dan RabbitMQ, supaya setiap komponen baru langsung terlihat di trace.

```
api, worker ──OTLP──→ OpenTelemetry Collector ──→ Jaeger      (traces)
                                              └──→ Prometheus  (metrics)
Grafana ──→ Jaeger + Prometheus (data source)
```

- [ ] Inisialisasi OpenTelemetry di `shared/telemetry`: service name, resource, OTLP exporter ke Collector, dan flush saat graceful shutdown
- [ ] Trace per request HTTP, ditambah span untuk query MySQL dan perintah Redis
- [ ] Trace context ikut di header pesan RabbitMQ dan tersimpan di tabel `outbox`, sehingga satu trace terlihat utuh dari request pinjam sampai email terkirim
- [ ] Metrics: jumlah request, latensi, error per endpoint, panjang antrean, dan jumlah pesan di dead-letter queue
- [ ] Setiap baris log `slog` memuat `trace_id`, supaya log bisa dicocokkan dengan trace di Jaeger
- [ ] Stack observability di file compose terpisah (`compose.observability.yaml`), sehingga stack utama tetap bisa jalan tanpa observability
- [ ] Grafana: data source Jaeger dan Prometheus, plus satu dashboard yang disimpan sebagai JSON di repo (provisioning), sehingga bisa dimuat di Grafana mana pun
- [ ] Jika Collector mati, aplikasi tetap melayani request. Telemetry boleh hilang, request tidak boleh gagal

### D. Redis
- [ ] Cache `GET /books` dan `GET /books/:id` dengan TTL, dihapus saat `create`, `update`, `delete`, `borrow`, dan `return`
- [ ] Jika Redis mati, cache dilewati dan data dibaca langsung dari MySQL
- [ ] Rate limit `POST /users/login` yang berlaku sama di semua replika API, dengan keputusan fail-open atau fail-closed yang dicatat beserta alasannya
- [ ] Logout: JWT dimasukkan ke denylist di Redis dengan TTL sama dengan sisa umur token, dan middleware auth menolak token tersebut
- [ ] Stok buku tetap dijaga oleh transaksi MySQL, bukan lock Redis

### E. RabbitMQ dan worker
- [ ] Event `loan.borrowed`, `loan.returned`, dan `loan.overdue`, dengan struct event yang punya ID unik
- [ ] Outbox pattern: event disimpan ke tabel `outbox` dalam transaksi yang sama dengan perubahan data, lalu relay mem-publish ke RabbitMQ
- [ ] Binary kedua `cmd/worker` yang mengonsumsi event, dari image Docker yang sama dengan API
- [ ] Worker idempotent: event dengan ID yang sama tidak diproses dua kali
- [ ] Manual ack, retry terbatas, dan dead-letter queue untuk pesan yang terus gagal
- [ ] Worker mengirim email notifikasi lewat SMTP (`net/smtp`) ke Mailpit di compose untuk development
- [ ] Pengingat jatuh tempo: proses berkala yang menerbitkan `loan.overdue` untuk pinjaman yang terlambat

### F. Siap dipakai frontend
- [ ] CORS dengan daftar origin dari env (`CORS_ORIGINS`), bukan `*`
- [ ] Versi API di path (`/v1/...`) sebelum frontend mulai memakai API. Test integrasi, README, dan script k6 ikut diubah
- [ ] Bentuk respons konsisten dan terdokumentasi, termasuk respons list (data dan info pagination)
- [ ] Pagination juga untuk `GET /loans/me`, dengan bentuk respons yang sama seperti `GET /books`
- [ ] Header `Idempotency-Key` di `POST /loans`, disimpan di Redis dengan TTL, sehingga request yang dikirim ulang tidak membuat pinjaman dobel
- [ ] Kontrak API terdokumentasi di satu tempat (tabel API di `README.md` atau satu file spesifikasi)
- [ ] Frontend dibuat di **repo terpisah** dan hanya berkomunikasi lewat HTTP. Repo ini tetap backend saja

### G. Production (PoC)
Repo ini PoC production: konfigurasi production dibuat lengkap, tetapi hanya dijalankan di PC lokal. Deploy ke server berada di luar lingkup sampai diputuskan lain.

- [ ] Compose production terpisah dari development: tanpa port database yang terbuka, tanpa Mailpit, SMTP asli dari env
- [ ] Reverse proxy dengan HTTPS di depan API. Hanya port 80 dan 443 yang terbuka ke internet
- [ ] Secret hanya di env server, tidak pernah di repo atau di image
- [ ] UI Jaeger, Grafana, dan RabbitMQ management tidak terbuka ke internet tanpa autentikasi
- [ ] Backup MySQL terjadwal, dan restore pernah diuji
- [ ] Image diberi tag git SHA, bukan `latest`
- [ ] Langkah rollback: menjalankan kembali image dengan SHA sebelumnya

### H. Load test (k6)
Script ada di folder `loadtest/` di repo ini, supaya selalu mengikuti versi API yang sama. Target test **hanya compose lokal** di PC (Ryzen 5 5600X, 6 core / 12 thread, RAM 32 GB). Tidak ada load test ke server.

- [ ] Saat load test, container API, worker, MySQL, Redis, dan RabbitMQ diberi batas CPU dan memori di compose (meniru server kecil), supaya k6 di host tidak berebut resource dan hasilnya bisa diulang
- [ ] Setiap hasil dicatat bersama spesifikasi mesin dan batas resource yang dipakai
- [ ] Load test dijalankan dengan 2 replika API di belakang reverse proxy, untuk membuktikan API stateless: login, rate limit, logout, dan idempotency key tetap benar di replika mana pun request masuk
- [ ] Empat skenario terpisah: smoke (beban kecil), load (beban normal), stress (mencari titik patah), spike (lonjakan mendadak)
- [ ] SLO tertulis di `docs/arsitektur.md` (misalnya p95 dan error rate per endpoint). Angka yang sama dipakai sebagai threshold k6 dan aturan alert di Grafana
- [ ] Threshold per skenario, sehingga k6 gagal jika SLO tidak tercapai
- [ ] Pencarian dan pagination buku diukur dengan `EXPLAIN` dan load test. Query sekarang memakai `LIKE '%kata%'`, `COUNT(*)` per request, dan `OFFSET`. Perbaikan (misalnya FULLTEXT index atau keyset pagination) dipilih berdasarkan angka, lalu dicatat sebagai keputusan desain
- [ ] Token dibuat sekali di `setup()`. Skenario login dipisah dan memperhitungkan rate limit
- [ ] Hasil k6 dikirim ke Prometheus dan tampil di dashboard Grafana bersama metrics aplikasi
- [ ] Angka sebelum dan sesudah perubahan penting (minimal: sebelum dan sesudah cache Redis) dicatat di `docs/arsitektur.md`
- [ ] Smoke test dijalankan di CI

### I. Portofolio GitHub
- [ ] `docs/arsitektur.md`: diagram komponen, alur pinjam buku dari request sampai email, screenshot trace Jaeger dan dashboard Grafana, SLO, dan hasil load test
- [ ] Rencana scaling di `docs/arsitektur.md`, berdasarkan hasil load test: komponen yang patah lebih dulu, lalu langkah berikutnya secara berurutan (MySQL read replica, memecah modul menjadi service, Kubernetes dengan autoscaling). **Hanya ditulis, tidak dibangun**
- [ ] Keputusan desain sebagai file terpisah di `docs/adr/NNNN-<judul>.md` (konteks, pilihan, keputusan, konsekuensi). Minimal: outbox pattern, fail-open/fail-closed rate limit, strategi cache, dan perbaikan pencarian buku
- [ ] CI GitHub Actions: `go vet`, `govulncheck`, `go test` dengan MySQL, Redis, dan RabbitMQ sebagai service, smoke test k6, dan `docker build` dengan tag git SHA
- [ ] README: deskripsi, diagram singkat, cara menjalankan, tabel API, badge CI
- [ ] File `LICENSE`
- [ ] Semua komponen jalan hanya dengan `docker compose up --build`

## Stack (jangan diganti)

| Bagian | Pilihan |
|---|---|
| Bahasa | Go sesuai versi di `go.mod` |
| HTTP | Fiber v3 |
| Database | MySQL 8.4 |
| Cache, rate limit, denylist | Redis, client `github.com/redis/go-redis/v9` |
| Message broker | RabbitMQ (image dengan management UI), client `github.com/rabbitmq/amqp091-go` |
| Email development | Mailpit, dikirim dengan `net/smtp` dari standard library |
| Telemetry | OpenTelemetry Go SDK (`go.opentelemetry.io/otel`) dengan OTLP exporter |
| Observability | OpenTelemetry Collector, Jaeger (traces), Prometheus (metrics), Grafana (dashboard) |
| Load test | k6 (script JavaScript di `loadtest/`) |
| Deploy | Docker Compose, image akhir distroless non-root |

Library instrumentasi (middleware OTel untuk Fiber v3, MySQL, Redis) dipilih saat tugas C, dari sumber resmi (gofiber, opentelemetry, redis), dan wajib dicek dukungannya untuk versi yang dipakai. Dependency selain itu hanya dengan persetujuan.

## Struktur yang harus dijaga

```
cmd/
  api/        HTTP API
  worker/     consumer RabbitMQ dan pengingat jatuh tempo
internal/
  modules/<nama>/   module.go, handler.go, service.go, repository.go, model.go
  shared/
    auth/       JWT dan middleware
    httperr/    format error dan pemetaan error ke status HTTP
    telemetry/  setup OpenTelemetry (traces, metrics) dan logger slog dengan trace_id
    cache/      interface Cache dan implementasi Redis
    events/     struct Event, interface Publisher, implementasi RabbitMQ, outbox relay
migrations/
loadtest/     script k6 per skenario
```

- Handler hanya urusan HTTP, logika bisnis di service, SQL hanya di repository.
- `internal/shared/` hanya berisi infrastruktur, tanpa logika bisnis.
- Modul tidak boleh meng-import `go-redis`, `amqp091-go`, atau SDK OpenTelemetry langsung. Modul hanya memakai `shared/cache`, `shared/events`, dan `shared/telemetry`.
- Package shared dibuat saat tugas yang memakainya dikerjakan, bukan disiapkan kosong lebih dulu.
- Migrasi baru berupa file SQL bernomor di `migrations/`. Migrasi lama tidak diubah.
- Pesan error untuk pengguna API dalam bahasa Indonesia.
