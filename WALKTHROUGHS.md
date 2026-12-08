# WALKTHROUGHS

Snapshot **keadaan repo** (bukan log per tanggal), titik 1–7. Direvisi setiap pekerjaan selesai:
perbarui bagian yang terdampak saja, jangan menambah entri baru dan jangan menyalin `PLAN.md` mentah.
Riwayat per tanggal ada di git: `git log -p -- WALKTHROUGHS.md`.
Hanya diverifikasi ulang dari kode; kalau dokumen dan kode berbeda, **kode yang benar**.

## 1. Keadaan produk
- Satu binary `sawangfr`: mode app (`serve`, default) dan mode test CLI (`vector <img>`, `learn <dir>`, `test <dir>`).
- Login dashboard (password; default `12345678` hanya di dev, production menolak default), sesi JWT cookie HttpOnly.
- Menu dashboard: Dashboard, Dataset, Training, Playground, API Keys, Origins, Setting. Health `/api/v1/health` (+ `/healthz`), metrics `/metrics` (API key), swagger `/swagger/` (switch di Setting).
- Judul produk di seluruh app (layout, login, 404, 500, kicker): **Sawang Face Recognition** (`api.AppName`), bukan slug repo.
- Dataset: tabel person (Name, Vectors, Matches, Created) — nama tidak lagi bisa diklik, satu kolom statistik (Matches), aksi per baris (Lihat vektor, Edit nama, Hapus). Toolbar ikon: tambah person + refresh di kiri search, footer "Tampilkan N dari total M data", fokus search pulih setelah debounce. Tambah person di `/dataset/new`, edit di `/dataset/{id}/edit`, vektor di `/dataset/{id}` dan `/dataset/{id}/new-vector`. Foto via `/media/{id}`.
- Playground: dua sisi — kiri foto + **kotak wajah digambar** di atas foto (`face-box`), kanan foto person + hasil MATCH/UNKNOWN + distance; tanpa datatable. Foto tidak disimpan permanen (hanya `storage/photos/tmp`, dibersihkan TTL).
- **Komponen input foto reusable** (`photo-input`) dengan tab **File / Kamera** (default File), tombol Ambil/Ulangi; kamera 1280×720 JPEG 0.92. Dipakai di `/dataset/new`, `/dataset/{id}/new-vector`, `/playground`. Ikon & label tab sejajar horizontal (svg center == tombol center).
- Training: antrean review berbasis foto, kartu dua sisi (foto + tombol di kiri, person di kanan), pengambilan **random** (bukan FIFO), jumlah antrean di header kartu. Semua wajah ber-`distance > 0` (MATCH & UNKNOWN) masuk `identify_reviews`, throttle per person (`review_min_gap_seconds`, default 60). Keputusan: approve / reject / assign / promote (+ "Person baru"); UNKNOWN → `person_id` NULL, Ya/Tidak disembunyikan.
- API Keys: buat (prefix 8 + suffix 4, hash disimpan; key penuh hanya tampil sekali), **copy ke clipboard** (label jadi "Tersalin"), switch aktif/nonaktif (`PATCH /api-keys/{id}`, `revoked_at`) dan **delete permanen** berdampingan di kolom Action. Tombol add tidak ada di datatable (form create di atas).
- Origins: allowlist CORS dari dashboard (menimpa env `CORS_ORIGINS`).
- Setting: threshold match, rate limit login & identify, `log_retention_days`, switch swagger, ganti password.
- Retensi otomatis cronjob harian **04:00** waktu lokal server (compose `TZ=Asia/Jakarta`), dijalankan juga saat boot: `identify_logs` > `log_retention_days` (default 30) dan review menggantung > 14 hari (`PruneReviews`).
- UI global: Vite + Tailwind + Chart.js + GSAP, htmx (diimpor penuh via `web/src/main.js`) untuk navigasi/refresh, **tanpa CDN**. Dialog konfirmasi reusable menggantikan `window.confirm` (semua aksi hapus: person, vektor, origin, API key), toast sukses/error reusable, animasi hover/focus semua button & input, sidebar collapse/expand + ganti tema bertransisi GSAP, `prefers-reduced-motion` dihormati. Chip "model v0", label grup sidebar (MAIN/ACCESS/SYSTEM), stat accuracy/jumlah model: **dihapus**. Tombol ikon topbar persegi & ikon benar-benar di tengah; Logout merah saat hover; semua nav sidebar punya animasi hover.
- Banner startup: ASCII persis `banner.txt` (di-`go:embed`), polos; `BANNER_COLOR=1` opt-in, `NO_BANNER=1` mematikan, dilewati bila non-TTY atau terminal < 100 kolom. Log request ringkas `req=108.4KB res=10.1KB`.

## 2. Arsitektur & entry point
- `cmd/sawangfr` = composition root (satu-satunya tempat konstruksi implementasi, guard container dari ldflags `main.dockerBuild`, banner, scheduler retensi).
- `internal/domain` = entity + port; tidak mengimpor package `internal/` lain.
- `internal/usecase` = orkestrasi, hanya bergantung port.
- `internal/api` = adapter HTTP (API `/api/v1/*` + dashboard HTML) — parse, validasi bentuk, DTO; tidak memanggil store langsung.
- `internal/store` = SQLite (`modernc.org/sqlite` + `viant/sqlite-vec` `vec_l2`), migrasi `schemaVersion = 4`.
- `internal/face` = adapter `go-face`/dlib (cgo, resnet 128-D + shape predictor + mmod detector).
- `internal/auth` (JWT, password, API key hash), `internal/config` (env bootstrap), `internal/media` (file foto), `internal/devtrigger` (pemicu restart dev).
- Frontend: sumber `web/` (`src/`, `public/templates`), build `web/dist` di-`go:embed` lewat `web/embed.go`; aset UI `templates/`, `static/` juga di-embed.
- `internal/train` + tabel `models` (train head, `head.json`, override head di `matchFace`, `dto.ModelVersion`, chip "model v0") **sudah dihapus**; file dlib di `storage/models/*.dat` tetap (dibutuhkan `go-face`).
- Aturan: pure Go diutamakan (cgo hanya dlib), vektor immutable, DTO wajib di handler, tanpa CDN.

## 3. Skema database (`storage/database/face.db`, schemaVersion 4)
- `persons(id VARCHAR(36) PK, name VARCHAR(64) UNIQUE COLLATE NOCASE, photo, created_at, last_insert_review_at)`
- `vectors(id VARCHAR(36) PK, person_id → persons ON DELETE CASCADE, embedding BLOB, created_at)` — immutable.
- `api_keys(id, name, prefix VARCHAR(8), suffix VARCHAR(4), hash VARCHAR(64) UNIQUE, created_at, last_used_at, revoked_at)`
- `identify_reviews(id, person_id NULL → persons CASCADE, distance REAL CHECK (> 0), photo_path, box_json, embedding BLOB, created_at)`
- `identify_logs(id INTEGER PK AUTOINCREMENT, person_id → persons SET NULL, api_key_id → api_keys SET NULL, review_id → identify_reviews SET NULL, distance, status, source, request_id, request TEXT, response TEXT, created_at)`
- `settings(key TEXT PK, value TEXT, updated_at)`
- Index: `vectors_person_id`, `identify_reviews_created`, `identify_logs_created`, `identify_logs_api_key`, `identify_logs_review`.
- ID baru = UUIDv7; migrasi `migrateLegacy()` menyalin data v1/v3 ke tabel v4 (file foto di disk tidak disentuh). Tabel `models` dihapus pada skema v3.
- Audit: setiap request API/dashboard menulis satu baris `identify_logs` dengan `request`/`response` JSON apa adanya, `source` (`api`/`dashboard`), `api_key_id` (NULL untuk sesi dashboard), dan `review_id` bila request itu melahirkan review.

## 4. Command & verifikasi
- `make build` (CGO_ENABLED=1), `make dev` (air, foreground — jangan background), `make trigger`, `make lint`, `make test`, `make check`, `make web`, `make e2e` (reset storage, port 5051), `make swagger`, `make verify`.
- Regresi: `./learn.sh` lalu `./test.sh` → baseline **9/9** pada `uji/` (jangan ubah `dataset/` atau `uji/`).
- Urutan wajib: unit backend → Vitest → E2E. `time.Sleep` dan test berjaringan tidak dipakai.
- Test yang wajib tetap ada: `TestAllPagesRenderFullLayout` (semua halaman + 404 memakai layout penuh — menangkap regresi template seperti toast tidak ikut di-parse), handler `httptest` (401/409/422/MATCH/UNKNOWN/JWT kedaluwarsa), migrasi v3→v4, `nextRunAt`, `TestFormatBytesCompact`, banner TTY/non-TTY.
- Definition of done: build, `make test`, `test.sh`, `make e2e`, swagger, setting di tabel `settings`, UI sesuai `DESIGN.md`, PLAN 100%, commit.
- Distribusi: `.github/workflows/release.yml` satu runner ubuntu menghasilkan binary linux (native) + windows (mingw + dlib) dan satu release; `release_notes.py` mengelompokkan per Conventional Commit + tanggal + artefak + checksums + kontributor; versi dari tag `vX.Y.Z` (semver ketat, prerelease ditolak).

## 5. Konfigurasi runtime
- Env bootstrap: `PORT` (5000), `JWT_SECRET` (wajib di production), `MAX_CONCURRENT_IDENTIFY` (batas concurrency identify, bukan batas wajah per frame), `CORS_ORIGINS`, `TRUSTED_PROXIES`, `NO_BANNER`, `BANNER_COLOR`; `APP_ENV` & `API_KEY` hanya env proses. `storage/` fix relatif cwd. `IS_DOCKER` sudah dihapus.
- Tabel `settings`: `match_threshold` (default 0.5), `login_rate_limit_per_min`, `identify_rate_limit_per_min`, `review_min_gap_seconds` (60), `log_retention_days` (30), `swagger_enabled` (true), `allowed_origins` (menimpa env CORS), `dashboard_password_hash`, `auto_activate_training`.
- `.env` opsional; precedence: env proses > `.env` > default kode. Commit hanya `.env.example`.

## 6. Riwayat perubahan (ringkas, tanpa tanggal)
- **Fondasi**: CLI `main.go`/`store.go` → app HTTP berlapis (domain/usecase/api/dashboard/store/face), JWT + API key, dashboard glassmorphism, frontend Vite + Tailwind + Chart.js, swagger, E2E Playwright dari DB kosong, mode app vs mode test CLI dengan pipeline yang sama.
- **Datatable reusable**: toolbar ikon (tambah + refresh) di kiri search, footer Indonesia, `AddURL`/`RefreshURL`, nama person bukan link, kolom statistik disederhanakan (Matches), aksi per baris (vektor, edit nama), tambah person & edit nama dari dashboard, fokus search pulih setelah debounce.
- **Dialog & animasi**: dialog konfirmasi reusable menggantikan `window.confirm` di semua aksi hapus (dataset, vektor, origin, API key), aksi hapus pindah dari card ke baris datatable, workflow pindah ke `.agents/workflows/development.md` + mermaid.
- **Refresh & tema**: refresh tabel lewat JSON (`?format=json`, render ulang di klien), sidebar collapse/expand + ganti tema dengan GSAP (reduced-motion aman), dialog di tengah, tombol destructive merah saat hover, route vektor jadi `/dataset/{id}/new-vector`.
- **Toast**: satu komponen toast untuk semua pesan form; sukses hilang otomatis, error bertahan sampai ditutup, animasi + tombol tutup (reduced-motion aman).
- **Animasi kontrol**: transisi hover/active semua button (warna, shadow, angkat 1px) dan hover/focus semua input, konsisten light & dark.
- **API key**: copy ke clipboard (label "Tersalin"), tombol add dihapus dari datatable, switch aktif/nonaktif (`PATCH /api-keys/{id}`, `revoked_at` bisa dinyalakan lagi) berdampingan dengan delete permanen (`DELETE`, hapus baris), prefix 8 + suffix 4 dipotong di backend (kolom DB + migrasi).
- **Training berbasis review**: menggantikan "train head"/versi model/accuracy — tabel `models`, package `internal/train`, `head.json`, override head di `matchFace`, `dto.ModelVersion`, chip model v0, stat accuracy dihapus; kartu review Ya/Tidak/assign/promote, pengambilan random, review menggantung dipangkas 14 hari, jumlah antrean di header. Playground jadi dua sisi dengan kotak wajah tergambar (datatable dihapus), foto tmp dibersihkan TTL.
- **Input foto**: komponen reusable tab File/Kamera (1280×720 JPEG 0.92) dipakai di form person, form vektor, dan Playground; ikon & label tab sejajar (diukur pusat svg vs tombol).
- **Perapian UI global**: chip "model v0" dihapus, tombol ikon topbar persegi & ikon terpusat (light+dark), label grup sidebar MAIN/ACCESS/SYSTEM dihapus, Logout merah saat hover, animasi hover semua nav sidebar.
- **Skema v4**: rename `identify_log` → `identify_logs`, `id`/FK `VARCHAR(36)` + UUIDv7, `last_insert_review_at`, `person_id` review NULLABLE, `CHECK (distance > 0)`, kolom audit `request`/`response`/`api_key_id`/`review_id`, index baru, migrasi rebuild dari DB v1/v3 + test.
- **Review semua wajah**: antrean menerima MATCH & UNKNOWN kecuali distance 0, satu endpoint `decision=approve|reject|assign|promote`, throttle per person.
- **Retensi**: cronjob harian 04:00 (`TZ=Asia/Jakarta`) memangkas `identify_logs` > 30 hari dan review menggantung > 14 hari, juga dijalankan saat boot; `nextRunAt` + test.
- **Distribusi & branding**: judul produk "Sawang Face Recognition" lewat `AppName` (layout, login, 404, 500, kicker), htmx diimpor penuh via Vite (file vendor + task `vendor` dihapus), banner ASCII dari `banner.txt` (`NO_BANNER`/`BANNER_COLOR`, skip non-TTY/<100 kolom), log request ringkas `108.4KB`.
- **Container & CI**: `IS_DOCKER` dihapus (guard hanya ldflags `main.dockerBuild`, `healthcheck` tetap diizinkan), compose menyetel `TZ`, `.github/workflows/release.yml` satu runner (linux + windows via mingw/dlib) + `release_notes.py`.
- **Perbaikan 404**: `notFound()` memuat komponen layout lengkap (confirm-dialog, toast, page-header) dan tidak lagi bergantung urutan slice `files[3:]`; `TestAllPagesRenderFullLayout` menjaga regresi.

## 7. Batasan & keputusan yang mengikat
- Vektor **immutable**: tidak ada jalur yang mengubah/menghapus baris `vectors` kecuali hapus person (CASCADE) dan hapus vektor manual dari dashboard.
- Training hanya menambah vektor lewat keputusan review; tidak ada training head/CNN dari folder foto dan **tidak ada model versioning** (keputusan tetap, bukan pekerjaan tertunda).
- `storage/` satu-satunya state runtime; konfigurasi runtime di tabel `settings`, bukan env. State UI (mis. antrean review) tidak disimpan di localStorage.
- Tanpa CDN, tanpa font eksternal, tanpa emoji sebagai ikon, tanpa gradient text/hero marketing; token warna/radius/blur dari `DESIGN.md`.
- Security default aman: cookie HttpOnly, CSP ketat, rate limit, pagination wajib; pelonggaran harus opt-in. `JWT_SECRET` wajib env proses di production (production juga menolak password default `12345678`).
- Non-goal yang tetap di luar cakupan: multi-tenant, liveness/anti-spoof, deteksi banyak wajah per request API, mobile SDK.
- Jangan commit `storage/`, `.env`, `dataset/`, `uji/`, model besar, atau secret.
- Commit setiap pekerjaan selesai (`type(scope): ringkasan`), stage eksplisit, tanpa push/amend tanpa diminta.
