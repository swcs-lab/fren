# WALKTHROUGHS

Snapshot **keadaan repo** (bukan log per tanggal), titik 1–7. Direvisi setiap pekerjaan selesai:
perbarui bagian yang terdampak saja, jangan menambah entri baru dan jangan menyalin `PLAN.md` mentah.
Riwayat per tanggal ada di git: `git log -p -- WALKTHROUGHS.md`.
Hanya diverifikasi ulang dari kode; kalau dokumen dan kode berbeda, **kode yang benar**.

## 1. Keadaan produk
- Satu binary `sawangfr`: mode app (`serve`, default) dan mode test CLI (`vector <img>`, `learn <dir>`, `test <dir>`).
- Login dashboard (password; default `12345678` hanya di dev, production menolak default), sesi JWT cookie HttpOnly.
- Menu dashboard: Dashboard, Dataset, Training, Playground, API Keys, Origins, Setting. Health `/api/v1/health` (+ `/healthz`), metrics `/metrics` (API key), swagger `/swagger/` (switch di Setting).
- Dataset: tabel person (nama, vektor, matches), tambah/edit/hapus, kelola vektor per person, foto via `/media/{id}`.
- Playground: unggah foto → deteksi semua wajah → MATCH/UNKNOWN + distance; foto tidak disimpan permanen (hanya `storage/photos/tmp`).
- Training: antrean review berbasis foto. Semua wajah ber-`distance > 0` (MATCH & UNKNOWN) masuk `identify_reviews`, throttle per person (`review_min_gap_seconds`, default 60). Keputusan: approve / reject / assign / promote.
- API Keys: buat (prefix 8 + suffix 4, hash disimpan), toggle aktif/nonaktif (`revoked_at`), hapus permanen, copy ke clipboard.
- Origins: allowlist CORS dari dashboard (menimpa env `CORS_ORIGINS`).
- Setting: threshold match, rate limit login & identify, `log_retention_days`, switch swagger, ganti password, retensi otomatis harian 04:00.
- UI: Vite + Tailwind + Chart.js + GSAP, htmx untuk navigasi/refresh tabel, dialog konfirmasi & toast reusable, glassmorphism sesuai `DESIGN.md`, tanpa CDN/emoji-ikon.

## 2. Arsitektur & entry point
- `cmd/sawangfr` = composition root (satu-satunya tempat konstruksi implementasi, guard container dari ldflags `main.dockerBuild`).
- `internal/domain` = entity + port; tidak mengimpor package `internal/` lain.
- `internal/usecase` = orkestrasi, hanya bergantung port.
- `internal/api` = adapter HTTP (API `/api/v1/*` + dashboard HTML) — parse, validasi bentuk, DTO; tidak memanggil store langsung.
- `internal/store` = SQLite (`modernc.org/sqlite` + `viant/sqlite-vec` `vec_l2`), migrasi `schemaVersion = 4`.
- `internal/face` = adapter `go-face`/dlib (cgo, resnet 128-D).
- `internal/auth` (JWT, password, API key hash), `internal/config` (env bootstrap), `internal/media` (file foto).
- Frontend: sumber `web/` (`src/`, `public/templates`), build `web/dist` di-`go:embed` lewat `web/embed.go`; aset UI `templates/`, `static/` juga di-embed.
- Aturan: pure Go diutamakan (cgo hanya dlib), vektor immutable, DTO wajib di handler, tanpa CDN.

## 3. Skema database (`storage/database/face.db`, schemaVersion 4)
- `persons(id VARCHAR(36) PK, name VARCHAR(64) UNIQUE COLLATE NOCASE, photo, created_at, last_insert_review_at)`
- `vectors(id VARCHAR(36) PK, person_id → persons ON DELETE CASCADE, embedding BLOB, created_at)` — immutable.
- `api_keys(id, name, prefix VARCHAR(8), suffix VARCHAR(4), hash VARCHAR(64) UNIQUE, created_at, last_used_at, revoked_at)`
- `identify_reviews(id, person_id NULL → persons CASCADE, distance REAL CHECK (> 0), photo_path, box_json, embedding BLOB, created_at)`
- `identify_logs(id INTEGER PK AUTOINCREMENT, person_id → persons SET NULL, api_key_id → api_keys SET NULL, review_id → identify_reviews SET NULL, distance, status, source, request_id, request TEXT, response TEXT, created_at)`
- `settings(key TEXT PK, value TEXT, updated_at)`
- Index: `vectors_person_id`, `identify_reviews_created`, `identify_logs_created`, `identify_logs_api_key`, `identify_logs_review`.
- ID baru = UUIDv7; migrasi `migrateLegacy()` menyalin data v1/v3 ke tabel v4 (file foto di disk tidak disentuh).

## 4. Command & verifikasi
- `make build` (CGO_ENABLED=1), `make dev` (air, foreground — jangan background), `make trigger`, `make lint`, `make test`, `make check`, `make web`, `make e2e` (reset storage, port 5051), `make swagger`, `make verify`.
- Regresi: `./learn.sh` lalu `./test.sh` → baseline **9/9** pada `uji/` (jangan ubah `dataset/` atau `uji/`).
- Urutan wajib: unit backend → Vitest → E2E. `time.Sleep` dan test berjaringan tidak dipakai.
- Definition of done: build, `make test`, `test.sh`, `make e2e`, swagger, setting di tabel `settings`, UI sesuai `DESIGN.md`, PLAN 100%, commit.

## 5. Konfigurasi runtime
- Env bootstrap: `PORT` (5000), `JWT_SECRET` (wajib di production), `MAX_CONCURRENT_IDENTIFY`, `CORS_ORIGINS`, `TRUSTED_PROXIES`, `NO_BANNER`, `BANNER_COLOR`; `APP_ENV` & `API_KEY` hanya env proses. `storage/` fix relatif cwd.
- Tabel `settings`: `match_threshold` (default 0.5), `login_rate_limit_per_min`, `identify_rate_limit_per_min`, `review_min_gap_seconds` (60), `log_retention_days` (30), `swagger_enabled` (true), `allowed_origins` (menimpa env CORS), `dashboard_password_hash`, `auto_activate_training`.
- `.env` opsional; precedence: env proses > `.env` > default kode. Commit hanya `.env.example`.

## 6. Riwayat perubahan (ringkas, tanpa tanggal)
- Fondasi: CLI → app HTTP berlapis (domain/usecase/api/dashboard/store/face), JWT + API key, dashboard glassmorphism, swagger, E2E Playwright.
- Datatable reusable: toolbar ikon (tambah/refresh), footer Indonesia, refresh via JSON, aksi per baris.
- Komponen reusable: dialog konfirmasi (menggantikan `window.confirm`), toast sukses/error, animasi hover/focus + GSAP (reduced-motion aman).
- API key: prefix+suffix, copy, switch aktif/nonaktif, hapus permanen berdampingan.
- Training berbasis review menggantikan "train head"/versi model; vektor tetap immutable; UNKNOWN ikut antre dengan throttle per person.
- Skema v4: kolom jujur (`VARCHAR(36)` untuk id/FK), `identify_logs` menyimpan `request`/`response`, `api_key_id`, `review_id`; ERD Mermaid wajib.
- Distribusi: htmx via Vite, banner ASCII startup, CI satu runner (linux + windows via mingw+dlib), release dari tag semver.
- Guard container hanya ldflags `main.dockerBuild`; `healthcheck` tetap diizinkan. Judul produk `Sawang Face Recognition`.
- Perbaikan render 404 (layout butuh komponen toast yang ikut di-parse) + test yang membuka semua halaman.

## 7. Batasan & keputusan yang mengikat
- Vektor **immutable**: tidak ada jalur yang mengubah/menghapus baris `vectors` kecuali hapus person (CASCADE) dan hapus vektor manual dari dashboard.
- Training hanya menambah vektor lewat keputusan review; tidak ada training head/CNN dari folder foto, tidak ada model versioning.
- `storage/` satu-satunya state runtime; konfigurasi runtime di tabel `settings`, bukan env.
- Tanpa CDN, tanpa font eksternal, tanpa emoji sebagai ikon, tanpa gradient text/hero marketing.
- Security default aman: cookie HttpOnly, CSP ketat, rate limit, pagination wajib; pelonggaran harus opt-in.
- Jangan commit `storage/`, `.env`, `dataset/`, `uji/`, model besar, atau secret.
- Commit setiap pekerjaan selesai (`type(scope): ringkasan`), stage eksplisit, tanpa push/amend tanpa diminta.
