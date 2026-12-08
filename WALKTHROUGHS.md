# WALKTHROUGHS

Arsip append-only dari PLAN.md yang sudah dieksekusi.
DILARANG diedit manual atau oleh AI. Hanya `.agents/scripts/archive_plan.sh` yang menulis file ini.

---

## 2026-12-07T07:27:41Z — PLAN — sawang-face-recognition

# PLAN — sawang-face-recognition

Dokumen kerja. Status: **draft**, semua bagian boleh diubah.
Dokumen terkait: [`DESIGN.md`](DESIGN.md) (sistem visual), [`AGENTS.md`](AGENTS.md) (aturan kerja & anti AI-slop).

## 1. Kondisi saat ini (verified)

| Hal | Isi |
|---|---|
| Model | `go-face` (dlib): resnet v1 128-D + shape predictor 5 + mmod detector — cgo (diizinkan), opsi pure Go di §12 |
| Vector | 128 float32, Euclidean; belum dinormalisasi |
| DB | SQLite via `github.com/viant/sqlite-vec` v0.3.1 (pure Go, `modernc.org/sqlite`) |
| Dataset | `dataset/` 30 foto, 10 per orang (raffi-ahmad, maudy-ayunda, nagita-slavina) |
| Uji | `uji/` 9 foto → 9/9 benar (baseline yang harus dijaga) |
| Jarak | intra ≤ 0.325, inter ≥ 0.506 (margin min 0.195) — dari model dlib |
| Entry point | `main.go` (CLI), `store.go`, `learn.sh`, `test.sh` |
| Belum ada | HTTP API, auth, dashboard, swagger, mode switch, arsitektur berlapis |
| **cgo** | `go-face` butuh dlib + openblas + libjpeg (cgo). **Diizinkan**; pure Go tetap diutamakan untuk kode aplikasi |

CLI yang ada (harus tetap jalan setelah refactor):
```
go run . <image>        # cetak vector JSON
go run . learn <dir>    # rebuild DB dari <dir>
go run . test <dir>     # cocokkan semua file di <dir> ke DB
```

## 2. Tujuan

1. **Satu binary Go** untuk app + test mode; kode aplikasi pure Go, cgo hanya untuk dependency yang belum tergantikan (dlib).
2. **API** enroll/identify + **dashboard** (Tailwind, Chart.js — semua di-`go:embed`).
3. **Dokumentasi developer** via swaggo (`/swagger/index.html`).
4. Gaya visual **glassmorphism** yang konsisten (`DESIGN.md`) dan bebas pola "AI slop" (`AGENTS.md`).
5. Arsitektur **SOLID** dengan port/adapter, mudah menukar implementasi face pipeline.
6. **Model registry & versioning** (menu Training): buat versi model baru dari model aktif, aktivasi, dan pilih model yang dipakai.
7. **Frontend Vite** (Tailwind/Chart.js dari `package.json` via Deno) → `dist/` di-`go:embed`.
8. **E2E Playwright** dari login sampai semua menu, mulai dari database kosong.
9. **Loop Engineering**: pekerjaan selesai hanya kalau 100% sesuai `PLAN.md` + `DESIGN.md`.

Non-goal (sekitar dulu): multi-tenant, liveness/anti-spoof, deteksi banyak wajah per request, mobile SDK.

## 3. Mode aplikasi

| Cara jalan | Mode | Perilaku |
|---|---|---|
| `./sawangfr` tanpa argumen | **App** | serve HTTP (API + dashboard + swagger) |
| `./sawangfr serve` | **App** | sama, eksplisit |
| `./sawangfr vector <img>` | **Test** | cetak vector JSON |
| `./sawangfr learn <dir>` | **Test** | rebuild DB dari folder |
| `./sawangfr test <dir>` | **Test** | cocokkan folder ke DB, cetak PASS/FAIL |
| guard container hanya `-X main.dockerBuild=true`; `healthcheck` tetap diizinkan + argumen test | **Ditolak** | exit 1: `test mode disabled in container` |

```mermaid
flowchart TD
  A["./sawangfr"] --> B{"ada argumen?"}
  B -->|tidak| APP["App mode: serve"]
  B -->|"vector / learn / test"| C{"docker? (env ATAU build flag)"}
  C -->|tidak| TST["Test mode: CLI"]
  C -->|ya| ERR["exit 1: test mode disabled in container"]
  B -->|serve| APP
```

- Dockerfile: hanya `-ldflags "-X main.dockerBuild=true"` (tanpa env); `ENTRYPOINT ["/app/sawangfr"]` (tanpa argumen → app mode).
- Test mode ditolak kalau **salah satu** kondisi true. Env saja tidak cukup karena bisa ditimpa `docker run -e IS_DOCKER=false`.
- Guard dicek di `cmd/sawangfr/main.go` sebelum memanggil use-case test.
- Test mode **tetap memakai pipeline yang sama** dengan app, bukan implementasi terpisah.

## 4. Arsitektur runtime

```mermaid
flowchart LR
  subgraph Client
    B[Browser<br/>Chart.js]
    SW[Swagger UI]
    CLI[CLI test mode]
  end

  subgraph Server["sawangfr (Go; cgo hanya dlib)"]
    MUX[ServeMux + middleware]
    API["/api/v1<br/>X-API-Key"]
    DASH["Dashboard<br/>JWT cookie"]
    UC[use-case: enroll / identify / learn / retrain]
    subgraph face["internal/face (adapter)"]
      DET[Detector]
      EMB[Embedder]
    end
    MR[model registry]
    ST[store SQLite]
  end

  FS[(storage/<br/>database/ + photos/ + models/)]
  MOD[["models/ (baseline)<br/>go:embed"]]
  EMBED[[go:embed<br/>dist/ hasil vite]]

  B --> MUX
  SW --> MUX
  CLI --> UC
  MUX --> API --> UC
  MUX --> DASH --> UC
  DASH --> EMBED
  UC --> DET
  UC --> EMB
  UC --> MR
  UC --> ST --> FS
  MR --> FS
  DET --> MOD
  EMB --> MOD
```

## 5. Lapisan kode & SOLID

```mermaid
flowchart TB
  M[cmd/sawangfr<br/>composition root]
  H[internal/api<br/>handler tipis]
  D[internal/api<br/>UI handlers + view model]
  U[internal/usecase<br/>enroll, identify, learn]
  P["internal/domain<br/>entity + port (interface)"]
  A1[internal/face/detect<br/>pigo]
  A2[internal/face/embed<br/>ONNX pure Go]
  A3[internal/store<br/>SQLite]
  A4[internal/auth<br/>API key + JWT]
  A5[internal/media<br/>file foto]
  A6[internal/config<br/>env bootstrap]

  M --> H
  M --> D
  M --> A1
  M --> A2
  M --> A3
  M --> A4
  M --> A5
  M --> A6
  H --> U
  D --> U
  U --> P
  A1 -.->|implement| P
  A2 -.->|implement| P
  A3 -.->|implement| P
  A4 -.->|implement| P
  A5 -.->|implement| P
```

```
cmd/sawangfr/main.go       # mode switch + wiring (satu-satunya tempat "new")
internal/domain/           # Person, Vector, APIKey, IdentifyLog + port interface
internal/usecase/          # EnrollPerson, IdentifyFace, LearnFolder, ...
internal/face/             # Detector & Embedder interface
internal/face/dlib/        # adapter go-face (cgo) — default sekarang
internal/face/detect/      # kandidat pure Go (pigo), opsional
internal/face/embed/       # kandidat pure Go (ONNX interpreter), opsional
internal/store/            # SQLite: persons, vectors, models, api_keys, identify_log
internal/model/            # registry versi model + aktivasi
internal/auth/             # API key validator, JWT issuer/verifier
internal/media/            # simpan/hapus foto referensi
internal/config/           # env bootstrap + settings (default kode, override DB)
internal/api/              # handlers /api/v1 + dashboard UI + view model
internal/api/dist/         # hasil `deno task build` (vite) — di-commit, go:embed
web/                       # sumber frontend: vite.config.ts, src/, public/templates/
e2e/                       # Playwright: config, global setup, specs, fixtures
internal/train/            # training head (pure Go) + progress
internal/devtrigger/       # file pemicu rebuild air (komentar saja)
docs/                      # hasil swaggo
storage/                   # runtime volume (gitignored): database/, photos/, models/
THIRD_PARTY.md             # lisensi model & frontend
.env.example               # contoh env (satu-satunya file env yang di-commit)
.tool-versions             # pin Go/Node/Deno/golangci-lint
models/                    # baseline model + embed.go (package models, //go:embed *.dat) = v0
.gitignore .dockerignore Dockerfile docker-compose.yml
```

Pemetaan SOLID:

| Prinsip | Wujud |
|---|---|
| **S** | Handler hanya HTTP; use-case hanya orkestrasi; store hanya persistensi; detector & embedder terpisah |
| **O** | Tambah embedder baru (mis. model lain) tanpa mengubah handler/use-case |
| **L** | Semua implementasi `Embedder`/`Detector` bisa saling tukar; kontrak yang sama untuk CLI dan API |
| **I** | Interface kecil: `Detector`, `Embedder`, `PersonReader`, `PersonWriter`, `VectorIndex`, `ModelRegistry`, `APIKeyStore`, `TokenIssuer`, `PhotoStore`, `Config` |
| **D** | Use-case bergantung pada interface di `internal/domain`; implementasi di-wire dari `cmd` |

Aturan: tidak ada import dari `internal/api` ke `internal/store` langsung; semua lewat use-case + port. Detector tidak tahu soal DB/HTTP.

## 6. Keputusan

| Topik | Keputusan |
|---|---|
| **Security first** | kalau ada konflik antara kemudahan dan keamanan, pilih yang aman (default aman, opt-in untuk longgar) |
| **Pure Go** | diutamakan untuk kode sendiri. `CGO_ENABLED=1` diperbolehkan **hanya** untuk adapter dlib (`go-face`); jangan menambah cgo baru. Migrasi ke pure Go bersifat opsional (§12) |
| HTTP | stdlib `net/http` + `http.ServeMux` (Go 1.22 pattern), tanpa framework; listen `:5000` (env `PORT`) |
| Auth API | API key header `X-API-Key`, hash SHA-256 di tabel `api_keys` |
| Auth dashboard | password dari tabel `settings` (`dashboard_password_hash`, bcrypt); default kode `12345678` → **JWT HS256**, expired **24 jam** |
| JWT | cookie `dash_token` (`HttpOnly`, `SameSite=Lax`, `Max-Age=86400`), claim `sub/iat/exp/pv`; secret = env `JWT_SECRET`, kalau kosong pakai **default hardcode khusus development**; `pv = HMAC-SHA256(secret, hash)[:8]` |
| Frontend | **Vite** (dikelola **Deno**): `chart.js`, `tailwind` dari `package.json`, build ke `dist/` lalu di-`go:embed`; tanpa CDN |
| Chart | **Chart.js** dari npm (dibundel Vite), data dikirim server sebagai JSON, tema mengikuti `DESIGN.md` |
| Visual | **glassmorphism**, token & komponen di `DESIGN.md`; tanpa pola "AI slop" (lihat `AGENTS.md` + skill) |
| Konfigurasi | dua lapis: **tabel `settings`** (key/value) untuk konfigurasi runtime, dan **env** (dibaca via dotenv) untuk bootstrap. Tabel kosong = default kode; key yang ada menimpa default |
| Env file | dotenv membaca `.env` **kalau ada** (tidak di-commit). Hanya `.env.example` yang di-commit. Precedence: **env proses > `.env` > default kode** |
| Bootstrap | path state **fix**: `./storage` relatif cwd (tidak bisa diubah env). Env proses: `PORT`, `IS_DOCKER`, `JWT_SECRET`, `API_KEY`, `APP_ENV`, `MAX_CONCURRENT_IDENTIFY` (tabel di bawah) |
| Swagger | switch di menu Setting (`settings.swagger_enabled`, default **true**). Mati → `/swagger/*` balas 404 |
| CORS | menu **Origins** + env `CORS_ORIGINS` (dipisah koma, boleh lebih dari satu). Same-origin selalu boleh |
| Pagination | **semua endpoint list wajib pagination** (`page`, `per_page`, maks 100; default `settings.page_size`) |
| Rate limit | login & identify dibatasi per IP; angkanya di `settings` dan bisa diedit dari menu Setting |
| Request ID | middleware `X-Request-ID`: pakai dari klien kalau ada, kalau tidak generate; masuk log + response error |
| Health | `/api/v1/health` **tidak menyentuh DB** (liveness murni) |
| Tool versions | dipin di `.tool-versions` (Go, Node, Deno, golangci-lint); `air` via `go install` versi tetap |
| Password | disimpan **bcrypt hash** di `settings.dashboard_password_hash`; `pv` JWT = `HMAC-SHA256(JWT_SECRET, hash)[:8]` |
| State | semua yang persist di **`./storage`** (fix, relatif cwd): `database/face.db`, `photos/`, `models/` → satu docker volume |
| Ambang | default **0.45** di kode, override `settings.match_threshold`; **kalibrasi ulang** setelah migrasi model pure Go |
| Prefix API | semua endpoint developer di **`/api/v1/*`**; collection plural (`/persons`, `/models`), item singular (`/person/{id}`, `/model/{id}`); health di `/api/v1/health` (+ alias `/api/v1/healthz`) |
| Model awal | `models/*.dat` di repo **di-`go:embed`** sebagai `v0` (read-only, selalu tersedia walau storage kosong). File-nya tidak disalin ke storage |
| Model baru | `vN` disimpan di `storage/models/<version>/`; `models.path` menunjuk ke situ. Retrain = copy model aktif ke versi baru, `v0` tidak pernah ditimpa |
| **Vektor immutable** | model **tidak pernah** menulis, mengubah, menghapus, atau memfilter vektor. Training hanya **membaca** vektor. Ini invariant, bukan sekadar preferensi |
| Soft delete | tabel `models` pakai `deleted_at`: hapus = file artefak di storage dihapus, baris tetap; vektor tidak tersentuh. `base_model_id` nullable |
| Training | `POST /api/v1/train` langsung balas **200** `{model_id, version, status, progress}`; training jalan di background, klien **polling** `GET /api/v1/model/{id}` (progress 0–100) |
| Model dasar | training **selalu dari `dlib_face_recognition_resnet_model_v1.dat`** yang di-embed (v0). Model sebelumnya tidak dipakai sebagai base |
| Dataset training | **vektor yang sudah ada di DB** (snapshot `person_id + embedding`), bukan folder foto |
| Artefak | `vN` = head classifier di `storage/models/<version>/head.json` (+ checksum); embedding base tidak berubah |
| SQLite | DSN: `journal_mode=WAL`, `busy_timeout=5000`, `foreign_keys=ON`; satu koneksi tulis |
| Shutdown | SIGINT/SIGTERM → `http.Server.Shutdown` (10 dtk) lalu tutup DB; tidak ada server background |
| Cache settings | cache in-memory per key; saat Settings disimpan, **invalidasi hanya key itu** (bukan seluruh cache) |
| Aktivasi | `POST /api/v1/model/{id}/activate`; hanya mengganti head yang dipakai saat identify. Vektor tidak berubah, tidak ada reindex |
| Identify multi | `POST /api/v1/identify/faces`: semua wajah + `box` piksel; single identify tetap menolak >1 wajah |
| Build frontend | `deno install` lalu `deno task build` → `internal/api/dist/` (di-commit, di-embed). Editing UI = edit `web/`, bukan `dist/` |
| Test order | (1) unit backend Go, (2) unit frontend Vitest, (3) E2E Playwright. E2E merah → fix dan ulangi sampai hijau |
| E2E | **Playwright**; global setup **menghapus seluruh `storage/`** lalu boot server bersih (DB, foto, model vN hilang; `v0` embed tetap ada). Runner lewat Node (`deno task e2e`) |
| Docker | build `golang:1.27-bookworm` + `libdlib/libopenblas/libjpeg` (cgo); runtime `debian:bookworm-slim` + shared libs; volume `./storage:/app/storage`; healthcheck lewat `sawangfr healthcheck` |
| Dev runner | **air** (foreground, **jangan** jalankan backend di background). `.air.toml` sudah disesuaikan; restart paksa via `make trigger` (`.agents/scripts/touch_trigger.sh`) |
| Lint | **golangci-lint v2** dengan `.golangci.yml` yang sudah ada — **jangan diubah**. Wajib hijau di `make test`/`make check` |
| Loop Engineering | Implement → cek `PLAN.md` + `DESIGN.md` → kalau belum 100% identik, perbaiki dan ulangi (lihat §15) |
| Struktur | `cmd/` + `internal/` sesuai §5 |

```
storage/                      # satu-satunya folder persist (volume)
  database/face.db            # SQLite
  photos/<person-id>.<ext>    # foto referensi
  models/<version>/model.dat  # model vN (v0 tidak di sini, di-embed)
```

Path state **tidak** bisa dikonfigurasi: selalu `./storage` di working directory proses.

Environment variables yang dibaca backend:

| Env | Default | Keterangan |
|---|---|---|
| `PORT` | `5000` | port HTTP (`:PORT`); dashboard, API, swagger satu port |
| `IS_DOCKER` | `false` | `true` di image Docker; mematikan test mode (digabung build flag `dockerBuild`) |
| `JWT_SECRET` | hardcode dev | kalau diisi, dipakai; kalau kosong pakai konstanta dev (production **wajib** env) |
| `API_KEY` | kosong | opsional; bootstrap key pertama kalau tabel `api_keys` kosong |
| `APP_ENV` | `development` | `production` → tolak password default, cookie `Secure` |
| `MAX_CONCURRENT_IDENTIFY` | `GOMAXPROCS` | batas request identify paralel |
| `CORS_ORIGINS` | kosong | daftar origin dipisah koma (bootstrap menu Origins) |
| `TRUSTED_PROXIES` | kosong | CIDR/IP proxy tepercaya; kosong = `X-Forwarded-*` diabaikan |

Bukan env: `dockerBuild` = `-ldflags` build; `E2E` hanya dibaca tooling Playwright, bukan backend.

`.env` dibaca lewat `github.com/joho/godotenv` (kalau file ada). Precedence: **env proses > `.env` > default kode**. Commit hanya `.env.example`; `.env` ada di `.gitignore`.

Kunci `settings` yang dikenal (semua opsional, default dari kode):

| Key | Default | Dipakai untuk |
|---|---|---|
| `swagger_enabled` | `true` | switch Swagger di menu Setting |
| `dashboard_password_hash` | (kosong → `12345678`) | bcrypt hash password dashboard |
| `match_threshold` | `0.45` | ambang MATCH/UNKNOWN |
| `page_size` | `20` | pagination datatable (endpoint list) |
| `allowed_origins` | kosong | daftar origin CORS (menu Origins); env `CORS_ORIGINS` jadi nilai awal |
| `login_rate_limit_per_min` | `5` | percobaan login per IP per menit |
| `identify_rate_limit_per_min` | `30` | request identify per IP per menit |

Dependency:

| Modul | Untuk | Status |
|---|---|---|
| `github.com/golang-jwt/jwt/v5` | JWT dashboard | baru |
| `github.com/swaggo/swag`, `http-swagger/v2` | swagger | baru |
| `github.com/viant/sqlite-vec`, `modernc.org/sqlite` | DB + `vec_l2` | ada |
| `github.com/google/uuid` | UUIDv7 | ada |
| `golang.org/x/crypto` | bcrypt hash password | baru |
| `github.com/joho/godotenv` | baca `.env` (opsional) | baru |
| pure-Go detector/embedder | pengganti dlib | **spike P0** |
| `github.com/Kagami/go-face` | legacy | **dihapus** |

Tailwind/Vite/Deno hanya alat build (dev); output `dist/` di-commit + di-embed. Runtime tetap satu binary Go.

## 7. Data model

```mermaid
erDiagram
  PERSONS ||--o{ VECTORS : owns
  PERSONS ||--o{ IDENTIFY_LOG : "matched as"

  PERSONS {
    text id PK
    text name UK
    text photo
    datetime created_at
  }
  VECTORS {
    text id PK
    text person_id FK
    blob embedding
    datetime created_at
  }
  MODELS {
    text id PK
    text version UK
    text name
    text base_model_id FK
    text path
    integer dim
    real accuracy
    text status
    integer progress
    text checksum
    integer active
    datetime created_at
    datetime deleted_at
  }
  API_KEYS {
    text id PK
    text name
    text prefix
    text hash
    datetime created_at
    datetime last_used_at
    datetime revoked_at
  }
  IDENTIFY_LOG {
    integer id PK
    text person_id FK
    text model_id FK
    real distance
    text status
    text source
    text request_id
    datetime created_at
  }
  SETTINGS {
    text key PK
    text value
    datetime updated_at
  }
```

```sql
CREATE TABLE persons (
  id         TEXT PRIMARY KEY,     -- UUIDv7
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  photo      TEXT,                 -- path relatif di storage/photos
  created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
~~CREATE TABLE models (~~ (dihapus)
  id            TEXT PRIMARY KEY,      -- UUIDv7
  version       TEXT NOT NULL UNIQUE,  -- v0, v1, ...
  name          TEXT NOT NULL,
  base_model_id TEXT REFERENCES models(id),   -- selalu v0 (dlib .dat embedded); NULL utk v0
  path          TEXT NOT NULL,         -- storage/models/<version>/head.json ; v0 = '@embed'
  dim           INTEGER NOT NULL,      -- dimensi embedding base (128)
  accuracy      REAL,                  -- akurasi validasi head saat training
  status        TEXT NOT NULL DEFAULT 'ready',  -- ready | training | failed
  progress      INTEGER NOT NULL DEFAULT 0,     -- 0..100 untuk polling
  checksum      TEXT,                  -- sha256 head.json
  active        INTEGER NOT NULL DEFAULT 0,
  created_at    DATETIME DEFAULT CURRENT_TIMESTAMP,
  deleted_at    DATETIME                       -- soft delete: file dihapus, baris tetap
);
~~CREATE UNIQUE INDEX models_one_active~~ (dihapus) ON models(active) WHERE active = 1;

CREATE TABLE vectors (
  id         TEXT PRIMARY KEY,     -- UUIDv7
  person_id  TEXT NOT NULL REFERENCES persons(id) ON DELETE CASCADE,
  embedding  BLOB NOT NULL,        -- float32 little-endian, 128-D dari base model
  created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX vectors_person_id ON vectors(person_id);

CREATE TABLE api_keys (
  id           TEXT PRIMARY KEY,   -- UUIDv7
  name         TEXT NOT NULL,
  prefix       TEXT NOT NULL,
  hash         TEXT NOT NULL,      -- sha256 hex
  created_at   DATETIME DEFAULT CURRENT_TIMESTAMP,
  last_used_at DATETIME,
  revoked_at   DATETIME
);

CREATE TABLE identify_log (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  person_id  TEXT REFERENCES persons(id) ON DELETE SET NULL,
  model_id   TEXT REFERENCES models(id) ON DELETE SET NULL,
  distance   REAL NOT NULL,
  status     TEXT NOT NULL,        -- MATCH | UNKNOWN
  source     TEXT NOT NULL,        -- api | playground
  request_id TEXT,                 -- korelasi dengan log/response
  created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX identify_log_created_at ON identify_log(created_at);

CREATE TABLE settings (
  key        TEXT PRIMARY KEY,     -- swagger_enabled, dashboard_password_hash, match_threshold, ...
  value      TEXT NOT NULL,
  updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
```

- Tabel `settings` kosong saat DB baru; semua nilai jatuh ke default kode. Key yang ada menimpa default. Env dibaca dari `.env` (opsional) lalu env proses; dotenv **tidak** menimpa env proses yang sudah ada.
- `models.base_model_id` **nullable** (`NULL` untuk `v0`). Soft delete: `deleted_at` diisi + file di `storage/models/<version>/` dihapus; baris tetap untuk audit, tidak bisa diaktifkan/dipakai retrain.
- Versi skema disimpan di `PRAGMA user_version`; app menjalankan migrasi saat start (bukan hanya `learn.sh`), karena `storage/` persist di volume.
- `v0` tidak punya file di storage: model dibaca dari `go:embed models/`. Versi lain dibaca dari `storage/models/<version>/`.
- Vektor adalah data tetap: training membaca snapshot, tidak menulis/menghapus. `learn.sh` (test mode) menghapus isi `storage/` lalu membuat ulang.

## 8. Alur

### 8.1 Enroll

```mermaid
sequenceDiagram
  autonumber
  participant C as Client
  participant A as API
  participant U as usecase
  participant D as SQLite
  participant M as storage/photos

  C->>A: POST /api/v1/persons (X-API-Key, name, image[])
  A->>U: EnrollPerson(name, images)
  U->>D: SELECT id FROM persons WHERE name = ?
  alt nama sudah ada
    A-->>C: 409 Conflict
  end
  loop setiap image
    U->>U: decode, deteksi (wajib tepat 1 wajah), embed
    U->>D: INSERT INTO vectors
  end
  U->>M: simpan image pertama
  U->>D: INSERT INTO persons (photo)
  A-->>C: 201 {id, name, vectors, photo}
```

### 8.2 Identify

```mermaid
sequenceDiagram
  autonumber
  participant C as Client
  participant A as API
  participant U as usecase
  participant D as SQLite

  C->>A: POST /api/v1/identify (X-API-Key, image)
  A->>D: cek api_keys.hash, update last_used_at
  A->>U: IdentifyFace(image)
  U->>U: deteksi (1 wajah) + embed
  U->>D: SELECT p.name, vec_l2(v.embedding, ?) AS d ORDER BY d LIMIT 1
  U->>D: INSERT identify_logs (source='api', request_id, request, response, api_key_id, review_id)
  A-->>C: {match, person_id, distance, status}
```

### 8.3 MATCH / UNKNOWN

```mermaid
flowchart TD
  A[Embedding] --> B[SELECT jarak terkecil]
  B --> C{"distance <= match_threshold?"}
  C -->|ya| D["MATCH: nama + jarak"]
  C -->|tidak| E["UNKNOWN: kandidat terdekat + jarak"]
```

### 8.4 Login dashboard (JWT)

```mermaid
sequenceDiagram
  autonumber
  participant B as Browser
  participant W as Dashboard
  participant S as settings

  B->>W: POST /login (password)
  W->>S: dashboard_password_hash (kosong = default 12345678)
  W->>W: bcrypt compare
  alt cocok
    W-->>B: Set-Cookie dash_token (JWT HS256, exp 24 jam)
    B->>W: GET /dashboard (cookie)
    W->>W: verifikasi signature + exp + klaim pv
    W-->>B: HTML
  else salah
    W-->>B: 401 + pesan error di form
  end
```

### 8.5 Ganti password (menu Setting)

```mermaid
sequenceDiagram
  autonumber
  participant B as Browser
  participant W as Dashboard
  participant S as settings

  B->>W: POST /setting/password (current, new, confirm)
  W->>S: baca dashboard_password_hash (atau default)
  W->>W: bcrypt compare + validasi (>= 8 karakter)
  W->>S: UPSERT dashboard_password_hash = bcrypt(new)
  W->>W: update klaim pv
  W-->>B: 200 + flash "password disimpan"
  Note over B,W: token lama langsung tidak valid (pv berubah)
```

### 8.6 Navigasi dashboard

```mermaid
flowchart LR
  L["login"] --> DB["dashboard"]
  DB --> DS["dataset"]
  DS --> DD["dataset/:id"]
  DB --> TR["training"]
  DB --> PG["playground"]
  DB --> AK["api-keys"]
  DB --> OR["origins"]
  DB --> ST["setting"]
```

### 8.7 Mulai training (menu Training)

```mermaid
sequenceDiagram
  autonumber
  participant W as Dashboard Training
  participant U as usecase
  participant D as SQLite
  participant T as trainer head pure Go
  participant F as storage/models

  W->>U: POST /training/train
  U->>D: tolak kalau masih ada model status=training
  U->>D: snapshot vektor (person_id, embedding) — baca saja
  U->>D: INSERT models (vN, base=v0, status=training, progress=0)
  U-->>W: 200 {model_id, version, status, progress} (langsung, tanpa tunggu)
  U->>T: train(snapshot) di background
  loop setiap epoch
    T->>D: UPDATE models SET progress=%
  end
  T->>F: tulis head.json + checksum
  T->>D: UPDATE status=ready, accuracy=..., progress=100
  W->>U: polling GET /api/v1/model/{id}
  U-->>W: status, progress, accuracy
```

- Vektor hanya dibaca; tidak ada INSERT/UPDATE/DELETE pada tabel `vectors`.
- Kalau server restart saat status `training`, saat boot status diubah `failed` (tidak resume).

### 8.8 Aktivasi / pilih model

```mermaid
sequenceDiagram
  autonumber
  participant W as Dashboard Training
  participant U as usecase
  participant D as SQLite

  W->>U: POST /training/model/{id}/activate
  U->>D: model harus status=ready, checksum valid, bukan deleted
  U->>D: semua active=0, lalu id ini active=1
  U-->>W: 200 + model aktif baru
  Note over U,D: vektor tidak disentuh, identify memakai base + head aktif
```

### 8.9 Switch Swagger (menu Setting)

```mermaid
flowchart TD
  A["POST /setting/swagger (enabled)"] --> B["UPSERT settings.swagger_enabled"]
  B --> C{"enabled?"}
  C -->|"true"| D["/swagger/* dilayani"]
  C -->|"false"| E["/swagger/* → 404"]
  D --> F["berlaku pada request berikutnya"]
  E --> F
```

### 8.10 Identify banyak wajah (`/api/v1/identify/faces`)

```mermaid
sequenceDiagram
  autonumber
  participant C as Client
  participant A as API
  participant U as usecase
  participant D as SQLite

  C->>A: POST /api/v1/identify/faces (X-API-Key, image)
  A->>A: rate limit + max upload/piksel
  A->>U: IdentifyAllFaces(image)
  U->>U: deteksi SEMUA wajah (rect + score)
  alt wajah > 20
    A-->>C: 422 terlalu banyak wajah
  end
  loop setiap wajah
    U->>U: crop + embed (model aktif)
    U->>D: SELECT nama, vec_l2(v.embedding, ?)
    U->>D: INSERT identify_log (request_id sama)
  end
  A-->>C: 200 {width, height, faces:[{box, match, distance, status}], model_version}
```

## 9. API

Semua endpoint developer di bawah **`/api/v1/*`** dan wajib `X-API-Key`. Body `multipart/form-data`. Error `{"error":"..."}`.

| Method | Path | Body/Param | Respons |
|---|---|---|---|
| GET | `/api/v1/health` | — | `200 {"status":"ok"}` (tanpa auth) |
| GET | `/api/v1/healthz` | — | alias dari `/api/v1/health` (untuk probe) |
| POST | `/api/v1/persons` | `name`, `image` (boleh diulang) | `201 PersonDTO` |
| POST | `/api/v1/identify` | `image` | `200 {match, person_id, distance, status, model_version}` — **wajib tepat 1 wajah**; 0 atau >1 → `422` |
| POST | `/api/v1/identify/faces` | `image` | `200 {width, height, faces: [{box, match, person_id, distance, status}], model_version}` — semua wajah, array (boleh kosong) |
| GET | `/api/v1/persons` | `?page&per_page&q` | `200 {data:[PersonDTO], page, per_page, total}` |
| DELETE | `/api/v1/person/{id}` | — | `204` |
| GET | `/api/v1/models` | `?page&per_page` | `200 {data:[ModelDTO], page, per_page, total}` |
| GET | `/api/v1/model/{id}` | — | `200 ModelDTO` (`status`, `progress`, `accuracy`) — dipakai polling training |
| POST | `/api/v1/train` | — (memakai vektor yang ada) | `200 {model_id, version, status, progress}` (langsung) |
| POST | `/api/v1/model/{id}/activate` | — | `200 {active_version}` |
| DELETE | `/api/v1/model/{id}` | — | `204` (soft delete: file dihapus, baris tetap) |

Semua endpoint list wajib query `?page=1&per_page=20` (maks 100) dan mengembalikan `{data, page, per_page, total}`. Error selalu `{error, request_id}`.

**DTO** (satu paket `internal/api/dto`, tidak ada struct DB mentah di response):

| DTO | Field |
|---|---|
| `PersonDTO` | `id, name, vectors, photo_url, created_at` — path filesystem **tidak** diekspos; `photo_url` = `/media/{id}` |
| `ModelDTO` | `id, version, status, progress, accuracy, active, created_at, deleted_at, base_version` |
| `IdentifyDTO` | `match, person_id, distance, status, model_version, request_id` |
| `FaceDTO` | `box{x,y,w,h}, match, person_id, distance, status` |
| `PageDTO[T]` | `data, page, per_page, total` |
| `ErrorDTO` | `error, request_id` |
| `TrainDTO` | `model_id, version, status, progress` |

```json
{"match":"maudy-ayunda","person_id":"01a2...","distance":0.31,"status":"MATCH"}
{"match":null,"distance":0.53,"status":"UNKNOWN"}
```

- `name` 1..64 karakter, trim, unik (case-insensitive) → `409`.
- `POST /identify`: tiap `image` wajib tepat 1 wajah → `422` kalau 0 atau >1.
- `POST /identify/faces`: mendeteksi **semua** wajah; maksimum 20 wajah per request (lebih → `422`); `box` = `{x, y, w, h}` piksel pada gambar asli (bukan hasil resize internal).
- Contoh respons multi:
```json
{"width":1200,"height":800,"model_version":"v0","faces":[
  {"box":{"x":120,"y":80,"w":180,"h":180},"match":"raffi-ahmad","person_id":"01a2...","distance":0.24,"status":"MATCH"},
  {"box":{"x":700,"y":90,"w":160,"h":160},"match":null,"distance":0.61,"status":"UNKNOWN"}
]}
```
- Foto pertama disimpan, sisanya hanya vektor.
- Identify memakai jarak terkecil (belum agregasi per person).

## 10. Dashboard

### 10.1 Daftar menu (urutan sidebar, atas ke bawah)

| # | Menu | Route | Isi halaman | Aksi |
|---|---|---|---|---|
| 1 | **Dashboard** | `GET /dashboard` | stat card (person, vektor, model aktif), Chart.js: vektor per person (**semua model**), MATCH vs UNKNOWN 7 hari, total identify | lihat ringkasan |
| 2 | **Dataset** | `GET /dataset` | datatable person: nama, foto, jumlah vektor, model; pagination 20 + search | klik baris → detail |
| 2a | *(detail)* | `GET /dataset/{id}` | profil person, foto referensi, tabel vektor (model, dimensi, 128 nilai), jarak intra | hapus person |
| 3 | **Training** | `GET /training` | daftar versi model (v0 baseline, v1..), model aktif, metrik, status job; form retrain | retrain, aktifkan, hapus versi (soft delete) |
| 4 | **Playground** | `GET /playground` | upload 1 gambar, hasil MATCH/UNKNOWN + foto referensi | uji |
| 5 | **API Keys** | `GET /api-keys` | tabel key: nama, prefix, dibuat, terakhir dipakai, status; pagination | buat (`POST /api-keys`), revoke |
| 6 | **Origins** | `GET /origins` | daftar origin CORS (env `CORS_ORIGINS` + tambahan dari UI); pagination | tambah, hapus, aktif/nonaktif |
| 7 | **Setting** | `GET /setting` | password, switch Swagger, **threshold**, **rate limit login/identify**, info env read-only | simpan |

Auth: semua route butuh JWT, kecuali `GET/POST /login`; `POST /logout` hapus cookie.

### 10.2 Halaman Training (detail)

- **Model aktif** ditampilkan di atas (versi, dimensi, akurasi, jumlah vektor).
- Tabel versi: `version`, `base_version`, `accuracy`, `status` (`ready`/`training`/`failed`), `progress` (bar), `created_at`, aksi.
- **Tombol "Train model"**: `POST /training/train` → langsung sukses, lalu UI polling `GET /api/v1/model/{id}` setiap ~1 dtk dan menampilkan progress bar 0–100%.
- Base selalu `dlib_face_recognition_resnet_model_v1.dat` (embedded v0); tidak ada pilihan base lain.
- Dataset training = snapshot vektor di DB; **tidak** memakai folder foto dan tidak mengubah tabel `vectors`.
- Aktivasi manual atau opsi "aktifkan setelah selesai" (default aktif). Validasi: `status=ready`, checksum cocok, bukan `deleted`.
- Versi `v0` = base tanpa head (arsip, read-only, tidak bisa dihapus).
- Hapus versi (soft delete): hanya versi tidak aktif; file di `storage/models/<version>/` dihapus, baris diberi `deleted_at`. Versi terhapus tidak muncul di pemilih dan tidak bisa diaktifkan.

**Playground**
- Upload 1 gambar → pipeline sama dengan identify (wajib 1 wajah).
- MATCH: nama, jarak, **foto referensi** dari `storage/photos`, jumlah vektor person.
- UNKNOWN: kandidat terdekat + jarak + foto referensi kandidat.
- Error 0/>1 wajah / bukan gambar → pesan inline.
- Dicatat ke `identify_log` dengan `source='playground'`.

**Setting**
- **Switch Swagger** (default hidup): `settings.swagger_enabled`; mati → `/swagger/*` 404. Berlaku langsung tanpa restart.
- **Threshold** `match_threshold` (0.1–1.0, default 0.45) — bisa diubah dari sini, langsung dipakai identify berikutnya.
- **Rate limit** `login_rate_limit_per_min` (default 5) dan `identify_rate_limit_per_min` (default 30).
- Ganti password: lama, baru (min 8), konfirmasi; simpan bcrypt hash ke `settings.dashboard_password_hash`, invalidasi token lama.
- Tabel kecil "nilai aktif": `swagger_enabled`, `match_threshold`, `page_size`, `allowed_origins`, path `storage/*`, versi build (read-only).

**Origins**
- Sumber awal: env `CORS_ORIGINS` (dipisah koma). Tambahan/hapus dari UI disimpan di `settings.allowed_origins`.
- Middleware CORS hanya mengizinkan origin di daftar; same-origin selalu boleh. Preflight `OPTIONS` dijawab tanpa auth API key.

**Chart (Chart.js, embedded)**
- `canvas` per chart: vektor per person (bar, **semua model** — data tidak difilter), MATCH vs UNKNOWN 7 hari (doughnut), total identify (line).
- Data dari server: `<script type="application/json" id="chart-data">{...}</script>`, JS kecil di `static/app.js` membaca dan merender.
- Tema warna dari `DESIGN.md`; grid/garis tipis, tanpa animasi berlebihan (`prefers-reduced-motion`).
- Chart.js dari npm, ikut bundle Vite (tidak ada CDN / file manual).

**Embed & aset (Vite build)**

```
web/                         # sumber (yang diedit)
  vite.config.ts             # outDir: ../internal/api/dist, emptyOutDir
  src/main.js                # import chart.js, init chart, interaksi kecil
  src/app.css                # @tailwind + token DESIGN.md
  public/templates/*.html    # layout, login, dashboard, dataset, detail, training, api_keys, playground, setting
package.json                 # vite, chart.js, tailwind, @playwright/test
deno.json                    # tasks: build, e2e

internal/api/dist/     # hasil `deno task build` — di-commit
  assets/app.js
  assets/app.css
  templates/*.html
```

- `go:embed dist` di `internal/api`; `html/template` mem-parse dari `dist/templates`.
- `deno task build` = `vite build`; template disalin apa adanya dari `web/public/`.
- Pagination/search dirender server-side (tanpa fragment JS).
- Foto: `GET /media/{id}` (path dari DB, bukan input user).

## 11. Swagger (swaggo)

- `swag init -g cmd/sawangfr/main.go -o docs --parseDependency`
- Serve `/swagger/*` via `http-swagger`, `// @BasePath /api/v1`.
- Security definition `apiKey` header `X-API-Key` untuk semua `/api/v1`.
- Anotasi: ringkasan, parameter multipart, respons 200/401/409/422.
- `/swagger/*` **publik** (tanpa auth) — hanya dokumentasi, tidak mendokumentasikan endpoint dashboard.
- **Switch** `settings.swagger_enabled` dicek per request; `false` → 404. Default `true` kalau key tidak ada.
- `docs/` hasil generate **di-commit** supaya `go build` jalan tanpa memasang `swag`.

## 12. Opsi pipeline pure Go (spike P0, opsional)

Target: deteksi + embedding tanpa cgo **kalau memungkinkan**. Ini peningkatan, bukan syarat rilis: kalau gagal, `go-face`/dlib tetap dipakai. **Timebox 2 hari**; keputusan lanjut/berhenti setelah P0.3.

Aturan kalibrasi (penting):
- Ambang dikalibrasi **hanya** dengan leave-one-out pada `dataset/` (10 foto/orang).
- `uji/` **dibekukan** sampai laporan akhir, tidak dipakai untuk memilih model/ambang.
- Kriteria lulus: `uji/` **9/9**. Hasil 8/9 = gagal → hentikan pekerjaan API/UI dan putuskan model/runtime lain.

Default sekarang: `go-face` (dlib) sebagai adapter `Detector`+`Embedder` — cgo, tetap dipakai sampai ada pengganti yang lulus P0.

| Kandidat | Peran | Catatan |
|---|---|---|
| `github.com/esimov/pigo` | deteksi wajah | pure Go, cepat, sudah lama dipakai; landmark mata untuk alignment |
| ONNX interpreter pure Go (`github.com/owulveryck/onnx-go` atau fork aktif) | embedding | jalankan ArcFace/MobileFaceNet/SFace 112×112; **cek operator dulu** |
| `gorgonia` | rencana B | implementasi ulang network — hitungan minggu, bukan fallback cepat |

Langkah:
- [~] P0.0 — **cek operator** model kandidat terhadap daftar operator yang didukung interpreter; kalau < 100% → ganti model/runtime sebelum menulis kode
- [~] P0.1 — abstraksi `Detector`/`Embedder` + adapter mock
- [~] P0.2 — detektor pigo + alignment (mata), uji pada 30 foto dataset
- [~] P0.3 — embedder ONNX, pin file model + hash + lisensi di `models/`
- [~] P0.4 — kalibrasi ambang leave-one-out di `dataset/`, lalu jalankan `uji/` sekali
- [~] P0.5 — hapus `go-face` + test lama, ganti test pipeline baru

Kriteria lulus spike:
1. `CGO_ENABLED=0 go build` sukses; binary jalan tanpa dlib/openblas/libjpeg.
2. `uji/` 9/9 dengan ambang hasil P0.4.
3. Latency identify (1 wajah, foto ~1000px) < 500 ms di mesin dev.
4. Ambang, model, dan hash model dicatat di README/PLAN.

### Training head (pure Go, dari vektor)

Batasan teknis yang harus jujur: 128-D output **tidak bisa** dipakai untuk melatih ulang jaringan gambar. Yang bisa dilatih dari vektor adalah **head classifier** di atas base embedding. Jadi "retrain" = train head baru; base tetap `dlib_face_recognition_resnet_model_v1.dat` (v0, embedded, tidak diubah).

- Artefak `vN`: `storage/models/<version>/head.json` (weights, label map, checksum). `v0` = tanpa head (`@embed`).
- Trainer pure Go di `internal/train` (logistic regression/softmax, tanpa cgo, tanpa tfgo), jalan sebagai goroutine **di dalam proses server** (bukan proses background terpisah).
- Progress per epoch → `models.progress`; selesai → `status=ready`, `accuracy` dari split validasi 20%.
- Gate: ≥ 2 person, ≥ 5 vektor/person, total ≥ 20 vektor. Kalau gagal gate → model `failed`, tidak bisa diaktifkan.
- Restart saat `training` → saat boot diubah `failed` (tidak resume).
- Kalau nanti butuh fine-tune CNN (bukan dari vektor), itu proyek terpisah: butuh gambar dan runtime non-dlib, tidak termasuk plan ini.
- **cgo diterima**: dlib tetap base default. Kalau P0 berhasil, pindah base berarti embedding pindah ruang — vektor lama tidak bisa dihitung ulang (immutable), jadi keputusan migrasinya diambil saat P0 benar-benar berhasil, bukan sekarang.

### Frontend tooling (bukan runtime)

- `deno install` membaca `package.json` (vite, chart.js, tailwind, @playwright/test).
- `deno task build` → `internal/api/dist/` (JS/CSS bundle + salinan template dari `web/public/`).
- `dist/` **di-commit** supaya build Go tidak butuh Deno/Node.
- `dist/` hasil build; jangan diedit manual. Edit sumber di `web/`.

## 13. Matching & kalibrasi

- Enroll: 1 vektor per foto, semua vektor person disimpan, ditandai `model_id` = model aktif.
- Identify: embedding query dari **base** (selalu sama), jarak terkecil (`vec_l2`) ke semua vektor; head aktif hanya memberi skor/peringkat tambahan; `MATCH` bila `<= settings.match_threshold` (default 0.45).
- Model hanya "membaguskan" hasil: training membaca vektor, aktivasi mengganti head; vektor tidak pernah diubah/dihapus.
- Ganti model = vektor lama tidak dipakai sampai re-index; response identify menyertakan `model_version`.
- Ambang dibaca dari `settings.match_threshold` kalau ada; kalau tidak, default kode 0.45. Angka acuan sekarang (dlib): intra ≤ 0.325, inter ≥ 0.506. **Angka ini tidak otomatis berlaku** untuk model pure Go; hitung ulang setelah P0.4.
- Vektor mentah model (tidak dinormalisasi) — konsisten di enroll & identify.

## 14. Validasi & keamanan

- Tepat 1 wajah per gambar (`422`).
- Upload: `http.MaxBytesReader` 10 MB, tipe dicek via `image.DecodeConfig`, **dan** batas piksel `MAX_PIXELS=40_000_000` (tolak sebelum decode — mencegah decode bomb).
- `http.Server`: `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`; identify dibatasi semaphore env `MAX_CONCURRENT_IDENTIFY` (default `GOMAXPROCS`).
- API key: hash SHA-256, constant-time compare, tolak `revoked_at`; `last_used_at` di-update maksimal 1×/menit per key (hindari write panas).
- JWT: signature + `exp` + `pv` (HMAC, lihat §6); cookie `HttpOnly`, `SameSite=Lax`, `Secure` di HTTPS.
- Password: bcrypt (`settings.dashboard_password_hash`); verifikasi constant-time; `.env` tidak menyimpan password.
- CSRF: `SameSite=Lax` + cek `Origin` untuk POST dashboard.
- Nama person tidak dipakai di path file (UUID).
- Header keamanan: `Content-Security-Policy` (script/style dari self), `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`.
- Login dashboard: rate limit per IP dari `settings.login_rate_limit_per_min` (default 5) + delay konstan saat gagal; jangan bocorkan beda "password salah" vs "user tidak ada".
- Identify (single & faces): rate limit per IP dari `settings.identify_rate_limit_per_min` (default 30) → `429` + `Retry-After`; tetap dibatasi semaphore `MAX_CONCURRENT_IDENTIFY`.
- `identify/faces`: maks 20 wajah per request; tiap wajah ditulis ke `identify_log` dengan `request_id` yang sama (biaya deskriptor ~N kali).
- `box`: integer piksel pada gambar **setelah auto-orient EXIF** (decode → putar sesuai tag → baru deteksi); `width`/`height` yang dikirim adalah dimensi setelah orientasi. Tanpa EXIF, = piksel file.
- Metrics: `GET /metrics` (wajib API key) dengan counter `http_requests_total{method,route,code}`, `identify_total{status}`, `identify_faces_total`, `training_total{result}`, `db_errors_total`; tanpa data pribadi (tanpa nama person).
- Validasi `settings`: `match_threshold` ∈ (0.1,1], `page_size` ∈ [10,100], `login_rate_limit_per_min` ∈ [1,100], `identify_rate_limit_per_min` ∈ [1,1000], `swagger_enabled` boolean, `allowed_origins` harus origin valid (`scheme://host[:port]`, tanpa path); tolak selain itu (400).
- CORS: middleware hanya meloloskan origin di `allowed_origins` (env `CORS_ORIGINS` sebagai seed); `OPTIONS` preflight tanpa API key; tanpa wildcard `*` kalau cookie/credential dipakai.
- Request ID: **selalu dibuat backend** (UUIDv7), bukan dari klien; disimpan di context, log, dan `error.request_id`.
- TLS/proxy: `X-Forwarded-*` hanya dipercaya kalau remote IP ada di `TRUSTED_PROXIES` (CIDR/IP, dipisah koma); kalau kosong, header diabaikan. Cookie `Secure` + HSTS hanya saat HTTPS terdeteksi.
- Enroll: simpan foto setelah transaksi DB sukses; kalau DB gagal, hapus file supaya tidak ada orphan.
- CSP: `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'`. Dilarang `hx-on`/inline handler (butuh `unsafe-eval`); pakai listener di `app.js`.
- Training: hanya 1 job aktif (guard `models.status='training'` lewat transaksi/CAS); gate §12 (≥2 person, ≥5 vektor/person, ≥20 vektor); aktivasi hanya `status=ready`, checksum valid, bukan `deleted`; vektor tidak disentuh.
- Training tidak membaca gambar/folder; sumbernya snapshot `vectors` (read-only).
- Soft delete model: hapus file model + set `deleted_at`, baris tetap (audit); vektor **tidak** dihapus. Versi terhapus tidak boleh diaktifkan/dipakai retrain.
- Health `/api/v1/health` tidak query DB (liveness); jangan log gambar/vektor/password/key.

## 15. Loop Engineering (wajib)

Satu bagian pekerjaan dianggap selesai hanya kalau **100% identik** dengan `PLAN.md` + `DESIGN.md`.

```mermaid
flowchart TD
  A[Implement satu bagian] --> B[Cek PLAN.md:<br/>route, menu, skema]
  B --> C[Cek DESIGN.md:<br/>token, layout, aksesibilitas]
  C --> D{Semua checklist 100%?}
  D -->|ya| E[Commit + tandai selesai]
  D -->|tidak| F[Catat deviasi + perbaiki]
  F --> B
```

Aturan:
1. Satu iterasi = satu bagian kecil (satu endpoint / satu menu), bukan seluruh app.
2. Checklist minimum: method+path sesuai §9, urutan menu sesuai §10.1, label/teks, token visual `DESIGN.md`, larangan AI-slop, tidak ada request eksternal, `make verify` hijau.
3. Satu deviasi pun → perbaiki dan ulangi checklist; **jangan** menandai selesai.
4. Setelah 2 iterasi masih beda → berhenti, tulis deviasi + opsi keputusan; jangan diam-diam menyimpang.
5. Bukti: output `make verify`, screenshot 1280/390, checklist di commit/PR.

Kalau dikerjakan agen: agen wajib mengulang prompt/patch-nya sendiri sampai checklist 100%, bukan menyerahkan hasil 90%.

## 16. Fase kerja

**P0 — Opsi pure Go (tidak blocking)**
- [~] P0.0 — cek operator model, lalu P0.1–P0.5 (lihat §12); kalau gagal, app tetap jalan dengan dlib

**Target Makefile** (satu sumber untuk PLAN dan AGENTS.md)

| Target | Isi |
|---|---|
| `make build` | `CGO_ENABLED=1 go build -o bin/sawangfr ./cmd/sawangfr` (butuh dlib/openblas/jpeg; `dist/` sudah di-commit) |
| `make dev` | `air` (pakai `.air.toml` yang ada) |
| `make lint` | `golangci-lint run ./...` (pakai `.golangci.yml` yang ada) |
| `make test` | `golangci-lint run ./... && gofmt -l . && go vet ./... && go test ./...` + unit frontend (`deno task test:unit`) |
| `make web` | `deno install && deno task build` → `internal/api/dist/` |
| `make swagger` | `swag init -g cmd/sawangfr/main.go -o docs --parseDependency` |
| `make trigger` | `.agents/scripts/touch_trigger.sh` — sentuh file pemicu agar air restart |
| `make e2e` | `deno task e2e` (hapus `storage/` total, boot server, jalankan Playwright) |
| `make check` | alias `make lint test` |
| `make verify` | `make test && make e2e` |
| `make docker` | build image dengan `--build-arg` + `-ldflags "-X main.dockerBuild=true"` |

**Repo & runtime**
- [x] S1 — pindahkan state ke `storage/{database,photos,models}`, `go:embed models/` untuk `v0`
- [x] S2 — tabel `settings` + `settings.Service` (default kode, override DB), `dashboard_password_hash`, threshold, rate limit, origins
- [x] S3 — dotenv: load `.env` opsional (env proses menang) + commit `.env.example`
- [x] S7 — script air (`.agents/scripts/build_server.sh`, `cleanup_air_port.sh`) + target `make dev`
- [x] S8 — golangci-lint masuk `make test`/`make check` (config tidak diubah); perbaiki temuan lint
- [x] S4 — `.gitignore` (abaikan `storage/`, `node_modules/`, `bin/`, report E2E), `.dockerignore`
- [x] S5 — `Dockerfile` + `docker-compose.yml` (port `5000:5000`, volume `./storage:/app/storage`, `IS_DOCKER=true`, healthcheck)
- [x] S6 — subcommand `sawangfr healthcheck` (GET `http://127.0.0.1:$PORT/api/v1/health`, exit code)
- [x] S9 — `.tool-versions` (Go, Node, Deno, golangci-lint) + pin versi air
- [x] S10 — `.air.toml` disesuaikan dengan struktur project + file pemicu `.agents/scripts/touch_trigger.sh`
- [x] S11 — `THIRD_PARTY.md` (lisensi model dlib, Chart.js, Tailwind, Poppins)

**Refactor**
- [x] R1 — `cmd/` + `internal/` (domain, usecase, store, auth, media, config) sesuai §5
- [x] R2 — Mode switch (app/test, guard env **+** `dockerBuild`) + `serve`
- [x] R3 — `learn`/`test` CLI di atas use-case yang sama dengan API
- [x] R4 — `make build` menghasilkan binary (`CGO_ENABLED=1` untuk dlib); opsi pure Go tidak blocking
- [x] R5 — Migrasi skema (`PRAGMA user_version`) + index + retensi `identify_log`
- [x] R6 — hapus legacy: `main.go`/`store.go` root, `face.db` (hasil test, **tanpa migrasi**), `face-vector`; `learn.sh`/`test.sh` diarahkan ke `storage/` (mode test saja)

**API**
- [x] A1 — Middleware API key + `/api/v1/health` (+ alias `/healthz`)
- [x] A2 — `POST /api/v1/persons` (N foto, transaksi, foto pertama)
- [x] A3 — `POST /api/v1/identify` (single-face, 422 kalau != 1) + threshold + log + `model_version`
- [x] A11 — `POST /api/v1/identify/faces` (multi wajah + `box`) + cap 20 + log per wajah + fixture grup untuk test
- [x] A4 — `GET /api/v1/persons`, `DELETE /api/v1/person/{id}`
- [x] A5 — `GET /api/v1/models`, `GET/POST/DELETE /api/v1/model/{id}`, `retrain`, `activate`
- [x] A7 — pagination wajib di semua endpoint list (`page`, `per_page`, total) + envelope response
- [x] A8 — middleware request ID + error envelope `{error, request_id}`
- [x] A9 — CORS dari `allowed_origins` + `OPTIONS` preflight
- [x] A10 — rate limit login & identify (settings) + `Retry-After`
- [x] A12 — DTO di `internal/api/dto`; semua handler hanya mengembalikan DTO (tanpa struct DB/path)
- [x] A13 — `GET /metrics` (API key) + counter dasar
- [x] A14 — training: `POST /train` (200) + polling `GET /model/{id}` + progress di DB
- [x] A6 — Swaggo + `/swagger/*` (`@BasePath /api/v1`)

**Training & model registry**
- [x] M1 — tabel `models` (progress, checksum) + registrasi `v0` dari `go:embed models/` (tanpa menyalin file)
- [x] M2 — `internal/train`: head pure Go + progress + gate data + mark failed saat restart
- [x] M3 — `POST /api/v1/train` (200 langsung) + polling `GET /api/v1/model/{id}`
- [x] M4 — `/training`: tombol Train, progress bar polling, daftar versi, aktivasi, soft delete
- [x] M5 — aktivasi: validasi status/checksum/deleted; vektor tidak disentuh

**Settings (menu Setting)**
- [x] G1 — switch Swagger (`settings.swagger_enabled`, default nyala, 404 saat mati)
- [x] G2 — ganti password → bcrypt ke `settings`, `pv` token ikut berubah
- [x] G3 — threshold & rate limit bisa diedit (validasi + simpan ke `settings`)
- [x] G4 — menu **Origins**: list/tambah/hapus origin, seed dari `CORS_ORIGINS`
- [x] G5 — tampilkan nilai aktif (page_size, path storage, versi)

**Dashboard**
- [x] D1 — embed assets, layout glassmorphism + sidebar, login/logout JWT
- [x] D2 — `/dashboard` + Chart.js (embedded)
- [x] D3 — `/dataset` datatable + pagination + search
- [x] D4 — `/dataset/{id}` detail + tabel vektor
- [x] D5 — `/api-keys` list/create/revoke
- [x] D6 — `/playground`
- [x] D7 — `/training`: tombol Train + polling progress bar + daftar versi (UI dari M3)
- [x] D8 — `/setting` ganti password + switch Swagger (tabel `settings`)
- [x] D9 — `make web` (Vite) + Chart.js init dari `dist/`

**Frontend (Vite + Deno)**
- [x] F1 — scaffold `web/` (`vite.config.ts`, `src/main.js`, `src/app.css`, `public/templates/`), `package.json` + `deno.json` (tasks)
- [x] F2 — `deno task build` → `internal/api/dist/`, `go:embed dist`, template dibaca dari dist
- [x] F3 — Chart.js dibundel, init chart, Tailwind pakai token `DESIGN.md`
- [x] F4 — hapus aset manual lama, tidak ada lagi `static/*.min.js`

**E2E (Playwright)**
- [x] E1 — `e2e/` config (`baseURL http://127.0.0.1:5051`) + `e2e/start.sh`: **hapus `storage/` lalu boot server** (reset sebelum server pegang DB) + healthcheck
- [x] E2 — spec: login → buat API key → enroll via API → dataset + detail (pagination) → training (retrain + activate) → playground (MATCH/UNKNOWN) → **identify/faces** (fixture grup, cek jumlah `faces` & `box`) → setting (password, threshold, rate limit) → origins (tambah/hapus) → login ulang → logout → swagger
- [x] E3 — assert urutan menu, chart canvas, tidak ada request eksternal, error 0/>1 wajah
- [x] E5 — Playwright: `screenshot: only-on-failure`, `trace: retain-on-failure`, console log + log e2e disimpan ke `test-results/` untuk bahan fixing
- [x] E4 — `make e2e` jalan dari nol (database benar-benar kosong)

**Test & docs**
- [x] T1 — unit backend: `personFromFile`, `toJPEG`, threshold, hash key, JWT, settings default/override, bcrypt, mode guard
- [x] T2 — handler test: auth 401, enroll 201/409/422, identify MATCH, JWT expired, swagger 404 saat mati
- [x] T2b — unit frontend (Vitest): pemetaan data chart, donut, sparkline
- [x] T2c — urutan wajib: `make test` (backend+frontend) hijau → baru `make e2e`; E2E merah = fix + ulangi
- [x] T3 — regresi `uji/` (target 9/9) tetap bisa lewat `test.sh`
- [x] T4 — README: setup, tabel `settings`, `curl`, docker volume `storage/`, backup `VACUUM INTO`, mode table
- [x] T5 — Dockerfile multi-stage (cgo + dlib saat build, runtime Debian slim + shared libs), `ENV IS_DOCKER=true`, `-ldflags dockerBuild`
- [x] P10 (nanti) — ANN `vec0`, agregasi per person, re-rank

## 17. Risiko & catatan

- **Pure Go hanya opsional**: operator ONNX bisa tidak lengkap, akurasi bisa turun. Kalau P0 gagal, dlib tetap dipakai; jangan jadikan blocker.
- **Training memakai vektor, bukan gambar**: yang dihasilkan hanya head classifier di atas base dlib; bukan CNN baru. Jangan menjanjikan "retrain dlib".
- **`dlib_face_recognition_resnet_model_v1.dat` bukan checkpoint TensorFlow**: fine-tune CNN dari file itu tidak bisa; alasan di §12.
- **Progress training hilang saat restart**: model yang masih `training` ditandai `failed`, tidak resume.
- **Data 30 foto tidak cukup untuk melatih ulang ResNet**: training di plan ini hanya head dari vektor; gate ≥5 vektor/person (§12).
- Dataset kecil (3 orang, 10 foto/orang). Foto Raffi/Nagita sebagian dari media (tidak bebas lisensi), jangan dipublikasikan.
- Password default `12345678` hanya untuk lokal; log warning, tolak boot bila `APP_ENV=production` dan belum ada `dashboard_password_hash` di `settings`.
- JWT `exp` 24 jam tanpa refresh: login ulang tiap hari. Secret: env `JWT_SECRET`; kalau kosong dipakai konstanta dev — **production wajib set env** (boot ditolak kalau `APP_ENV=production` dan masih default).
- **Base embedder tidak boleh dicampur**: vektor dlib dan vektor base pure Go berada di ruang berbeda. Selama transisi P0, query hanya boleh memakai satu base; lihat keputusan (a)/(b)/(c) di §12.
- `identify/faces` biayanya ~N wajah (deteksi + N descriptor + N query). Cap 20 bukan jaminan aman: rate limit + semaphore tetap wajib.
- Versi tool dipin di `.tool-versions`; jangan upgrade tanpa menguji `make web` + `make e2e`.
- Lockfile JS (`deno.lock`/`package-lock.json`) wajib di-commit; jangan install tanpa lock.
- `storage/` = backup: `VACUUM INTO 'storage/database/backup.db'` (atau `sqlite3 .backup`) + salin `photos/` dan `models/` saat app berhenti. Copy file mentah saat hidup tidak aman karena WAL (`-wal`/`-shm`).
- `learn.sh` hanya untuk test mode dan **menghapus isi `storage/`**; jangan dijalankan saat app hidup atau di container.
- `identify_logs` tumbuh terus (retensi `log_retention_days`, default 30 hari) → index `created_at` sudah ada, tambah retensi 90 hari (hapus saat start).
- Model `v0` di-embed ke binary (bukan `COPY models/`); image tidak butuh file model eksternal. Model `vN` ada di volume `storage/models/`.
- Build frontend & E2E butuh Deno + Node (Playwright runner); runtime tidak. `dist/` di-commit supaya `go build` tetap tanpa toolchain JS.
- `.env` hanya untuk bootstrap dan **tidak di-commit**; konfigurasi runtime tetap di `settings`. Jangan menaruh password/secret di `.env` (password di `settings`, `JWT_SECRET` boleh env).
- `storage` **fix** di `./storage` relatif cwd: test dan app memakai folder yang sama; E2E harus menghapusnya atau dijalankan di worktree terpisah.
- Container jalan sebagai `nonroot`: bind mount `./storage` harus writable oleh uid container di Linux (chown/chmod), kalau tidak enroll gagal.
- `.golangci.yml` jangan diubah. `.air.toml` sudah disesuaikan dengan struktur project; ubah hanya kalau folder berubah, restart via `make trigger`.
- E2E menghapus seluruh `./storage` (path fix) — jalankan di clone/worktree terpisah, jangan di mesin dengan data produksi.
- Template Go tidak punya HMR: setiap edit template → `make web` ulang sebelum lihat hasil.
- Vite/rollup/esbuild di Deno belum tentu mulus; `make web` boleh fallback ke Node, yang penting output `dist/` sama.
- E2E: hapus `storage/` **sebelum** server start (script terpisah), bukan di globalSetup yang urutannya bisa setelah webServer — kalau tidak, SQLite tetap memegang file yang sudah dihapus.
- `go:embed` tidak bisa mengakses `../../models`; baseline harus punya package embed sendiri di dalam `models/`.
- Soft delete model menghapus file permanen; barisnya tetap ada (audit) dan tidak bisa dipulihkan tanpa rebuild dari base.

## 18. Pertanyaan terbuka

1. Model embedding pure Go mana yang dipakai (ArcFace vs MobileFaceNet vs SFace) — diputuskan setelah P0.3?
2. Foto referensi disimpan apa adanya atau diperkecil (max 1024px)?
3. Playground boleh "enroll langsung" saat UNKNOWN, atau read-only?
4. Perlu endpoint verifikasi 1:1 (`POST /api/v1/verify`) sekarang atau nanti?

## 19. Status implementasi (2026-12-07)

PLAN ini sudah dieksekusi penuh, termasuk deviasi yang sebelumnya tercatat.

| Area | Status |
|---|---|
| Mode app/test/`healthcheck`/guard `IS_DOCKER`+ldflags | selesai |
| `storage/` fixed, schema+migrasi `user_version`, WAL, busy_timeout, graceful shutdown | selesai |
| Env + dotenv + `.env.example`, settings table + cache per-key | selesai |
| Auth: API key (sha256, revoke, throttle), password bcrypt, JWT 24 jam + `pv` | selesai |
| API: health, persons CRUD (+ tambah foto/vektor), pagination, identify, identify/faces+`box`, models, train, activate, soft delete, metrics | selesai |
| Middleware: request ID (server), CORS, rate limit login+identify, trusted proxy CIDR, cookie/security | selesai |
| Training head pure Go dari vektor + progress polling + auto-activate + gate data | selesai |
| **Frontend Vite + Deno**: Chart.js, Tailwind dari `package.json`, build ke `internal/api/dist`, di-`go:embed` | selesai (`make web`) |
| **Swagger**: `swag init` + `http-swagger`, `/swagger/` + `doc.json`, toggle Setting | selesai (`make swagger`) |
| **Playwright E2E**: reset `storage/`, login → API key → enroll → dataset → training → playground → setting → origins → swagger → logout/login | selesai (`make e2e`) |
| **Unit frontend** (Vitest) untuk `chartConfig` | selesai (bagian `make test`) |
| Dashboard server-rendered glassmorphism, 7 menu, progress bar training | selesai |
| Embed model `models/` + ekstraksi `storage/models/_embedded` (file dlib, bukan tabel `models`) | selesai |
| Test: unit + integration (dlib) + E2E + regresi 9/9 | selesai |
| Make targets: `build/test/web/e2e/swagger/lint/check/verify/dev/trigger` | selesai |

Catatan operasional:
- E2E memakai port **5051** karena di macOS port 5000 dipakai AirPlay Receiver (5050 dipakai instance dev).
- Dockerfile/compose sudah disinkronkan, tetapi `docker build` tidak dijalankan di mesin ini.

Catatan rilis UI (v2): tema dashboard/login menjadi **light blue** mengikuti desain terbaru; sidebar punya state collapse (icon-only) dengan preferensi tersimpan; dashboard memakai komponen kartu, tabel, feed aktivitas, dan Chart.js. Endpoint publik baru `GET /api/v1/auth/password-status` dipakai untuk menyembunyikan hint password default di login.

Catatan implementasi: handler API dan dashboard berada di package `internal/api` sebagai satu adapter HTTP; view-model dashboard memakai struct/map lokal, sedangkan response `/api/v1` memakai DTO di `internal/api/dto`.


---
> Diperbarui 2026-12-08T01:15:14Z (diselaraskan dengan PLAN terbaru): tandai "CREATE TABLE models (" dihapus
> Diperbarui 2026-12-08T01:15:14Z (diselaraskan dengan PLAN terbaru): tandai "CREATE UNIQUE INDEX models_one_active" dihapus
> Diperbarui 2026-12-08T01:15:14Z (diselaraskan dengan PLAN terbaru): ganti "| Embed model `models/` + ekstraksi `storage/models/_embedded` | selesai |" → "| Embed model `models/` + ekstraksi `storage/models/_embedded` (file dlib, bukan tabel `models`) | selesai |"
> Diperbarui 2026-12-08T06:37:29Z (diselaraskan dengan PLAN terbaru): ganti "`IS_DOCKER=true` **atau** build flag `dockerBuild`" → "guard container hanya `-X main.dockerBuild=true`; `healthcheck` tetap diizinkan"
> Diperbarui 2026-12-08T06:37:29Z (diselaraskan dengan PLAN terbaru): ganti "`ENV IS_DOCKER=true` **dan** `-ldflags "-X main.dockerBuild=true"`" → "hanya `-ldflags "-X main.dockerBuild=true"` (tanpa env)"
> Diperbarui 2026-12-08T06:37:29Z (diselaraskan dengan PLAN terbaru): ganti "identify_log (source='api', model_id=aktif, request_id)" → "identify_logs (source='api', request_id, request, response, api_key_id, review_id)"
> Diperbarui 2026-12-08T06:37:29Z (diselaraskan dengan PLAN terbaru): ganti "identify_log` tumbuh terus" → "identify_logs` tumbuh terus (retensi `log_retention_days`, default 30 hari)"

## 2026-12-07T10:10:45Z — PLAN — revisi datatable dashboard

# PLAN — revisi datatable dashboard

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Halaman Dataset: kolom `Validations` dan `Matches` menampilkan angka yang sama-sama berasal dari `identify_log`, membingungkan.
- Nama person bisa diklik, sementara sudah ada tombol aksi di kolom Action → dua jalur untuk tujuan yang sama.
- Fokus search hilang setiap debounce selesai (htmx swap mengganti `#page`).
- Belum ada aksi tambah data dan refresh cepat di dekat search.
- Footer masih Inggris ("Show 10 of 3").
- Belum ada cara mengganti nama person dari dashboard (hanya API + hapus).

## 2. Tujuan
- Satu kolom statistik yang jelas (Matches saja), nama tidak lagi bisa diklik.
- Fokus search kembali ke input setelah request debounce selesai.
- Tombol ikon Phosphor: tambah data + refresh, di kiri search.
- Footer bahasa Indonesia: "Tampilkan 10 dari total N data".
- Aksi Edit nama di kolom Action (bukan hanya API).

## 3. Perubahan
- `web/public/templates/components/datatable.html`: toolbar kiri (tambah/refresh ikon) + search kanan, footer Indonesia.
- `internal/api/handlers.go`: baris dataset (nama teks biasa, Matches saja), `dtData.AddURL/AddLabel/RefreshURL`, handler tambah/edit/rename person.
- `internal/store/store.go`: `RenamePerson`, hapus `Validations` dari `Person` dan query list.
- `internal/api/dto/dto.go`, `internal/api/api.go`: hapus field `validations`.
- Route baru: `GET /dataset/new`, `POST /dataset/new`, `GET /dataset/{id}/edit`, `POST /dataset/{id}/edit`.
- Template baru: `dataset-new.html`, `dataset-edit.html`.
- `web/src/app.css`: gaya toolbar ikon + field form.
- `web/src/legacy.js`: pulihkan fokus search setelah `htmx:afterSwap`, tombol refresh.
- Test: store rename (duplikat case-insensitive), handler rename 409/303.
- `e2e/tests/app.spec.ts`: navigasi lewat tombol Vectors (nama bukan link lagi).

## 4. Fase
- [x] Komponen datatable (toolbar ikon, footer Indonesia, AddURL/RefreshURL)
- [x] Dataset: nama non-link, kolom Matches saja, aksi Vectors + Edit
- [x] Tambah data person dari dashboard (`/dataset/new`)
- [x] Edit nama person (`/dataset/{id}/edit`)
- [x] Fokus search pulih setelah debounce
- [x] Test Go + Vitest + E2E hijau, `make web` & `make build`
- [x] Arsip PLAN + commit

## 5. Risiko
- Menghapus `validations` dari response API = perubahan kontrak; field bertahan di DB, hanya tidak diekspos.
- `web/dist` ikut berubah (di-commit, di-embed) → wajib `make web` sebelum `make build`.
- E2E bergantung pada teks tombol "Vectors".

## 6. Pertanyaan terbuka
- Tidak ada; pilihan statistik jatuh ke Matches (jumlah pengenalan yang benar-benar cocok).


---

## 2026-12-07T10:35:54Z — PLAN — dialog konfirmasi reusable & relokasi aksi hapus

# PLAN — dialog konfirmasi reusable & relokasi aksi hapus

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Tombol delete di card person duplikatif; aksi hapus seharusnya berada di baris tabel.
- Semua aksi hapus (person, model, origin, API key) masih memakai `window.confirm` bawaan browser, tidak konsisten dengan UI.
- `.agents/rules/workflow.md` terlalu sempit namanya dan tidak punya diagram alur.

## 2. Tujuan
- Satu dialog konfirmasi reusable untuk semua aksi hapus, dipakai wajib.
- Aksi hapus pindah ke baris datatable; card person bersih.
- Workflow pindah ke `.agents/workflows/development.md` + diagram mermaid.

## 3. Perubahan
- `web/public/templates/components/confirm-dialog.html` (baru): `<dialog id="dlg-confirm">` + judul/teks/tombol.
- `web/public/templates/layouts/app.html`: render dialog sekali per halaman.
- `internal/api/handlers.go`: `confirmForm()` membangun form `data-confirm-title`/`data-confirm-text`; dipakai dataset, origin, training, API key, dan vektor.
- `internal/api/handlers.go` + `internal/store/store.go` + `internal/api/api.go`: hapus satu vektor (`POST /dataset/{id}/vectors/{vectorID}/delete`).
- `web/src/legacy.js`: handler submit → `showModal()`, fallback `window.confirm` kalau `<dialog>` tidak didukung.
- `web/src/app.css`: gaya dialog + backdrop, light & dark.
- `window/public/templates/views/app/person.html`: tombol delete dihapus.
- `.agents/workflows/development.md`: rename + mermaid; `AGENTS.md` menunjuk ke sana.
- Test: `TestDeleteVector`, `TestDeleteVectorDash`, `TestDeleteActionsUseConfirmDialog`, E2E alur dialog.

## 4. Fase
- [x] Komponen dialog reusable + render di layout
- [x] Semua aksi hapus memakai dialog (dataset, vektor, model, origin, API key)
- [x] Tombol delete card person dihapus, aksi pindah ke datatable vektor
- [x] Workflow pindah ke `.agents/workflows/development.md` + mermaid
- [x] `make test`, `./test.sh` 9/9, `make e2e` hijau
- [x] Arsip PLAN + commit

## 5. Risiko
- Hapus vektor mengubah data referensi; person dengan <5 vektor membuat training gagal sampai vektor ditambah.
- `<dialog>` butuh browser modern; fallback `window.confirm` menjaga kompatibilitas.

## 6. Pertanyaan terbuka
- Tidak ada.


---

## 2026-12-07T12:14:02Z — PLAN — refresh JSON, animasi GSAP, dialog center, route vektor

# PLAN — refresh JSON, animasi GSAP, dialog center, route vektor

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Tombol refresh datatable mengirim ulang seluruh halaman (HTML), padahal hanya isi tabel yang berubah.
- Sidebar collapse/expand dan pergantian tema light/dark berganti mendadak ("flash bang"), tanpa transisi.
- Dialog konfirmasi tampil di pojok kiri atas, bukan center; tombol "Hapus" tidak merah saat hover.
- URL halaman tambah vektor masih `/dataset/{id}/vectors/new`, tidak konsisten dengan gaya route lain.

## 2. Tujuan
- Refresh tabel lewat JSON (CSR): server kirim data, klien render ulang tabel.
- Sidebar dan tema bertransisi halus; hormati `prefers-reduced-motion`.
- Dialog center dan tombol destructive merah saat hover di semua tempat.
- Route menjadi `/dataset/{id}/new-vector`.

## 3. Perubahan
- `internal/api/handlers.go`: `wantsDTJSON`, `writeDTJSON` (+`dtJSON`/`dtPageJSON`), cabang `?format=json` di lima halaman datatable.
- `web/src/legacy.js`: `refreshDatatable` fetch JSON → `renderDatatable` (baris, footer total, pager) → `htmx.process`; tombol refresh berputar saat memuat.
- `web/src/ui.js` (baru): GSAP sidebar collapse/expand + transisi tema lewat overlay `.theme-veil`.
- `web/src/main.js`: inisialisasi ui.js, animasi masuk halaman, animasi baris setelah refresh.
- `web/src/app.css`: `.theme-veil`, `will-change` sidebar, `button.danger:hover` merah, `.dlg` center (`margin:auto;position:fixed;inset:0`), spinner tombol refresh.
- `web/package.json` + `deno.lock`: tambah `gsap@3.13.0`.
- Route: `GET/POST /dataset/{id}/new-vector` + semua referensi (AddURL, redirect error).
- E2E: selector ikon (`aria-label`), cek route `/new-vector`.

## 4. Fase
- [x] Refresh datatable via JSON (`?format=json`)
- [x] Sidebar collapse/expand + tema dengan GSAP (smooth, reduced-motion aman)
- [x] Dialog center + tombol hapus merah saat hover
- [x] Route `/new-vector`
- [x] Test Go + Vitest + E2E hijau, `./test.sh` 9/9
- [x] Arsip PLAN + commit

## 5. Risiko
- Refresh JSON merender HTML aksi dari server; `htmx.process()` wajib dipanggil agar tombol tetap berfungsi.
- GSAP menambah ~74 KB (gzip) ke bundle; masih tanpa CDN dan tanpa request eksternal.
- Rename route memutus bookmark lama `/vectors/new` (halaman internal, dampak kecil).

## 6. Pertanyaan terbuka
- Tidak ada.


---

## 2026-12-07T12:30:39Z — PLAN — toast reusable untuk pesan form

# PLAN — toast reusable untuk pesan form

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Pesan sukses ("Settings saved") dan error form tampil sebagai kotak/paragraf di dalam halaman, mendorong tata letak dan mudah terlewat.
- Gaya pesan berbeda-beda per halaman (`.flash`, `<p class="error">`).

## 2. Tujuan
- Satu komponen toast reusable untuk semua pesan sukses/error form.
- Sukses hilang otomatis; error bertahan sampai ditutup; bisa ditutup manual.

## 3. Perubahan
- `web/public/templates/components/toast.html` (baru): stack `#toast-stack` + varian `toast-ok` / `toast-error`.
- `web/public/templates/layouts/app.html`: render komponen toast sekali per halaman, hapus `div.flash`.
- `internal/api/handlers.go`: `render()` memetakan `Error` → `ToastError`; registrasi template toast.
- `web/public/templates/views/app/*.html`: hapus `<p class="error">` inline (setting, dataset-new, dataset-edit, vector-new, playground).
- `web/src/ui.js`: `initToasts()` (animasi GSAP masuk, auto-dismiss 5s untuk sukses, tombol tutup) + `toast()` untuk dipanggil dari JS.
- `web/src/main.js`: inisialisasi toast.
- `web/src/app.css`: gaya toast light + dark, responsif di layar kecil.
- Test: `TestFlashAndErrorBecomeToast`; E2E memeriksa toast sukses muncul lalu hilang dan toast error muncul.

## 4. Fase
- [x] Komponen toast + render di layout
- [x] Sukses & error form jadi toast (semua halaman)
- [x] Animasi + auto-dismiss + tombol tutup (reduced-motion aman)
- [x] Test Go + E2E hijau, `./test.sh` 9/9
- [x] Arsip PLAN + commit

## 5. Risiko
- Toast fixed di kanan atas bisa menutupi kontrol topbar (chip model sudah dihapus); lebar dibatasi 360px dan tidak menangkap klik di luar dirinya.
- Pesan error yang butuh konteks panjang tetap terbaca karena tidak auto-dismiss.

## 6. Pertanyaan terbuka
- Tidak ada.


---
> Diperbarui 2026-12-08T01:15:14Z (diselaraskan dengan PLAN terbaru): ganti "- Toast fixed di kanan atas bisa menutupi chip model;" → "- Toast fixed di kanan atas bisa menutupi kontrol topbar (chip model sudah dihapus);"

## 2026-12-07T12:43:32Z — PLAN — animasi hover button & focus input

# PLAN — animasi hover button & focus input

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Button dan input berganti warna mendadak saat hover/focus; terasa kaku dibanding bagian lain yang sudah beranimasi (sidebar, toast, tema).

## 2. Tujuan
- Semua button punya transisi hover/active yang halus (warna, shadow, angkat 1px).
- Semua input punya transisi border/shadow saat hover dan focus, konsisten light & dark.
- `prefers-reduced-motion` tetap dihormati.

## 3. Perubahan
- `web/src/app.css`:
  - `button`: transisi `background-color/border-color/color/box-shadow/transform` 160ms; hover angkat 1px + shadow; active kembali turun.
  - `button.primary:hover`: shadow aksen; `button.danger:hover`: merah (sudah ada, ditambah transisi).
  - `input`: transisi border/shadow/background 160ms; hover border lebih gelap (kecuali sedang focus); focus border aksen + ring.
  - `html.dark input…:focus-visible`: border aksen terang + ring, menimpa aturan dark dasar.
  - `.dt-icon`, `.dt-icon-btn`, `.dt-page`, `.pill`, `.dt-size`: transisi + efek hover seragam.

## 4. Fase
- [x] Transisi hover/active semua button (termasuk ikon datatable)
- [x] Transisi hover/focus semua input (light + dark)
- [x] Cek visual light & dark, `make test`, `make e2e`, `./test.sh` hijau
- [x] Arsip PLAN + commit

## 5. Risiko
- `transform` pada button bisa memicu pergeseran 1px; dibatasi dan dimatikan saat reduced-motion tidak berpengaruh karena hanya transisi visual.
- Selector focus input diperketat agar hover tidak menimpa state focus saat keyboard.

## 6. Pertanyaan terbuka
- Tidak ada.


---

## 2026-12-07T18:02:31Z — PLAN — API key: copy, switch PATCH, prefix+suffix backend

# PLAN — API key: copy, switch PATCH, prefix+suffix backend

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Key baru ditampilkan mentah sebagai hex 64 karakter tanpa affordance menyalin.
- Datatable API keys punya tombol add padahal form create sudah ada di atasnya.
- Status key hanya bisa di-revoke permanen; tidak ada cara menonaktifkan sementara lalu mengaktifkan lagi.
- Kolom hanya menampilkan prefix; tidak ada suffix untuk membedakan key yang prefix-nya mirip.

## 2. Tujuan
- Key baru tampil dengan tombol salin (klik → clipboard, label berubah "Tersalin").
- Tombol add dihapus dari datatable API keys (komponen tetap mendukung kalau dipakai halaman lain).
- Switch aktif/non-aktif di kolom Action memakai `PATCH /api-keys/{id}`.
- Prefix (8 char) dan suffix (4 char terakhir) dipotong di backend; key penuh tidak pernah dikirim ke UI setelah pembuatan.

## 3. Perubahan
- `internal/auth`: `KeyParts()` + `NewAPIKey()` mengembalikan prefix & suffix.
- `internal/store`: kolom `suffix` (schemaVersion 2 + `ALTER TABLE` idempoten), `InsertAPIKey(name, prefix, suffix, hash)`, `SetAPIKeyActive()`, scan suffix di list/find, `BootstrapKey` ikut suffix.
- `internal/api/handlers.go`: `apiKeySwitch()`, `toggleAPIKey()` (PATCH → JSON), kolom Suffix, hapus `AddURL` untuk `/api-keys`.
- `internal/api/api.go`: route `PATCH /api-keys/{id}`, guard same-origin untuk PATCH, CORS allow PATCH.
- `cmd/sawangfr/main.go`: bootstrap memakai `auth.KeyParts`.
- `web/public/templates/views/app/apikeys.html`: key baru jadi tombol copy + label Salin.
- `web/src/legacy.js`: handler copy (clipboard + fallback execCommand) dan submit switch via fetch PATCH dengan toast.
- `web/src/app.css`: gaya `.key-copy`, `.key-copy-state`, `.switch` light + dark.
- Test: `TestAPIKeyListShowsOnlyPrefixSuffix`, `TestToggleAPIKey`, update `TestAPIKey`, `TestKeyPartsShort`, penyesuaian test dialog/refresh.

## 4. Fase
- [x] Prefix + suffix dipotong di backend (kolom DB + migrasi)
- [x] Key baru bisa diklik untuk copy
- [x] Hapus tombol add di datatable API keys
- [x] Switch aktif/non-aktif via PATCH
- [x] Test Go + E2E hijau, `./test.sh` 9/9
- [x] Arsip PLAN + commit

## 5. Risiko
- Migrasi kolom suffix berjalan di DB lama (ALTER TABLE); data lama mendapat suffix kosong sampai key dibuat ulang.
- Switch memakai `revoked_at` sebagai status: menonaktifkan sama dengan revoke sementara, bukan menghapus baris.
- Key plaintext tetap dikirim sekali saat pembuatan (tidak bisa dihindari agar user bisa menyalin).

## 6. Pertanyaan terbuka
- Tidak ada.


---

## 2026-12-07T18:07:15Z — PLAN — API key: switch dan delete berdampingan

# PLAN — API key: switch dan delete berdampingan

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Saat mengubah kolom Action menjadi switch aktif/non-aktif, tombol delete dihapus. Itu keliru: switch (nonaktifkan sementara) dan delete (hapus permanen) adalah dua aksi berbeda.

## 2. Tujuan
- Kolom Action memuat switch **dan** tombol delete: delete = hapus baris (`DELETE`), switch = `revoked_at` (bisa dinyalakan lagi).
- Delete benar-benar menghapus baris key (bukan sekadar revoke), memakai dialog konfirmasi reusable.

## 3. Perubahan
- `internal/store/store.go`: `DeleteAPIKey(id)` menghapus baris; `ErrNotFound` kalau tidak ada. `RevokeAPIKey` dihapus karena tidak terpakai.
- `internal/api/handlers.go`: kolom Action = `apiKeySwitch(...)` + `confirmForm("/api-keys/{id}/delete", ...)`; handler `deleteAPIKey` menggantikan `revokeAPIKey`.
- `internal/api/api.go`: route `POST /api-keys/{id}/delete` (dari `/revoke`).
- Test: `TestDeleteAPIKey` (store), pengecekan di `TestAPIKeyListShowsOnlyPrefixSuffix` bahwa switch dan delete sama-sama ada, E2E memeriksa keduanya.

## 4. Fase
- [x] Delete permanen di store + route + handler
- [x] Switch dan delete tampil berdampingan di kolom Action
- [x] Test Go + E2E hijau, `./test.sh` 9/9
- [x] Arsip PLAN + commit

## 5. Risiko
- Delete tidak bisa dibatalkan; dialog menyebutkan akibatnya (integrasi akan 401).
- Key yang dihapus hilang dari daftar; pemiliknya harus membuat key baru.

## 6. Pertanyaan terbuka
- Tidak ada.
> Diperbarui 2026-12-08T01:15:14Z (diselaraskan dengan PLAN terbaru): ganti "- Kolom Action memuat keduanya: switch dan tombol delete." → "- Kolom Action memuat switch **dan** tombol delete: delete = hapus baris (`DELETE`), switch = `revoked_at` (bisa dinyalakan lagi)."


---

## 2026-12-08T01:15:14Z — PLAN — Training berbasis review + tab Kamera di form person

# PLAN — Training berbasis review + tab Kamera di form person

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks

**Kondisi sekarang**
- Menu **Training** (`/training`) = "Train new head": tombol Train + tabel `Model versions` (v0/v1/v2, status, progress, accuracy, active). Model = head classifier softmax (`internal/train`, **pure Go — bukan tfgo**) yang dilatih ulang dari snapshot `vectors`, disimpan `head.json`, lalu dipakai `matchFace()` sebagai override bila confidence ≥ 0.6.
- Menu **Playground** (`/playground`) = upload foto → `DetectAll` → `matchFace` per wajah → hasil berupa teks + foto person + **datatable** `Box / Match / Distance / Status`. Kotak wajah hanya teks, tidak digambar.
- Foto upload playground **tidak disimpan**; hanya `identify_log`.
- Form tambah person (`/dataset/new`) hanya `<input type="file" multiple>`; tanpa opsi kamera.
- Tabel: `persons`, `vectors`, `models`, `api_keys`, `identify_log`, `settings`.
- Chip "model v0" di topbar, stat "Model accuracy" + jumlah model di dashboard, semuanya berasal dari tabel `models`.

**Masalah**
- Train head tidak menghasilkan nilai nyata (accuracy v0 = 0.000, v1/v2 = 1.000) dan memaksa user memahami istilah model/versi. Yang dibutuhkan: memperbaiki kualitas vektor lewat keputusan manusia atas hasil identifikasi nyata.
- Hasil identifikasi tidak pernah disimpan beserta fotonya → tidak ada bahan training.
- Menambah person hanya dari file; banyak kasus nyata justru "orangnya di depan kamera sekarang".

## 2. Tujuan (sesuai keputusan)

1. **Menu tetap bernama "Training"**, tapi isinya berubah menjadi **training berbasis review** (kartu gaya Tinder: kiri foto + tombol, kanan person). Tidak ada lagi "Train new head", versi model, atau accuracy.
2. **Yang masuk antrean training hanya `MATCH` dengan `distance != 0`.** UNKNOWN, dan MATCH `distance == 0`, tidak masuk.
3. Tekan **Ya** → vektor wajah di-insert ke person itu **lalu file foto dihapus dan baris `identify_reviews` dihapus**. Tekan **Tidak** → tidak menambah vektor; file + baris juga dibuang.
4. **Urutan pengambilan data: random** (bukan FIFO), supaya review tidak monoton.
5. **Hapus total train head & tabel `models`**: package `internal/train`, `head.json`, override head di `matchFace`, tabel `models` (DB), route/API terkait, chip "model v0", stat accuracy/jumlah model di dashboard, kolom `model_id` di `identify_log`, `dto.ModelVersion`.
   - Catatan jujur: **tfgo tidak ada di repo ini** (tidak pernah jadi dependency); trainer lama pure Go. Yang di-uninstall adalah paket Go `internal/train` di atas.
   - File **dlib** di `storage/models/*.dat` (mmod detector, shape predictor, resnet) **tetap** — itu dibutuhkan `go-face`, bukan tabel `models`.
6. **Playground** dua sisi (kiri upload + kotak tergambar, kanan foto person), tanpa datatable.
7. **Form tambah person** punya tab **File / Kamera** (default File); tab Kamera + tombol "Ambil" menghasilkan foto yang disimpan seperti dataset lain (foto pertama = `persons.photo`).
8. Keputusan lain: cukup **reject** tanpa alasan; kamera 1280×720 JPEG 0.92; komponen kamera juga dipakai di Playground & form tambah vektor.
9. Review menggantung dipangkas otomatis setelah **14 hari** (file + baris), dan jumlah antrean ditampilkan di header kartu.
10. **Rapikan UI (berlaku global, bukan cuma halaman baru):**
    - Chip "model v0" di kanan atas topbar **dihapus** (sudah pasti, karena tabel `models` hilang).
    - Tombol ikon di topbar (tema) **simetris**: ikon benar-benar di tengah kotak, kotak persegi sama sisi, baik light maupun dark.
    - **Semua** input upload file memakai satu komponen reusable dengan tab **File / Kamera** (form person, form vektor, playground).
    - Label pemisah sidebar `MAIN / ACCESS / SYSTEM` **dihapus**.
    - Tombol **Logout** merah saat hover (bukan hanya teks merah).
    - Semua tombol sidebar punya animasi hover (geser halus + latar + ikon beraksen), konsisten dengan animasi tombol lain yang sudah ada.

## 3. Perubahan (rencana teknis)

### 3.1 Skema
schemaVersion → 3.

```sql
CREATE TABLE identify_reviews (
  id TEXT PRIMARY KEY,
  person_id TEXT NOT NULL REFERENCES persons(id) ON DELETE CASCADE,  -- selalu MATCH
  distance REAL NOT NULL CHECK (distance > 0),
  photo_path TEXT NOT NULL,
  box_json TEXT NOT NULL,
  embedding BLOB NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX identify_reviews_created ON identify_reviews(created_at);

-- hapus jejak model
DROP INDEX IF EXISTS models_one_active;
DROP TABLE IF EXISTS models;
ALTER TABLE identify_logs tanpa kolom model_id;
```

Migrasi v2→v3 dijalankan dalam satu transaksi; kalau `DROP COLUMN` tidak didukung versi SQLite tertentu, fallback: buat tabel `identify_log_new` tanpa `model_id`, salin, rename (didokumentasikan di kode).

**ERD setelah perubahan (skema v3):**

```mermaid
erDiagram
    persons ||--o{ vectors : "punya referensi"
    persons ||--o{ identify_reviews : "kandidat match"
    persons ||--o{ identify_log : "hasil identify"

    persons {
        TEXT id PK
        TEXT name UK "UNIQUE COLLATE NOCASE"
        TEXT photo "path /storage/photos"
        DATETIME created_at
    }
    vectors {
        TEXT id PK
        TEXT person_id FK "ON DELETE CASCADE"
        BLOB embedding "128 float32"
        DATETIME created_at
    }
    identify_reviews {
        TEXT id PK
        TEXT person_id FK "NOT NULL, hanya MATCH"
        REAL distance "CHECK distance > 0"
        TEXT photo_path "storage/photos/tmp"
        TEXT box_json "x,y,w,h wajah"
        BLOB embedding "dipakai saat Ya"
        DATETIME created_at
    }
    identify_log {
        INTEGER id PK
        TEXT person_id FK "nullable"
        REAL distance
        TEXT status "MATCH / UNKNOWN"
        TEXT source "api / playground"
        TEXT request_id
        DATETIME created_at
    }
    api_keys {
        TEXT id PK
        TEXT name
        TEXT prefix
        TEXT suffix
        TEXT hash UK
        DATETIME created_at
        DATETIME last_used_at
        DATETIME revoked_at "NULL = aktif"
    }
    settings {
        TEXT key PK
        TEXT value
        DATETIME updated_at
    }
```

Catatan ERD: tabel **`models` dihapus** dan kolom **`identify_log.model_id` dihapus**, jadi relasi `models` yang lama tidak ada lagi. `api_keys` dan `settings` berdiri sendiri (tanpa relasi).

Store:
- `CreateReview(personID, distance, photoPath, boxJSON, embedding) (id, error)`
- `RandomPendingReview() (Review, error)` — pakai `ORDER BY RANDOM() LIMIT 1`
- `CountReviews() (int, error)`
- `ConsumeReview(id, approve bool) (photoPath, embedding, personID string, err error)` — transaksi: kalau approve `INSERT INTO vectors`, lalu **DELETE baris review**; kembalikan `photoPath` untuk dihapus handler.
- `PruneReviews(olderThan time.Duration)` — buang review menggantung (file + baris).

### 3.2 Menyimpan kandidat review
- Di `identifyFaces` (`POST /api/v1/identify/faces`) dan `playgroundSubmit`: ambil wajah dengan `status == "MATCH" && distance > 0` (pilih distance terkecil bila lebih dari satu), simpan **JPEG normalisasi** (`face.DecodeBytes`) ke `storage/photos/tmp/<uuid>.jpg`, lalu `CreateReview`.
- Maksimal **1 review per request**; wajah lain tetap hanya masuk `identify_log`.
- UNKNOWN dan MATCH `distance == 0` → tidak menyimpan apa pun (tetap `identify_log`).

### 3.3 Halaman Training (`/training`)
- Tetap `/training` (bookmark lama aman), isi baru:
  - `GET /training` → satu kartu review random + counter "N menunggu" + tombol refresh (CSR `?format=json`).
  - **Kiri**: foto review (`/training/photo/{id}`, handler ber-sesi) + overlay kotak (persen dari `box_json` & ukuran gambar) + badge distance. Di bawah: **Ya** (`button.primary`, ikon check) dan **Tidak** (`button.danger`, ikon x), sejajar, ≥44px.
  - **Kanan**: foto person `/media/{person_id}`, nama, distance, waktu masuk, tombol "Buka person".
  - Empty state: "Tidak ada hasil identifikasi yang cocok untuk dilatih."
- `POST /training/review/{id}` body `decision=approve|reject` → `ConsumeReview` → hapus file foto → `302 /training` (htmx swap `#page`) + toast ("Vektor ditambahkan" / "Ditolak").
- Kalau person sudah dihapus, baris review ikut terhapus (`ON DELETE CASCADE`) sehingga kartu tidak menunjuk orang hilang.

### 3.4 Playground
- Datatable hasil dihapus; pakai partial kartu yang sama.
- Kiri: foto upload dengan kotak tergambar (`box`, `width`, `height` dari response). Kanan: foto person + nama + distance + status.
- Foto upload disimpan sekali ke `storage/photos/tmp/<uuid>.jpg` dan dipakai ulang sebagai `photo_path` review (tidak duplikasi). Cleanup TTL 1 jam untuk foto playground yang tidak menjadi review.
- Tombol Ya/Tidak **tidak** ada di Playground; keputusan hanya di `/training`.
- Upload bisa dari File **atau** Kamera (komponen yang sama, §3.5).

### 3.5 Komponen tab File / Kamera
- `web/public/templates/components/photo-input.html` (reusable):
  - `role="tablist"`: **File** (default, `aria-selected="true"`) | **Kamera**.
  - Panel File: `<input type="file" name="image" accept="image/png,image/jpeg" multiple required>` + thumbnail.
  - Panel Kamera: `<video autoplay playsinline muted>` + tombol **Ambil** + thumbnail hasil + hapus per foto + pesan error (izin ditolak / tanpa kamera / bukan secure context).
  - Jepretan: `<canvas>` 1280×720 → `toBlob("image/jpeg", 0.92)` → `DataTransfer` → `input.files`. **Backend tidak berubah** (multipart sama; foto pertama tetap `persons.photo`).
- Dipakai di: `/dataset/new`, `/dataset/{id}/new-vector`, `/playground`.
- `getUserMedia` hanya saat tab Kamera aktif; `track.stop()` saat pindah tab/unmount.

### 3.6 Menghapus model & train head
- Hapus: `internal/train/` (+ test), `Server.head`, `headMu`, `currentHead()`, `reloadHead()`, override head di `matchFace()`.
- Hapus route/UI: `POST /training/train`, `GET /training/status/{id}`, `POST /training/model/{id}/activate`, `POST /training/model/{id}/delete`, halaman "Train new head" & tabel Model versions.
- Hapus API: `/api/v1/train`, `/api/v1/models`, `/api/v1/model/{id}`, `/api/v1/model/{id}/activate`, `DELETE /api/v1/model/{id}` + handler/DTO-nya (`dto.Model`, `dto.Train`).
- Store: hapus `SeedV0`, `ActiveModel`, `GetModel`, `ListModels`, `NextVersion`, `CreateTrainingModel`, `SetProgress`, `FinishTraining`, `FailTraining`, `FailTrainingOnBoot`, `ActivateModel`, `SoftDeleteModel`, `ErrActiveModel`, field `Models` di stats.
- `identify_log.model_id` dihapus; `InsertIdentifyLog` tanpa parameter model; `metrics`/log tidak lagi menyebut model.
- Web: chip "model {{.ActiveModel}}" di topbar dihapus; dashboard: stat "Model accuracy" dan jumlah model dihapus; `dto.Identify.ModelVersion` & `dto.FacesResponse.ModelVersion` dihapus.
- `cmd/sawangfr/main.go`: `SeedV0()` dihapus; mode `trainer`/`bin/trainer` (kalau ada di usage/Makefile/AGENTS) dihapus.
- Docs: `AGENTS.md` (tabel mode, arsitektur `internal/train`, model versioning), `README.md` (bagian Training → Review-based training, backup `storage/models` tetap untuk file dlib).

### 3.7 Rapikan UI global
- **Topbar**: hapus `<span class="chip">model {{.ActiveModel}}</span>` dari `layouts/app.html`; `base()` tidak lagi memanggil `ActiveModel()` dan tidak mengisi `ActiveModel` (field dihapus dari `pageData`); semua referensi `{{.ActiveModel}}` di template (topbar + dashboard) dibuang.
- **Tombol ikon simetris**: `.theme-toggle` dan `.sidebar-toggle` memakai `display:grid;place-items:center;` dengan `padding:0`, ukuran tetap 40×40, `line-height:0`, dan `svg{display:block;margin:auto}`. Penyebab ikon tampak meleset: `button` global punya `padding:0 14px` yang ikut terhitung pada tombol ikon — disetel ulang lewat selektor khusus.
- **Nav sidebar tanpa label grup**: hapus tiga `<span class="nav-label">` (MAIN/ACCESS/SYSTEM) beserta aturannya di CSS (`body.sidebar-collapsed .nav-label`, `@media` `.nav-label`, `html.dark .nav-label`). Jarak antar grup diganti `margin-top` pada item pertama tiap grup agar pemisahan tetap terasa tanpa label.
- **Hover animasi semua tombol sidebar**: `.nav-item` mendapat `transition: background-color .16s ease, color .16s ease, transform .16s ease, box-shadow .16s ease`; hover → `translateX(2px)` + latar + ikon jadi `var(--accent)`; active tetap seperti sekarang; `prefers-reduced-motion` mematikan transform.
- **Logout merah saat hover**: `.logout:hover{background:rgba(224,82,82,.12);color:var(--danger);border-color:transparent}` dan varian dark; tombol submit logout saat ini tidak punya hover sama sekali.
- **Komponen upload berkamera (§3.5)** dipakai di 3 tempat; tambahkan tab bar yang sama persis di semua, tanpa duplikasi HTML.

### 3.8 Test
- Store: `TestCreateAndConsumeReview` (approve menambah tepat 1 vektor + baris review hilang), `TestRejectReview` (tidak menambah vektor + baris hilang), `TestReviewRequiresPositiveDistance` (distance 0 ditolak/CHECK), `TestRandomPendingReview` (beberapa baris → terpilih salah satu), `TestPruneReviews`.
- Handler: `GET /training` memuat kartu + tombol Ya/Tidak dan **tidak** memuat tabel Model versions; `POST /training/review/{id}` approve/reject → 302 dan efeknya; file foto terhapus; `GET /training/photo/{id}` butuh sesi.
- Playground: respons memuat `photo_url`, `box`, `width/height`; **tidak** memuat `dt-table`.
- Hapus model: `GET /api/v1/models` → 404, `POST /api/v1/train` → 404; chip model tidak ada di HTML; dashboard tanpa "Model accuracy".
- Form person: tab File/Kamera ada di HTML; Vitest untuk helper `blobToFile`/`setInputFiles` (tanpa kamera nyata).
- UI global: HTML tidak memuat `.nav-label` dan tidak memuat `chip` model; `.theme-toggle` 40×40 dengan `padding:0` & svg terpusat (dicek via Playwright `boundingBox` + beda `clientWidth/offsetWidth`).
- E2E: playground (2 sisi + kotak, tanpa tabel) → `/training` tekan **Ya** → vektor person +1 & file terhapus; **Tidak** → vektor tetap; hover nav & logout berubah warna; semua bebas error konsol.

## 4. Fase
- [x] F1 — Skema v3 (`identify_reviews`, drop `models`, drop `identify_log.model_id`) + store review + test
- [x] F2 — Simpan kandidat review dari `identifyFaces` & `playgroundSubmit` (MATCH, distance>0, 1/request) + test
- [x] F3 — Halaman `/training` baru: kartu 2 sisi, Ya/Tidak, overlay kotak, empty state, CSR refresh + test handler
- [x] F4 — Playground baru: 2 sisi + overlay, hapus datatable, cleanup TTL foto tmp
- [x] F5 — Komponen tab File/Kamera di `/dataset/new`, `/new-vector`, `/playground` + unit test
- [x] F6 — Hapus train head + tabel `models` + API/DTO/store/UI/dashboard yang bergantung padanya + test 404
- [x] F7 — Dokumentasi (`AGENTS.md`, `README.md`, `DESIGN.md` bila perlu)
- [x] F8 — Rapikan UI global: hapus chip model, tombol ikon simetris, hapus label grup sidebar, hover animasi semua tombol sidebar, logout merah saat hover (+ test)
- [x] F9 — Loop Engineering: `make test`, `./test.sh` 9/9, `make e2e`, screenshot 1280 & 390 light+dark
- [x] F10 — Arsip PLAN + commit

**Alur fase:**

```mermaid
flowchart TD
    F1["F1 — Skema v3 + store review"] --> F2["F2 — Simpan kandidat dari identify"]
    F2 --> F3["F3 — Halaman /training (kartu Ya/Tidak)"]
    F1 --> F6["F6 — Hapus train head + tabel models"]
    F2 --> F4["F4 — Playground 2 sisi + overlay kotak"]
    F4 --> F5["F5 — Komponen tab File/Kamera"]
    F3 --> F7["F7 — Dokumentasi"]
    F5 --> F7
    F6 --> F7
    F7 --> F8["F8 — Rapikan UI global"]
    F8 --> F9["F9 — Loop Engineering"]
    F9 --> F10["F10 — Arsip PLAN + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6,F7,F8,F9,F10 todo
```

## 5. Risiko
1. **Menghapus tabel `models` tidak bisa dibatalkan**; data versi model lama hilang. Baseline `v0` memang tidak lagi bermakna karena tidak ada override head.
2. **`identify_log.model_id` hilang** → query statistik yang menyebut model harus dibersihkan (dashboard, metrics); dicek satu per satu.
3. **Migrasi `DROP COLUMN`** butuh SQLite ≥ 3.35 (modernc.org/sqlite 1.45 sudah mendukung); fallback tabel-baru disiapkan.
4. **Review menggantung** menumpuk di disk → prune > 14 hari saat boot + counter terlihat.
5. **Random order** membuat review yang sama bisa muncul lagi sebelum diputuskan; tidak masalah karena idempoten setelah diputuskan (baris dihapus).
6. **Kamera** butuh secure context (https/localhost); di HTTP LAN fitur mati — UI menjelaskan, bukan gagal diam-diam.
7. **Foto person dari jepretan kamera**: resolusi 1280×720 cukup untuk deteksi; kalau wajah terlalu kecil, backend menolak dengan pesan "exactly one face is required" (perilaku lama).
8. **Privasi**: foto review di `storage/` (gitignored) dan dihapus setelah keputusan; didokumentasikan di README.
9. **Hapus label grup sidebar** mengurangi pemisahan visual; dikompensasi jarak `margin-top` pada item pertama tiap grup, jadi tetap jelas tanpa teks MAIN/ACCESS/SYSTEM.
10. **Tombol ikon simetris** bergantung pada reset `padding` khusus; kalau nanti ada ikon baru tanpa class khusus, masalah padding bisa muncul lagi — makanya aturannya ditulis di `DESIGN.md`.

## 6. Pertanyaan terbuka
Tidak ada; semua pertanyaan sudah dijawab dan keputusannya tercatat di Tujuan (§2) serta bagian teknis.

## 7. Hasil eksekusi (catatan jujur)
- Skema v3 jalan: `identify_reviews` dibuat, `models` di-DROP, `identify_log.model_id` di-DROP (fallback rebuild tabel kalau SQLite tanpa DROP COLUMN). DB lama ikut termigrasi.
- Review hanya dibuat untuk `MATCH` dengan `distance > 0`, maksimal 1 per request (distance terkecil). Foto identik menghasilkan `distance 0.000` → **tidak** masuk antrian (terbukti saat uji: pakai `uji/maudy-ayunda-2.jpg` yang identik dengan dataset → 0.000, tidak tersimpan; `maudy-ayunda-3.jpg` → 0.311, tersimpan).
- Tombol **Ya** menambah tepat satu vektor (terukur 29 → 30 di uji E2E manual), lalu baris review **dan** file foto dihapus. **Tidak** tidak menambah vektor, file + baris tetap dibuang.
- Urutan antrian `ORDER BY RANDOM()`.
- Playground: kotak wajah digambar dengan overlay persen di atas foto upload; datatable dihapus. Foto upload disimpan di `storage/photos/tmp/` dan dipakai ulang sebagai foto review (tidak duplikat).
- Komponen upload `photo-input` (tab File/Kamera) dipakai di `/dataset/new`, `/dataset/{id}/new-vector`, `/playground`; jepretan kamera masuk ke `input.files` lewat `DataTransfer` sehingga backend tidak berubah.
- Train head + `internal/train` + seluruh API/tabel model dihapus; chip "model v0", stat "Model accuracy", dan jumlah model hilang dari UI. Dashboard sekarang menampilkan "Menunggu training" (jumlah antrean review, dari query).
- UI global: label MAIN/ACCESS/SYSTEM dihapus (jarak grup lewat `.nav-group-start`), tombol ikon topbar disetel `padding:0;line-height:0` + svg terpusat, hover nav beranimasi, logout merah saat hover.
- Verifikasi: `make test` hijau (41 paket, 7 test Vitest), `golangci-lint` 0 issue, `./test.sh` 9/9, `make e2e` hijau, screenshot 1280/390 light+dark dicek.

## 8. Perubahan WALKTHROUGHS
- [API key: switch dan delete berdampingan] ganti "- Kolom Action memuat keduanya: switch dan tombol delete." → "- Kolom Action memuat switch **dan** tombol delete: delete = hapus baris (`DELETE`), switch = `revoked_at` (bisa dinyalakan lagi)."
- [toast reusable untuk pesan form] ganti "- Toast fixed di kanan atas bisa menutupi chip model;" → "- Toast fixed di kanan atas bisa menutupi kontrol topbar (chip model sudah dihapus);"
- [sawang-face-recognition] tandai "CREATE TABLE models (" sebagai dihapus
- [sawang-face-recognition] tandai "CREATE UNIQUE INDEX models_one_active" sebagai dihapus
- [sawang-face-recognition] ganti "| Embed model `models/` + ekstraksi `storage/models/_embedded` | selesai |" → "| Embed model `models/` + ekstraksi `storage/models/_embedded` (file dlib, bukan tabel `models`) | selesai |"


---
> Diperbarui 2026-12-08T06:37:29Z (diselaraskan dengan PLAN terbaru): ganti "identify_log DROP COLUMN model_id" → "identify_logs tanpa kolom model_id"

## 2026-12-08T01:26:15Z — PLAN — sejajarkan ikon & teks tombol foto

# PLAN — sejajarkan ikon & teks tombol foto

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Tombol tab File/Kamera dan tombol Ambil/Ulangi pada komponen upload menampilkan ikon di atas teks (menumpuk), bukan sejajar.

## 2. Tujuan
- Ikon dan label pada tab File/Kamera serta tombol Ambil/Ulangi sejajar horizontal, terpusat vertikal.

## 3. Perubahan
- `web/src/app.css`: `.photo-tab` dan `.photo-actions button` jadi `inline-flex; align-items:center; gap`; `svg{display:block}` (svg adalah elemen block secara default sehingga mendorong label ke bawah); tinggi tombol aksi disamakan 38px.

## 4. Fase
- [x] CSS sejajar (tab + tombol aksi)
- [x] Verifikasi: `svgCenter == btnCenter` (332 vs 332), screenshot komponen
- [x] Gerbang: `make test`, `./test.sh` 9/9, `make e2e`
- [x] Arsip PLAN + commit

**Alur fase:**

```mermaid
flowchart LR
    A["Ubah CSS .photo-tab/.photo-actions"] --> B["make web + make build"]
    B --> C["Ukur pusat ikon vs tombol"]
    C --> D{"Sejajar?"}
    D -- tidak --> A
    D -- ya --> E["make test + test.sh + e2e"]
    E --> F["Arsip + commit"]
```

## 5. Risiko
- `svg{display:block}` bisa memengaruhi ikon lain bila selektor terlalu luas; dibatasi ke `.photo-*`.

## 6. Pertanyaan terbuka
Tidak ada; semua pertanyaan sudah dijawab.

## 7. Hasil eksekusi
- Terukur: `ALIGN={"svgCenter":332,"btnCenter":332}` pada tab Kamera; tombol aksi 38px dengan ikon 16px.
- `make test` hijau (7 Vitest), `./test.sh` 9/9, `make e2e` hijau.

## 8. Perubahan WALKTHROUGHS
- Tidak ada perubahan.


---

## 2026-12-08T01:51:22Z — PLAN — fix 404 di dalam app (template toast tidak ikut di-parse)

# PLAN — fix 404 di dalam app (template toast tidak ikut di-parse)

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Kondisi sekarang: membuka `/dataset/{id}/new-vector` langsung (reload/bookmark) menampilkan `html/template:app.html:14:11: no such template "toast"`, sedangkan membuka `/dashboard` dulu lalu navigasi htmx berjalan normal.
- Masalah: `notFound()` (dan jalur error di dalam app) mem-parse `layouts/app.html` tanpa menyertakan komponen `toast.html`, padahal layout memanggil `{{template "toast" .}}`. Jalur htmx tidak terpengaruh karena hanya mem-parse fragmen. Penyebab lain: `files[3:]` mengasumsikan urutan slice, jadi rawan saat komponen ditambah.

## 2. Tujuan
- Halaman 404 di dalam app dirender utuh (sidebar, topbar, toast) tanpa error template.
- Ada test yang menutup semua halaman agar regresi template ketahuan lebih awal.

## 3. Perubahan (rencana teknis)
- `internal/api/handlers.go`: `notFound()` memuat `confirm-dialog.html`, `toast.html`, `page-header.html`; cabang htmx memakai daftar eksplisit (bukan `files[3:]`).
- `internal/api/api_test.go`: `TestAllPagesRenderFullLayout` mengiterasi semua halaman app + 404, gagal bila ada `no such template`, status ≥500, atau layout tidak utuh.

<!-- Kalau menyentuh skema database: tulis query SQL dulu, lalu diagram Mermaid di bawahnya.
     Contoh:
```sql
CREATE TABLE contoh (id TEXT PRIMARY KEY);
```

**ERD setelah perubahan:**

```mermaid
erDiagram
    persons ||--o{ contoh : "relasi"
    contoh {
        TEXT id PK
    }
```
-->

## 4. Fase
- [x] F1 — notFound() memuat confirm-dialog + toast + page-header
- [x] F2 — test TestAllPagesRenderFullLayout (semua halaman + 404)
- [x] F3 — verifikasi: test terbukti gagal sebelum fix, `make test`, `./test.sh` 9/9, `make e2e` hijau

**Alur fase:**

```mermaid
flowchart TD
    F1["F1 — ..."] --> F2["F2 — ..."]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2 todo
```

## 5. Risiko
- Menambah komponen baru di layout tanpa mendaftarkannya di setiap `ParseFS` akan memunculkan bug yang sama; test di atas menangkapnya.

## 6. Pertanyaan terbuka
Tidak ada; semua pertanyaan sudah dijawab.

## 7. Perubahan WALKTHROUGHS
- Tidak ada perubahan.

## 7. Hasil eksekusi
- Sebelum fix, `TestAllPagesRenderFullLayout` gagal dengan pesan yang sama seperti laporan: `no such template "toast"`. Setelah fix, lulus.
- `go test ./...` 42 paket hijau, golangci-lint 0 issue, `./test.sh` 9/9, `make e2e` hijau.


---

## 2026-12-08T06:37:29Z — PLAN — htmx via Vite, banner startup, CI release satu runner, ERD jujur

# PLAN — htmx via Vite, banner startup, CI release satu runner, ERD jujur

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- **htmx** di-vendor ke `web/public/htmx.min.js` (di-copy `deno task vendor`) lalu dimuat `<script src="/static/htmx.min.js" defer>`. Aset di luar bundle Vite: tanpa hash/cache-busting, harus di-copy manual tiap build.
- **Startup** hanya mencetak `sawangfr listening on :PORT`. Produk yang dijual butuh branding di terminal.
- **Distribusi**: belum ada CI/CD. **Fakta penting**: `internal/face` memakai `go-face` yang **wajib cgo** (dlib), jadi `CGO_ENABLED=0 go build` gagal. Untuk **Windows dari runner Linux** dibutuhkan cross-compiler (`x86_64-w64-mingw32-gcc/g++`) **plus** dlib hasil build mingw — keduanya dipasang di runner yang sama. Ini bukan "cukup `GOOS=windows`", tapi tetap bisa satu runner (lihat §3.3).
- **Dokumentasi skema**: ERD sebelumnya tidak jujur (tipe/constraint tidak sesuai SQL, panjang kolom dikarang).
- **Judul halaman** masih memakai slug repo: `Login · sawang-face-recognition` (juga di layout, 404, 500, dan kicker login). Untuk produk yang dijual, nama tampil harus "Sawang Face Recognition".
- **Tipe kolom** di skema masih `TEXT` semua, padahal isinya UUID/string berukuran tertentu. Untuk kejelasan kontrak, kolom `id` dan semua foreign key jadi `VARCHAR(36)` (UUIDv7), dan kolom teks pendek jadi `VARCHAR` sesuai isinya.
- **Audit API**: `identify_log` hanya menyimpan distance/status/source. Tidak ada jejak request/response JSON, tidak tahu review mana yang lahir dari request itu, dan tidak tahu API key mana yang dipakai.
- **Antrean training** saat ini hanya menerima MATCH `distance > 0`. Namun **UNKNOWN pun bernilai**: wajah di foto yang tidak cocok tetap bisa dipakai menambah referensi orang yang sama (atau sebagai bahan review). Aturan baru: **semua foto yang mengandung minimal satu wajah masuk antrean**, apa pun status match-nya; foto tanpa wajah tidak pernah masuk.
- Satu orang yang di-identify berulang dalam hitungan detik akan membanjiri antrean dengan wajah yang sama → perlu pembatas per person: hanya boleh masuk antrean kalau **jarak waktu sejak insert review terakhir ≥ 1 menit**, diingat di tabel `persons`.

- **Docker guard ganda**: `Dockerfile` menyetel `ENV IS_DOCKER=true` **dan** `-X main.dockerBuild=true`. Dua sumber kebenaran ini membuat seseorang bisa menimpa env (`docker run -e IS_DOCKER=false`) dan meloloskan mode CLI di container. Cukup `dockerBuild` dari ldflags.
- **Log request** mencetak `req=108.4 KB res=10.1 KB` (ada spasi antara angka dan unit). Lebih rapat dibaca tanpa spasi.

## 2. Tujuan (sesuai jawaban)
1. htmx diimpor **versi penuh** di `web/src/main.js` (`import "htmx.org"`); hapus `public/htmx.min.js`, script tag, dan task `vendor`.
2. Banner startup: **ASCII art `banner.txt` apa adanya**, polos; warna opt-in `BANNER_COLOR=1`; matikan `NO_BANNER=1`; dilewati bila non-TTY atau terminal < 100 kolom.
3. GitHub Actions: **satu runner linux/amd64** menghasilkan **dua** binary (linux + windows) via mingw+dlib, lalu **satu release** berisi semua file.
4. Release notes terkelompok per Conventional Commit + tanggal + artefak + **kontributor**.
5. Versi dari **tag git `vX.Y.Z`** (semver ketat, tanpa prerelease).
6. ERD wajib Mermaid dengan tipe jujur.
7. **Judul halaman** memakai nama produk **"Sawang Face Recognition"** di seluruh app.
8. **Antrean training menerima semua foto berwajah** (MATCH & UNKNOWN) **kecuali distance 0**, throttle per person ≥ 1 menit (`last_insert_review_at`).
9. **Skema: tipe kolom jujur** — `id` & semua FK → `VARCHAR(36)`; kolom teks pendek → `VARCHAR`.
10. **Audit request API** — `identify_logs` + `request`/`response` (TEXT JSON apa adanya), `review_id`, `api_key_id` (NULL untuk sesi dashboard).
11. **ID selalu UUIDv7** untuk kolom `VARCHAR(36)`; `identify_logs.id` tetap `INTEGER AUTOINCREMENT`.
12. **Hapus `IS_DOCKER`** — guard container hanya dari build flag `main.dockerBuild` (ldflags); **`healthcheck` tetap diizinkan** di container, hanya `vector`/`learn`/`test` yang ditolak.
13. **Format log tanpa spasi**: `req=108.4KB res=10.1KB` (basis 1024).
14. **Retensi otomatis cronjob harian 04:00 (TZ `Asia/Jakarta` di compose)**: `identify_logs` > 30 hari (`log_retention_days`) dan foto review menggantung > 14 hari (`PruneReviews`).

## 3. Perubahan (rencana teknis)

### 3.1 htmx versi penuh via Vite
- `web/src/main.js`: `import "htmx.org";` (versi penuh, bukan ESM minimal) **sebelum** `./legacy.js`.
- `web/public/templates/layouts/app.html`: hapus `<script src="/static/htmx.min.js" defer></script>`.
- Hapus `web/public/htmx.min.js`; hapus script `vendor` di `web/package.json`; `Makefile` `web:` → `cd web && deno install && deno task build`.
- Uji: `grep -r "htmx.min.js"` = 0; tidak ada request `/static/htmx.min.js` di Network; navigasi sidebar, search datatable, submit form tetap jalan; E2E hijau.

### 3.2 Banner startup
- `cmd/sawangfr/banner.go` + `banner_test.go`:
  - `printBanner(w io.Writer, info BannerInfo)`; **ASCII art** default (lihat desain §3.2.1), polos tanpa warna.
  - Isi baris info di bawah art: nama produk, versi, commit, tanggal build, Go version, OS/arch, port, path storage, URL dashboard, URL health.
  - Warna: default **mati**. Aktif hanya bila `BANNER_COLOR=1` **dan** `w` TTY **dan** `NO_COLOR` tidak diset.
  - Mati total bila `NO_BANNER=1`, atau argumen CLI bukan `serve` (mis. `healthcheck`, `vector`, `learn`, `test`).

#### 3.2.1 Desain ASCII art (final, dari `banner.txt`)

ASCII art **persis seperti `banner.txt`** di root repo (46 baris, lebar maks 90 kolom, 100% ASCII). Tidak diubah, tidak diringkas:

```
.-=*++*=+#++*+*++=:
                                                     :#@**-=              .=*=-:
                                                  -*+*        ...-=----==...   :---
         .%#**####**=                          :*#=:        =-:::        :::==   ==-:
       ***          :++*..                   #++   =.:  ::--                  --:  ===
      @=  . .           :=++               *#:      :- -:.                        :  :+
     @-  .+.=*=  -          #:           =*-   :+:   .=.                            . :+
    +*     ++-  -            %++        +- *+.   : :-:                              .  :=
    @*  :+*    :      =       *#=     *%.    *   -:+          -===*=::=-=--            -:-
    @     *++. -:    :::        #:   +% :--     -=+       ::--.    --::  .=+.:          .=
    @*  -+:     +:    :-=.       =- *@ . :-**  -=       =:-.          :==   +=:         -+
    #@     =+-  +=      :---:   ---%@% +===   *#+      *.                ::-- =-         =
    :@    #:     =-.      =-=*-++  +#.*: ::*# -+      +-                    :+ -=        +
     @@.         -=.:      ::-*=. -%-+*+=+++.=-      :+=                     .+=*        =
     *@@=   +=+.#+ +=:      :=+=  %= *+:    +#.      -=+:                     .++        +
      +%  %+:--+  :.+==:    ::*= .@-:= +*++ .*        ==-:                     =*        +
       =#== ++: =*-. +++=:::+++= #@-.-**=:  #        :+=+:                     -+        +
        =%@.  =*+ -:+  ----==+=.+ +  =  =*=  =     : :++.           ..:::..:   -+       +.
         -%%  .-:+. :+ .  -=+:.+  *@-.*+-.:: .    --=+-+:       :-=-===:::    .+#      +.
          --%+-+*=-=+ ++. =-=.+=  *@:=+++-==     =--+==:      .=:             *+*     :+
            :*%-=+:. =*  :== =+:  .%%*=:#=+*   .===+-.-       =               +%.     =-
               ##=  =. : :== +.  . :#%%%%-** =:=--+                          .%      +:
                =**:+  +=== +.   #   .%##%@==-==-*          -                @:     =:
                  #@#**=+:  =-         #. ====     =-   ++=-         -@@@- -#      +:
                 *#=#*# ..-  .  + +     ::..       =-    =+-         ##-.#+:      %:
                +%+       %  :.: =   # : -+*++++---+=-=--:--==     :: ##         *-
               +@@*%*    =+  --= *   == =:.           =-    --=. --.   #***+*#+=-
 =--===.    --*%@*. .++*. +  === +::  :-*.             +-..   .:=.  ..
@+==+*++####*+-  +*++  *: ##  -%* *%%--+:              @.:++::-.+%%+::
%+++*--          ::*#   .=+-  =%+ =-:--.=++*-: .   :=+* *+  ::.:+-=
     ===*+#*---==:  -:     =+*#*:         .==+-:==== :*#=     :+
                     ::-:..=-.@:      :-:.    .-+#*+-: +    .--
                      =---:=-@-         ::-**++*::       ::-:
                      : :--  +*****=:-          %+:   .=-:
                       =.    *+       +.         +++=-=
                        .:.   =* +.=- :*          ...
                          :=+: +*++:=-::
                             +: @:--      .=
                               +*       :-- : ::.       :
                                @+-         =::++       --
                                # +-+  =::=      :-: .*:-:
                                :%. .          :-:  :-=:-.
                                 :%       .-=--:   =-: :
                                  .%.  =--- -  ::  .+=
                                   .@=- :   -=::+. +
                                    .@--=+-:+    +*.
```

Catatan teknis:
- Lebar 90 kolom → muat di terminal ≥ 100 kolom. Kalau `w` bukan TTY atau lebar terminal < 90, banner **dilewati** (fallback ke satu baris `listening on :PORT`) supaya tidak berantakan.
- Art dibaca dari **`go:embed banner.txt`** (file tetap di root repo) supaya mudah diganti tanpa menyentuh kode Go.
- Hanya ASCII, aman di `cmd.exe`; warna opsional (`BANNER_COLOR=1`).

Setelah art, baris info:

```
  Sawang Face Recognition  v1.2.3
  commit 3ea2845 · built 2026-12-08 · go1.26.0 · linux/amd64
  dashboard http://127.0.0.1:5050  ·  health http://127.0.0.1:5050/api/v1/health
  storage ./storage
```

Build lokal tanpa ldflags: `dev (+5 commits, dirty)` — persis seperti keputusan #6.
- ldflags: `-X main.version=... -X main.commit=... -X main.buildDate=...`, fallback `debug.ReadBuildInfo()` → `dev`.
- Log `listening on :PORT` tetap dicetak (setelah banner) untuk smoke test.

### 3.3 GitHub Actions — satu runner linux/amd64, output Linux + Windows

Jawaban atas pertanyaanmu: **bisa, tapi tidak gratis**. Go bisa cross-compile `GOOS=windows`, namun karena `internal/face` memakai cgo, runner juga butuh **cross-compiler mingw** + **dlib hasil build mingw**. Semua dipasang di runner `ubuntu-latest` yang sama, jadi tetap **satu runner** (bukan dua job terpisah per OS).

Trigger: push tag `vX.Y.Z` (semver ketat) dan `workflow_dispatch` dengan input `tag`.

Langkah di runner `ubuntu-latest`:

```bash
# 1) target linux/amd64 — native cgo
sudo apt-get install -y libdlib-dev libjpeg62-turbo-dev libopenblas-dev
CGO_ENABLED=1 go build -o dist/sawangfr-linux-amd64 ./cmd/sawangfr

# 2) target windows/amd64 — cgo cross-compile
sudo apt-get install -y mingw-w64            # x86_64-w64-mingw32-gcc / g++
# dlib untuk mingw dibangun sekali di CI lalu di-cache (~5-10 menit pertama):
#   cmake + make install ke /opt/dlib-mingw, libjpeg-turbo juga
export CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++
export CGO_ENABLED=1 GOOS=windows GOARCH=amd64
export CGO_CFLAGS="-I/opt/dlib-mingw/include" CGO_CXXFLAGS="$CGO_CFLAGS"
export CGO_LDFLAGS="-L/opt/dlib-mingw/lib"
go build -o dist/sawangfr-windows-amd64.exe ./cmd/sawangfr
```

- Cache dlib-mingw (`actions/cache` di `/opt/dlib-mingw`) supaya build berikutnya cepat.
- Kalau langkah mingw gagal, workflow **gagal** (tidak diam-diam hanya merilis Linux) — build Windows adalah target wajib.
- Artefak → `actions/upload-artifact`, lalu job **`publish`** (masih runner yang sama) membuat `checksums.txt` gabungan + release notes, dan **satu** `gh release create` berisi: `sawangfr-linux-amd64`, `sawangfr-windows-amd64.exe`, `checksums.txt`.
- 1 tag = 1 release, semua file barengan (sesuai permintaan).
- macOS/arm64 tidak dirilis (di luar keputusan); pengguna macOS build sendiri, didokumentasikan di README.

### 3.4 Docker guard: hanya `main.dockerBuild`
- Hapus `ENV IS_DOCKER=true` dari `Dockerfile`; pertahankan `-ldflags "-X main.dockerBuild=true"`.
- Hapus `IsDocker` dari `internal/config/config.go` (field + `envBool("IS_DOCKER", ...)`).
- `cmd/sawangfr/main.go`: guard jadi

  ```go
  // healthcheck WAJIB tetap boleh: Docker HEALTHCHECK memanggilnya.
  if dockerBuild == "true" && len(args) > 0 && args[0] != "healthcheck" {
      switch args[0] {
      case "vector", "learn", "test":
          return errors.New("test mode disabled in container")
      }
  }
  ```

  Artinya di image Docker: `serve`, `healthcheck`, dan tanpa argumen **selalu** jalan; `vector`/`learn`/`test` **selalu** ditolak — tidak ada env yang bisa menimpanya.
- Hapus `IS_DOCKER` dari `docker-compose.yml`; tambahkan `TZ: "Asia/Jakarta"` di compose (**bukan** di Dockerfile, supaya fleksibel per deployment), `.env.example`, `README.md`, `AGENTS.md` (termasuk "Env hanya IS_DOCKER dan JWT_SECRET" → "Env hanya `JWT_SECRET`").
- Test: `dockerBuild=true` + `vector/learn/test` → exit 1; `dockerBuild=true` + `healthcheck` → **tidak** ditolak guard (dicoba, hasil boleh gagal konek); tanpa flag → CLI boleh (perkuat `cli_test.go`).

### 3.5 Log request tanpa spasi
- `formatBytes(n)` → untuk log pakai `formatBytesCompact(n)` yang mengembalikan `108.4KB`, `16B`, `1.2MB` (tanpa spasi), **basis 1024** (sama dengan UI, nilai faktual). `formatBytes` lama tetap dipakai di tempat lain yang butuh spasi (bila ada).
- Ubah satu pemanggil di middleware `logging`: `req=%s res=%s` → nilai compact.
- Test: `TestFormatBytesCompact` (`16B`, `108.4KB`, `1.2MB`, `0B`).

### 3.6 Release notes terkelompok
`.github/scripts/release_notes.py` (stdlib) + fixture test lokal:
- Ambil commit sejak tag sebelumnya (`git log <prev>..<tag>`), lewati commit merge.
- Kelompokkan per prefix Conventional Commit:
  - `feat` → **✨ Features**, `fix` → **🐛 Fixes**, `refactor` → **♻️ Refactor**, `perf` → **⚡ Performance**, `test` → **🧪 Tests**, `docs` → **📝 Docs**, `style` → **🎨 Style**, `chore` → **🔧 Chores**, `build`/`ci` → **📦 Build & CI**
  - `type(scope)!:` atau footer `BREAKING CHANGE` → **💥 Breaking changes** (menggantikan grup aslinya)
  - Selain itu → **🗂 Lainnya** (tidak ada yang hilang)
- Ekor release notes: ✅ daftar artefak + `checksums.txt` (satu file gabungan), tanggal rilis, perbandingan `prev...tag`, dan **daftar kontributor** (`@username` dari `Co-authored-by` trailer + author commit, dedup, tanpa bot) — repo akan dibuka untuk kontributor luar, jadi kredit wajib.
- Grup kosong tidak ditampilkan. Output dipakai `gh release create --notes-file`.

### 3.7 Judul halaman: "Sawang Face Recognition"
- Ganti semua kemunculan slug di **template**: `layouts/app.html` (`{{.Title}} · Sawang Face Recognition`), `views/auth/login.html` (title + `login-kicker`), `error/404.html`, `error/500.html` (title + kicker).
- Sumber tunggal: konstanta `AppName = "Sawang Face Recognition"` di `internal/api` dipakai untuk variabel template `{{.AppName}}`, supaya tidak ada string tersebar lagi.
- Test: `TestAllPagesRenderFullLayout` ditambah assertion bahwa setiap halaman memuat `<title>... · Sawang Face Recognition</title>` dan **tidak** memuat `sawang-face-recognition` di `<title>`/kicker. Slug repo di `go.mod`, path import, dan nama image Docker **tidak** diubah (itu bukan nama produk tampil).

### 3.8 Antrean training: semua foto berwajah, tanpa distance 0, throttle per person

**Aturan masuk antrean (final):**
1. Foto **harus** mengandung ≥1 wajah. Tanpa wajah → tidak pernah masuk.
2. **Distance 0 tidak pernah masuk** (foto identik dengan data training) — dicek untuk MATCH maupun UNKNOWN, sesuai keputusan #2.
3. MATCH dengan `distance > 0` → review dengan `person_id` terisi.
4. UNKNOWN dengan `distance > 0` → review dengan `person_id` **NULL** (belum diputuskan).
5. Throttle per person: `now - persons.last_insert_review_at >= 1 menit` (setting `review_min_gap_seconds`, default 60). Untuk review `person_id` NULL dipakai throttle global terhadap review NULL terakhir.

**UI halaman Training untuk kandidat UNKNOWN (keputusan #1):**
- Tombol **Ya** dan **Tidak** **disembunyikan**.
- Sisi kanan menampilkan pilihan: **dropdown person** *atau* tombol **+ Person baru**.
- **Satu endpoint** `POST /training/review/{id}` dengan field `decision` + parameter opsional; validasi di handler:
  | `decision` | parameter | efek |
  |---|---|---|
  | `approve` | — | vektor ditambah ke `person_id` review, file + baris dihapus |
  | `reject` | — | tidak menambah vektor, file + baris dihapus |
  | `assign` | `person_id` (wajib, harus ada) | vektor ditambah ke person pilihan, file + baris dihapus |
  | `promote` | `name` (wajib, 1–64 char, unik) | person baru dibuat, foto review **dipindah** jadi foto person, vektor pertama dari embedding |
  - `assign`/`promote` hanya valid untuk review `person_id` NULL (UNKNOWN); `approve` hanya valid untuk review MATCH. Kombinasi salah → 422 dengan pesan jelas.
- Kalau reviewer tidak ingin menyimpan: tombol **Lewati** (kecil, ghost) → `decision=reject` (file + baris dibuang).

**Konsekuensi skema:**
- `identify_reviews.person_id` **NULLABLE**; `CHECK (distance > 0)` tetap (bukan `>= 0`).
- `TryCreateReview` atomik: cek gap → insert review → update `last_insert_review_at` (bila person ada).

**Contoh skenario:**
- 10× identify wajah sama dalam 5 detik → **1** kandidat.
- Playground foto tanpa wajah → tidak ada review, redirect "no face detected".
- Playground foto wajah tak dikenal, distance 0.42 → masuk review (UNKNOWN, `person_id` NULL) → muncul di Training dengan dropdown/+Person baru.
- Foto identik dengan data training (distance 0.000) → **tidak** masuk review, hanya `identify_logs`.

### 3.9 Retensi `identify_logs`: hapus otomatis > 30 hari
- Saat ini `PurgeOldLogs(90)` dipanggil sekali saat boot. Ganti jadi **retensi 30 hari** + **penjadwal harian**.
- Implementasi tanpa dependency baru: satu goroutine di `cmd/sawangfr` (`go scheduler(logsCleanup)`) dengan `time.Ticker` 24 jam, menjalankan `PurgeOldLogs(30 days)` pada **04:00 waktu lokal server** (dihitung sekali, lalu ticker 24 jam). Berhenti saat ctx dibatalkan (shutdown yang sudah ada).
- Setting `log_retention_days` (default **30**) supaya bisa diubah tanpa rebuild; juga dipakai saat boot.
- Job yang sama juga menjalankan **`PruneReviews(14 hari)`** (foto review menggantung): file dihapus dari disk, baris dari DB. Retensi log 30 hari dan retensi review 14 hari, keduanya di cronjob harian 04:00 (bukan hanya saat boot).
- Test: `nextRunAt(now, hour)` (04:00 berikutnya, termasuk pergantian hari) + `PurgeOldLogs` (31 hari terhapus, 29 tetap) + `PruneReviews` (15 hari terhapus, 13 tetap).
- Catatan: upload body tidak disimpan di `identify_logs` (hanya JSON), jadi ukuran tetap terkendali.

### 3.10 Skema setelah perubahan (schemaVersion 4)

Semua tabel ditulis **dengan nama finalnya** (tidak ada `_new`, tidak ada tabel sementara yang bocor ke dokumentasi). Cara migrasi (rebuild) dijelaskan di §3.7.1, tapi **skema hasil akhir = nama tabel di bawah**.

```sql
-- persons
CREATE TABLE persons (
  id                     VARCHAR(36) PRIMARY KEY,                 -- UUIDv7
  name                   VARCHAR(64) NOT NULL UNIQUE COLLATE NOCASE,
  photo                  VARCHAR(255),                            -- NULL, path storage/photos
  created_at             DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_insert_review_at  DATETIME                                 -- NULL = belum pernah
);

-- vectors
CREATE TABLE vectors (
  id         VARCHAR(36) PRIMARY KEY,                             -- UUIDv7
  person_id  VARCHAR(36) NOT NULL REFERENCES persons(id) ON DELETE CASCADE,
  embedding  BLOB NOT NULL,                                       -- 128 x float32 = 512 byte
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- api_keys
CREATE TABLE api_keys (
  id           VARCHAR(36) PRIMARY KEY,                           -- UUIDv7
  name         VARCHAR(64) NOT NULL,
  prefix       VARCHAR(8)  NOT NULL,
  suffix       VARCHAR(4)  NOT NULL DEFAULT '',
  hash         VARCHAR(64) NOT NULL UNIQUE,                       -- sha256 hex
  created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_used_at DATETIME,
  revoked_at   DATETIME                                           -- NULL = aktif
);

-- identify_reviews: person_id NULLABLE (kandidat UNKNOWN belum ditentukan)
CREATE TABLE identify_reviews (
  id         VARCHAR(36) PRIMARY KEY,                             -- UUIDv7
  person_id  VARCHAR(36) REFERENCES persons(id) ON DELETE CASCADE, -- NULL = kandidat UNKNOWN
  distance   REAL NOT NULL CHECK (distance > 0),                   -- distance 0 tidak masuk
  photo_path VARCHAR(255) NOT NULL,
  box_json   VARCHAR(255) NOT NULL,
  embedding  BLOB NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- identify_logs (nama plural; sebelumnya identify_log)
CREATE TABLE identify_logs (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  person_id  VARCHAR(36) REFERENCES persons(id) ON DELETE SET NULL,
  api_key_id VARCHAR(36) REFERENCES api_keys(id) ON DELETE SET NULL,     -- NULL = sesi dashboard
  review_id  VARCHAR(36) REFERENCES identify_reviews(id) ON DELETE SET NULL,
  distance   REAL NOT NULL,
  status     VARCHAR(16) NOT NULL,                                -- MATCH | UNKNOWN
  source     VARCHAR(16) NOT NULL,                                -- api | playground | dashboard
  request_id VARCHAR(64) NOT NULL DEFAULT '',
  request    TEXT,                                                -- JSON apa adanya, tanpa dipangkas
  response   TEXT,                                                -- JSON apa adanya, tanpa dipangkas
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- settings (tidak berubah)
CREATE TABLE settings (
  key        TEXT PRIMARY KEY,
  value      TEXT NOT NULL,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX vectors_person_id        ON vectors(person_id);
CREATE INDEX identify_reviews_created ON identify_reviews(created_at);
CREATE INDEX identify_logs_created    ON identify_logs(created_at);
CREATE INDEX identify_logs_api_key    ON identify_logs(api_key_id);
CREATE INDEX identify_logs_review     ON identify_logs(review_id);
```

**ERD skema v4:**

```mermaid
erDiagram
    persons ||--o{ vectors : "punya referensi"
    persons ||--o{ identify_reviews : "kandidat match"
    persons ||--o{ identify_logs : "hasil identify"
    api_keys ||--o{ identify_logs : "dipakai request"
    identify_reviews ||--o{ identify_logs : "lahir dari request"

    persons {
        VARCHAR36 id PK "UUIDv7"
        VARCHAR64 name UK "NOT NULL, UNIQUE COLLATE NOCASE"
        VARCHAR255 photo "NULL, path storage/photos"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
        DATETIME last_insert_review_at "NULL = belum pernah, throttle 1 menit"
    }
    vectors {
        VARCHAR36 id PK "UUIDv7"
        VARCHAR36 person_id FK "NOT NULL, ON DELETE CASCADE"
        BLOB embedding "NOT NULL, 128 x float32"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
    identify_reviews {
        VARCHAR36 id PK "UUIDv7"
        VARCHAR36 person_id FK "NULL = kandidat UNKNOWN, ON DELETE CASCADE"
        REAL distance "NOT NULL, CHECK (distance > 0)"
        VARCHAR255 photo_path "NOT NULL"
        VARCHAR255 box_json "NOT NULL, JSON x,y,w,h"
        BLOB embedding "NOT NULL"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
    identify_logs {
        INTEGER id PK "AUTOINCREMENT, bukan UUID"
        VARCHAR36 person_id FK "NULL, ON DELETE SET NULL"
        VARCHAR36 api_key_id FK "NULL = sesi dashboard"
        VARCHAR36 review_id FK "NULL = tidak menghasilkan review"
        REAL distance "NOT NULL"
        VARCHAR16 status "NOT NULL, MATCH atau UNKNOWN"
        VARCHAR16 source "NOT NULL, api, playground, dashboard"
        VARCHAR64 request_id "NOT NULL DEFAULT ''"
        TEXT request "NULL, JSON apa adanya"
        TEXT response "NULL, JSON apa adanya"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
    api_keys {
        VARCHAR36 id PK "UUIDv7"
        VARCHAR64 name "NOT NULL"
        VARCHAR8 prefix "NOT NULL"
        VARCHAR4 suffix "NOT NULL DEFAULT ''"
        VARCHAR64 hash UK "NOT NULL, sha256 hex"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
        DATETIME last_used_at "NULL"
        DATETIME revoked_at "NULL = aktif"
    }
    settings {
        TEXT key PK
        TEXT value "NOT NULL"
        DATETIME updated_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
```

Catatan (ditegakkan **di kode**, bukan constraint SQL):
- Semua `id` bertipe `VARCHAR(36)` diisi **UUIDv7** (`uuid.Must(uuid.NewV7())`), kecuali `identify_logs.id` yang `INTEGER AUTOINCREMENT`.
- `vectors.embedding` = 128 × float32 (512 byte); `api_keys.prefix/suffix` = 8/4 karakter pertama/terakhir key; `hash` = sha256 hex.
- `identify_reviews.distance` tetap `> 0`: kandidat UNKNOWN hanya masuk bila distance > 0 (distance 0 = foto identik, tidak pernah masuk).
- `identify_logs.request`/`response` disimpan **apa adanya** (tanpa pemangkasan) sesuai keputusan #1; tetap dibatasi ukuran upload 10 MB di handler.
- `api_key_id` NULL untuk request dashboard/playground (sesi cookie), `review_id` NULL bila request tidak menghasilkan review.

### 3.10.1 Cara migrasi (v3 → v4)
SQLite tidak mendukung `ALTER COLUMN`, jadi implementasi memakai tabel bayangan sementara. **Nama bayangan itu tidak pernah muncul di dokumentasi/skema akhir** — di dokumen ini hanya ada skema final (§3.7) dan urutan langkah:

1. `PRAGMA foreign_keys=OFF`, mulai transaksi.
2. Buat tabel final dengan nama sementara berakhiran `__v4` (mis. `persons__v4`), salin data lama dengan `INSERT ... SELECT`.
3. `DROP TABLE <nama_lama>`, lalu `ALTER TABLE <nama__v4> RENAME TO <nama_final>`.
4. Buat ulang index, `PRAGMA foreign_keys=ON`, `PRAGMA user_version=4`, commit.
5. Gagal di tengah → rollback; `face.db` tidak berubah.

## 4. Fase
- [x] F1 — htmx penuh via `import "htmx.org"`; hapus vendor/public/script tag; E2E navigasi
- [x] F2 — Banner: `go:embed banner.txt`, art persis file itu, `NO_BANNER`/`BANNER_COLOR`, skip non-TTY / < 100 kolom, ldflags versi + test
- [x] F3 — Judul "Sawang Face Recognition" lewat `AppName` + assertion di `TestAllPagesRenderFullLayout`
- [x] F4 — Hapus `IS_DOCKER` (config, Dockerfile, compose→`TZ`), guard hanya `dockerBuild` tetapi `healthcheck` tetap boleh + test
- [x] F5 — Log request compact (`108.4KB`) + `TestFormatBytesCompact`
- [x] F6 — Skema v4 (rename `identify_logs`, VARCHAR(36)+UUIDv7, `last_insert_review_at`, review `person_id` NULLABLE, `distance > 0`, kolom audit, index) + migrasi rebuild + test dari DB v3
- [x] F7 — Audit request: `request`/`response` JSON apa adanya, `api_key_id` (NULL untuk sesi), `review_id`
- [x] F8 — Antrean review: semua foto berwajah kecuali distance 0; UNKNOWN → `person_id` NULL + UI dropdown/+Person baru (Ya/Tidak disembunyikan); satu endpoint `decision=approve|reject|assign|promote`; throttle `last_insert_review_at`
- [x] F9 — Cronjob harian 04:00: `identify_logs` > 30 hari (`log_retention_days`) + `PruneReviews(14 hari)`; setting + `nextRunAt` + test, juga dipakai saat boot
- [x] F10 — `.github/workflows/release.yml` (satu runner ubuntu: linux native + windows via mingw/dlib) + `release_notes.py` (kelompok + kontributor + artefak + checksums)
- [x] F11 — Verifikasi: `make test`, `./test.sh` 9/9, `make e2e`, `make web`, `make build`, banner TTY/non-TTY
- [x] F12 — Arsip PLAN + commit

**Alur fase:**

```mermaid
flowchart TD
    F1["F1 — htmx via Vite"] --> F11["F11 — Verifikasi penuh"]
    F2["F2 — Banner banner.txt"] --> F11
    F3["F3 — Judul produk"] --> F11
    F4["F4 — Hapus IS_DOCKER"] --> F11
    F5["F5 — Log compact"] --> F11
    F6["F6 — Skema v4"] --> F7["F7 — Audit request"]
    F6 --> F8["F8 — Review semua wajah"]
    F8 --> F9["F9 — Retensi log 30 hari"]
    F7 --> F11
    F9 --> F11
    F10["F10 — Workflow + release notes"] --> F11
    F11 --> F12["F12 — Arsip + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6,F7,F8,F9,F10,F11,F12 todo
```

## 5. Risiko
1. **cgo cross-compile Windows**: butuh mingw + dlib mingw. Build pertama lama (kompilasi dlib), cache bisa basi saat versi dlib berubah. Alternatif: 2 job (ubuntu + windows) dengan struktur release sama.
2. **htmx via bundle**: urutan init penting (`htmx` sebelum `legacy.js`); diuji E2E.
3. **Banner** 90 kolom tidak tampil di terminal sempit/CI (sengaja) — dicek di test dengan terminal sempit; workflow menyetel `NO_BANNER=1`.
4. **Semver**: tag non-`vX.Y.Z` ditolak workflow → tidak ada release (disengaja).
5. **Release notes**: commit non-konvensional masuk "Lainnya" agar tidak hilang; merge commit dilewati.
6. **Binary besar** (~60 MB karena dlib) → artefak + checksum.
7. **Hapus `IS_DOCKER`**: tidak ada lagi jalan menimpa guard container lewat env; kalau butuh mode CLI di container, build tanpa ldflags. Didokumentasikan di README.
8. **Migrasi v4 membangun ulang 5 tabel**: data disalin; wajib diuji dari DB v3 berisi data nyata, file foto di disk tidak disentuh. Backup `face.db` sebelum upgrade.
9. **`request`/`response` JSON apa adanya** (tanpa pemangkasan): bisa memuat data pribadi dan memperbesar DB. Dibatasi retensi 30 hari (F9), bukan pemangkasan.
10. **Retensi 30 hari** menghapus audit > 30 hari; setting `log_retention_days` bisa dinaikkan.
11. **Scheduler 04:00** memakai waktu lokal server; container UTC membuatnya bergeser → disarankan `TZ=Asia/Jakarta` di compose.
12. **Throttle 1 menit** bisa melewatkan contoh wajah berbeda (sudut lain) dari orang yang sama; gap bisa diubah lewat `review_min_gap_seconds`.
13. **Review UNKNOWN** (`person_id` NULL) menggantung bila tidak diputuskan → dipangkas `PruneReviews(14 hari)`; throttle global `review_min_gap_seconds` membatasi spam.
14. **`review_id`** NULL bila request tidak menghasilkan review (distance 0 / kena throttle) — dicatat eksplisit, bukan galat.

## 6. Pertanyaan terbuka
Tidak ada; semua pertanyaan sudah dijawab dan keputusannya tercatat di Tujuan (§2) serta bagian teknis.

## 7. Perubahan WALKTHROUGHS
- [PLAN — sawang-face-recognition] ganti "`IS_DOCKER=true` **atau** build flag `dockerBuild`" → "guard container hanya `-X main.dockerBuild=true`; `healthcheck` tetap diizinkan"
- [PLAN — sawang-face-recognition] ganti "`ENV IS_DOCKER=true` **dan** `-ldflags \"-X main.dockerBuild=true\"`" → "hanya `-ldflags \"-X main.dockerBuild=true\"` (tanpa env)"
- [PLAN — sawang-face-recognition] ganti "identify_log (source='api', model_id=aktif, request_id)" → "identify_logs (source='api', request_id, request, response, api_key_id, review_id)"
- [PLAN — Training berbasis review + tab Kamera di form person] ganti "identify_log DROP COLUMN model_id" → "identify_logs tanpa kolom model_id"
- [PLAN — sawang-face-recognition] ganti "identify_log` tumbuh terus" → "identify_logs` tumbuh terus (retensi `log_retention_days`, default 30 hari)"

