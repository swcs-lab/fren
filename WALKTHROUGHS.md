# WALKTHROUGHS

Snapshot **keadaan repo saat ini** (bukan log per tanggal, bukan salinan PLAN). Satu dokumen, titik 1–7.
Direvisi setiap pekerjaan selesai: perbarui **hanya** bagian yang terdampak. Riwayat per tanggal = git
(`git log -p -- WALKTHROUGHS.md`). Kalau dokumen dan kode berbeda, **kode yang benar**.

## 1. Keadaan produk

### 1.1 Ringkasan

| Hal | Kondisi saat ini |
|---|---|
| Nama produk | Sawang Face Recognition (`api.AppName`), dipakai di title, login, 404, 500, banner |
| Binary | `sawangfr` — mode app (`serve`, default), mode test CLI (`vector`, `learn`, `test`), `healthcheck` |
| Pesan brand sidebar | `sawangfr` (mark + teks), link ke `/dashboard` |
| Halaman | `/dashboard`, `/dataset`, `/training`, `/playground` (+ tab **Identify/Stream**), `/evaluate`, `/api-keys`, `/origins`, `/setting` (+ `/login`) |
| Versi di UI | Halaman Setting masih menampilkan versi hardcoded `dev` (`data["Version"]`), sementara banner memakai `buildVersion()` — belum disatukan |
| Bahasa UI | **Seluruh teks UI bahasa Inggris** (tombol, label, empty state, toast, pesan error, 404). Dulu campur: mayoritas Indonesia ("Simpan", "Batal", "Hapus", "Uji foto", "Hasil", "Kandidat UNKNOWN", "Menunggu training", "Latih dari hasil identifikasi"), sisa Inggris di dashboard ("Recognition analytics", "Recent activity", "Match rate", "Total stored vectors"), Setting ("General", tombol "Save"), dan pesan error API/login |
| Tema | Light + dark, transisi GSAP, `prefers-reduced-motion` dihormati |
| Stack FE | Vite + Tailwind + Chart.js + htmx (dibundel) + GSAP, semua di-`go:embed` (`web/dist`) |
| Stack BE | Go 1.25, net/http ServeMux, SQLite pure Go + sqlite-vec, cgo hanya dlib (`go-face`) |
| Test | Go unit/integration (`httptest`), Vitest, Playwright E2E; regresi `./test.sh` 9/9 |

## 2. Arsitektur

### 2.1 Runtime
```mermaid
flowchart LR
  subgraph Client
    BR["Browser<br/>htmx + Chart.js + GSAP"]
    SW["Swagger UI<br/>/swagger/"]
    CLI["CLI test mode<br/>vector · learn · test"]
    API["API client<br/>X-API-Key"]
  end

  subgraph Server["sawangfr (Go; cgo hanya dlib)"]
    MW["middleware:<br/>recoverer → requestID → cors → logging"]
    MUX["http.ServeMux"]
    DASH["dashboard handlers<br/>HTML + htmx fragment"]
    JSONAPI["/api/v1 handlers<br/>JSON + DTO"]
    WS["/ws/dashboard<br/>WebSocket hub"]
    SC["scheduler 04:00<br/>PurgeOldLogs + PruneReviews"]
    FACE["internal/face<br/>go-face/dlib 128-D"]
    STORE["internal/store<br/>SQLite + vec_l2"]
    AUTH["internal/auth<br/>JWT · bcrypt · API key hash"]
  end

  FS[("storage/<br/>database/face.db<br/>photos/ · photos/tmp<br/>models/")]
  EMB[["web/dist<br/>go:embed"]]

  BR --> MW
  SW --> MW
  API --> MW
  CLI --> FACE
  CLI --> STORE
  MW --> MUX
  MUX --> DASH
  MUX --> JSONAPI
  MUX --> WS
  DASH --> EMB
  DASH --> STORE
  JSONAPI --> STORE
  JSONAPI --> FACE
  DASH --> AUTH
  JSONAPI --> AUTH
  WS -.broadcast refresh.-> BR
  STORE --> FS
  FACE --> FS
  SC --> STORE
  SC --> FS
```

| Komponen | Perilaku saat ini |
|---|---|
| Middleware chain | `recoverer(requestID(cors(logging(mux))))` — urutan eksekusi dari luar: recoverer → requestID → cors → logging → handler |
| requestID | UUIDv7 per request, header `X-Request-ID`, disimpan di context, dipakai semua error DTO |
| cors | Allowlist dibangun **sekali saat `Routes()`** dari `settings.allowed_origins` (fallback env `CORS_ORIGINS`); semua `OPTIONS` → 204, termasuk origin yang tidak diizinkan. Tanpa header credentials |
| logging | Skip `/static/`; format `\| 200 GET /path 12ms \| req=1.2KB res=3.4KB` (basis 1024, tanpa spasi) |
| recoverer | Panic → 500 tanpa mematikan server |
| HTTP server | ReadHeader 5s, Read 30s, Write 60s, Idle 60s; shutdown 10s pada SIGINT/SIGTERM |
| Scheduler | Goroutine saat `serve`: retention sekali saat boot, lalu tiap **04:00 lokal** |
| WebSocket | Hub broadcast `{"type":"dashboard:refresh"}`; klien hanya connect saat path `/dashboard`; reconnect 2s; refresh di-debounce 250ms via `htmx.ajax("GET","/dashboard")` |
| Settings cache | `map[string]string` in-memory, diisi saat start, di-update saat `SetSetting` (tanpa restart) |
| Metrics | Counter in-memory + histogram `identify_duration_seconds`, disajikan Prometheus text di `/metrics` |

### 2.2 Lapisan kode & SOLID

```mermaid
flowchart TD
  CMD["cmd/sawangfr<br/>composition root<br/>serve · healthcheck · vector · learn · test"]
  API["internal/api<br/>Routes · middleware · handlers · dto<br/>(API + dashboard)"]
  AUTH["internal/auth<br/>JWT · bcrypt · API key"]
  CFG["internal/config<br/>env bootstrap"]
  STORE["internal/store<br/>SQLite + migrasi v4"]
  FACE["internal/face<br/>go-face (cgo)"]
  MEDIA["internal/media<br/>path foto"]
  DEV["internal/devtrigger<br/>pemicu restart"]
  WEB["web/embed.go<br/>go:embed dist"]
  MODELS["models/<br/>go:embed *.dat"]

  CMD --> API
  CMD --> AUTH
  CMD --> CFG
  CMD --> STORE
  CMD --> FACE
  CMD --> DEV
  API --> AUTH
  API --> STORE
  API --> FACE
  API --> CFG
  API --> WEB
  FACE --> MODELS
  STORE --> MEDIA
```

| Aturan | Kondisi saat ini |
|---|---|
| Composition root | `cmd/sawangfr` — satu-satunya tempat `store.Open`, `face.New`, `api.New` |
| `internal/api` | Adapter HTTP tipis per topik (`server`, `routes`, `middleware`, `respond`, `dataset`, `identify`, `training`, `setting`, `api_keys`, `origins`, `playground`, `evaluate`, `photos`, `stream`, `ivf`); parse, validasi bentuk, DTO, render |
| `internal/domain` | Entity + port (`PersonStore`, `VectorStore`, `ReviewStore`, `LogStore`, `SettingsStore`, `FaceEngine`, `Metrics`); tidak mengimpor `internal/*` lain |
| `internal/usecase` | Orkestrasi inti (`Match`, `CreateReview`, `Audit`, `DecideReview`) lewat port; handler CRUD sederhana masih memanggil port langsung |
| DTO wajib | Response selalu `dto.*`; path filesystem tidak pernah keluar (pakai `photo_url` `/media/{id}`) |
| Cgo | Hanya `internal/face`; package lain pure Go |
| Path state | `storage/` fix relatif cwd (`database/`, `photos/`, `photos/tmp/`, `models/`) |
| Embed | `web/dist` → `web/embed.go`; `models/*.dat` → `models/`; `banner.txt` → `banner/` |
| Guard container | ldflags `-X main.dockerBuild=true`; `vector`/`learn`/`test` ditolak, `healthcheck` diizinkan |
| Aturan repo | `.golangci.yml` tidak diubah, `.air.toml` hanya bila struktur folder berubah |

## 3. Data model & query
```mermaid
erDiagram
    persons ||--o{ vectors : "memiliki"
    persons ||--o{ identify_reviews : "kandidat review"
    persons ||--o{ identify_logs : "logged"
    api_keys ||--o{ identify_logs : "dipakai"
    identify_reviews ||--o{ identify_logs : "melahirkan"

    persons {
        VARCHAR(36) id PK
        VARCHAR(64) name UK
        VARCHAR(255) photo
        DATETIME created_at
        DATETIME last_insert_review_at
    }
    vectors {
        VARCHAR(36) id PK
        VARCHAR(36) person_id FK
        BLOB embedding
        DATETIME created_at
    }
    api_keys {
        VARCHAR(36) id PK
        VARCHAR(64) name
        VARCHAR(8) prefix
        VARCHAR(4) suffix
        VARCHAR(64) hash UK
        DATETIME created_at
        DATETIME last_used_at
        DATETIME revoked_at
    }
    identify_reviews {
        VARCHAR(36) id PK
        VARCHAR(36) person_id FK "NULL = UNKNOWN"
        REAL distance "CHECK > 0"
        VARCHAR(255) photo_path
        VARCHAR(255) box_json
        BLOB embedding
        DATETIME created_at
    }
    identify_logs {
        INTEGER id PK
        VARCHAR(36) person_id FK "kandidat terdekat"
        VARCHAR(36) api_key_id FK "NULL = sesi dashboard"
        VARCHAR(36) review_id FK
        REAL distance
        VARCHAR(16) status "MATCH | UNKNOWN"
        VARCHAR(16) source "api | dashboard | playground"
        VARCHAR(64) request_id
        TEXT request
        TEXT response
        DATETIME created_at
    }
    settings {
        TEXT key PK
        TEXT value
        DATETIME updated_at
    }
```

- FK: `vectors.person_id` ON DELETE CASCADE; `identify_reviews.person_id` CASCADE (NULL untuk UNKNOWN);
  `identify_logs.person_id` SET NULL, `api_key_id` SET NULL, `review_id` SET NULL.
- Index: `vectors_person_id`, `identify_reviews_created`, `identify_logs_created`, `identify_logs_api_key`, `identify_logs_review`.
- `PRAGMA user_version = 4`; `foreign_keys=1`, `journal_mode=WAL`, `busy_timeout=5000`; `SetMaxOpenConns(1)`.
- Tabel `models` **dihapus** (v3) bersama train head; file dlib di `storage/models/*.dat` tetap ada (dipakai `go-face`).
- Batas yang ditegakkan di kode, bukan SQL: `name` ≤ 64 char, `prefix` 8 char, `suffix` 4 char, `hash` = SHA-256 hex 64 char,
  `embedding` = 128 float32 (512 byte), `box_json` `{"x","y","w","h"}`.

Query kunci (semua lewat placeholder, `where` hanya fragmen konstan):

```sql
-- vektor terdekat (identify): jarak Euclidean di SQL
SELECT p.id, p.name, vec_l2(v.embedding, ?) AS d
FROM vectors v JOIN persons p ON p.id = v.person_id
ORDER BY d LIMIT 1;

-- kandidat review: throttle per person (UNKNOWN: throttle global per baris)
SELECT count(*) FROM persons
WHERE id = ? AND (last_insert_review_at IS NULL
  OR last_insert_review_at <= datetime('now', '-60 seconds'));

-- antrean review diambil acak, bukan FIFO
SELECT r.id, COALESCE(r.person_id,''), COALESCE(p.name,''), r.distance,
       r.photo_path, r.box_json, r.embedding, r.created_at
FROM identify_reviews r LEFT JOIN persons p ON p.id = r.person_id
ORDER BY RANDOM() LIMIT 1;

-- daftar person + statistik turunan
SELECT p.id, p.name, COALESCE(p.photo,''), p.created_at,
  (SELECT count(*) FROM vectors v WHERE v.person_id = p.id),
  (SELECT count(*) FROM identify_logs l WHERE l.person_id = p.id AND l.status = 'MATCH')
FROM persons p ORDER BY p.name LIMIT ? OFFSET ?;

-- tren 7 hari & agregat dashboard
SELECT date(created_at) d, count(*) FROM identify_logs
WHERE created_at >= date('now', '-6 days') GROUP BY d;

-- retensi
DELETE FROM identify_logs WHERE created_at < datetime('now', '-30 days');
SELECT id, photo_path FROM identify_reviews WHERE created_at < ?;  -- lalu file dihapus
```

Migrasi: `migrate()` melihat `PRAGMA user_version`; bila tabel `persons` belum ada → `createSchema()` (v4).
Bila ada dan versi < 4 → `migrateLegacy()`: bangun tabel `*__v4`, salin dari v1/v3 (kolom baru NULL/default),
drop tabel lama, rename, buat ulang index — dalam satu transaksi, `foreign_keys=OFF` sementara.

## 4. Alur
```mermaid
flowchart TD
  A["Request masuk"] --> B{"Path"}
  B -- "/api/v1/*" --> C["requireAPIKey<br/>X-API-Key → SHA-256 → find non-revoked"]
  C -- 401 --> C1["dto.Error + request_id"]
  C -- ok --> D["handler API<br/>validasi upload → face → matchFace"]
  B -- "dashboard" --> E["requireSession<br/>cookie dash_token → JWT + pv"]
  E -- "GET tanpa sesi" --> E1["302 /login"]
  E -- "POST/PATCH beda origin" --> E2["403 invalid origin"]
  E -- ok --> F["handler HTML<br/>layout penuh atau fragmen htmx"]
  B -- "/login, /swagger/*, /static/*" --> G["handler publik"]
  D --> H["auditIdentify → identify_logs"]
  D --> I["captureReviews → photos/tmp + identify_reviews"]
  F --> I
  H --> J["notifyDashboard → WS refresh"]
  I --> J
```

```mermaid
sequenceDiagram
  participant B as Browser
  participant S as Server
  participant F as face (dlib)
  participant DB as SQLite

  B->>S: POST /playground (multipart image)
  S->>S: MaxBytesReader 10 MiB, ParseMultipartForm
  S->>S: imageSize (max 40 MP)
  S->>F: DetectAll(jpeg)
  F-->>S: []Detection (box + descriptor 128-D)
  loop per wajah
    S->>DB: Nearest(embedding) via vec_l2
    DB-->>S: person + distance
    S->>S: distance <= threshold(0.45) ? MATCH : UNKNOWN
  end
  S->>DB: TryCreateReview (hanya distance > 0, throttle 60s)
  S->>DB: InsertIdentifyLogEntry (request/response JSON)
  S-->>B: 303 /playground + boxes (x,y,w,h,status,distance)
  S->>B: WS {"type":"dashboard:refresh"} (bila halaman /dashboard)
```

## 5. Identity, MATCH / UNKNOWN
```mermaid
flowchart TD
  A["wajah terdeteksi<br/>descriptor 128 float32"] --> B["EncodeEmbedding"]
  B --> C["store.Nearest → vec_l2"]
  C --> D{"ada vektor?"}
  D -- tidak --> U["status UNKNOWN<br/>match '' / person_id '' / distance 0"]
  D -- ya --> E{"distance <= 0.45?"}
  E -- ya --> M["status MATCH<br/>match = name, person_id = id"]
  E -- tidak --> U2["status UNKNOWN<br/>distance = jarak terdekat<br/>person_id tetap '' (kandidat dicatat di log)"]
```

| Hal | Nilai saat ini |
|---|---|
| Fungsi keputusan | `matchFace()` di `internal/api/api.go` |
| Metrik jarak | `vec_l2` (Euclidean) atas 128 float32 dari resnet dlib |
| Threshold | `settings.match_threshold`, **fallback kode 0.45**; pola `0.1 < t <= 1.0` (form Setting menolak `<= 0.1` dan `> 1.0`); nilai tidak sah di DB jatuh ke 0.45 |
| Efek threshold | `distance <= threshold` → MATCH; selebihnya UNKNOWN |
| `distance 0` | Terjadi bila **belum ada vektor sama sekali** (`Nearest` → ErrNotFound → 0) atau vektor **identik**. Tidak masuk antrean review (`distance > 0` wajib; foto tmp langsung dihapus) |
| Yang dicatat | `identify_logs.person_id` diisi **kandidat terdekat** meski UNKNOWN (untuk statistik validasi), `status` menyimpan hasil keputusan |
| Single face API | `POST /api/v1/identify` memakai `DetectSingle` → 0 atau >1 wajah = **422** |
| Multi face API | `POST /api/v1/identify/faces` memakai `DetectAll`; >20 wajah = **422**, respons memuat `width`/`height` asli + box per wajah |
| Dashboard/Playground | `DetectAll`, tanpa batas 20; respons HTML memuat box + status + distance 3 desimal |
| Batas piksel | 40 MP (`maxPixels`) hanya dicek di `embedUpload` (enroll & tambah gambar); endpoint identify **tidak** mengecek jumlah piksel |
| Urutan respons | Urutan deteksi dlib (kiri→kanan, atas→bawah sesuai detektor), tidak diurutkan ulang |

### 5.1 API
Base path `/api/v1`. Auth API: header `X-API-Key` (SHA-256 dari key dibanding `api_keys.hash`, hanya baris `revoked_at IS NULL`).
Error API selalu `{"error":"...","request_id":"..."}`.

| Method | Path | Auth | Request | Sukses | Error |
|---|---|---|---|---|---|
| GET | `/api/v1/health` (alias `/healthz`) | — | — | 200 `{"status":"ok"}` | — |
| GET | `/api/v1/auth/password-status` | — | — | 200 `{"default_password":bool}` | — |
| GET | `/metrics` | API key | — | 200 text Prometheus | 401 |
| GET | `/api/v1/stream/config` | sesi **atau** API key | — | 200 `{width,height,fps,max_faces}` | 401 |
| GET | `/ws/stream` | sesi **atau** API key (WebSocket) | pesan `offer`/`ice` | `answer`/`ready`/`error`; hasil via data channel `results` | 401, 409 (sesi ganda) |
| GET | `/api/v1/person/{id}` | API key | — | 200 `dto.Person` | 401, 404 |
| PATCH | `/api/v1/person/{id}` | API key | JSON `name` | 200 `dto.Person` | 401, 404, 409, 422 |
| POST | `/api/v1/verify` | API key | multipart `image1`,`image2` | 200 `{match,distance,threshold}` | 400, 401, 422, 429 |
| GET | `/api/v1/person/{id}/distances` | **sesi dashboard saja** | — | 200 `{person_id,threshold,pairs[{a,b,distance}]}` | 302, 404 |
| POST | `/api/v1/persons` | API key | multipart: `name` (1–64), `image` 1..n (1 wajah/foto) | 201 `dto.Person` | 400, 409 (nama duplikat), 422 (bukan gambar/terlalu besar/bukan tepat 1 wajah) |
| GET | `/api/v1/persons` | API key | query `page`, `per_page` (≤100), `q` | 200 `dto.PersonPage{data,page,per_page,total}` | 401, 500 |
| DELETE | `/api/v1/person/{id}` | API key | — | 204 (foto ikut dihapus) | 401, 404 |
| POST | `/api/v1/person/{id}/images` | API key | multipart `image` 1..n | 200 `dto.Person` | 401, 404, 422 |
| POST | `/api/v1/identify` | API key | multipart `image` (tepat 1 wajah) | 200 `dto.Identify{match,person_id,distance,status,request_id}` | 400, 422, 429 (`Retry-After: 60`) |
| POST | `/api/v1/identify/faces` | API key | multipart `image` | 200 `dto.FacesResponse{width,height,faces[{box,match,person_id,distance,status}],request_id}` | 400, 401, 422 (max 20 wajah), 429 |
| GET | `/login` | — | — | 200 HTML | — |
| POST | `/login` | — | form `password` | 303 `/dashboard` + cookie `dash_token` | 200 HTML error (wrong password / too many attempts) |
| POST | `/logout` | session | — | 303 `/login`, cookie dihapus | 302 `/login` bila tanpa sesi |
| GET | `/dashboard` | session | — | 200 HTML (stats, chart, activity) | 302 |
| GET | `/dataset` | session | query `q`, `page`, `format=json` | 200 HTML / JSON datatable | 302 |
| GET/POST | `/dataset/new` | session | form `name` + `image` (+ `camera`) | 303 `/dataset` | 302, toast error |
| GET | `/dataset/{id}` | session | `q`, `page`, `format=json` | 200 HTML/JSON (daftar vektor) | 302, 404 |
| GET/POST | `/dataset/{id}/edit` | session | form `name` | 303 `/dataset` | 302, 404, 409 |
| POST | `/dataset/{id}/delete` | session | — | 303 `/dataset` | 302, 404 |
| POST | `/dataset/{id}/vectors/{vectorID}/delete` | session | — | 303 kembali | 302, 404 |
| GET/POST | `/dataset/{id}/new-vector` | session | form `image` 1..n | 303 kembali | 302, 404, 422 |
| GET | `/training` | session | `format=json` | 200 HTML kartu review / JSON `{pending,review}` | 302 |
| GET | `/` | — | — | 303 `/dashboard` (ada sesi) atau `/login` | — |
| GET | `/training/photo/{id}` | session | — | 200 JPEG | 302, 404 |
| POST | `/training/review/{id}` | session | form `decision` (`approve\|reject\|assign\|promote`), `person_id`, `name` | 303 `/training` | 302, 404, 422 |
| GET/POST | `/playground` | session | form `image` | 200 HTML (box + hasil) / 303 dengan toast | 302 |
| GET | `/playground/photo/{name}` | session | — | 200 JPEG (foto tmp) | 302, 404 |
| GET | `/api-keys` | session | `format=json` | 200 HTML/JSON | 302 |
| POST | `/api-keys` | session | form `name` | 303 (key penuh tampil sekali) | 302 |
| PATCH | `/api-keys/{id}` | session | form `active=true\|false` | 200 JSON `{id,active,status}` (toggle `revoked_at`) | 401, 403, 404 |
| POST | `/api-keys/{id}/delete` | session | — | 303 (hapus baris permanen) | 302, 404 |
| GET | `/origins` | session | `format=json` | 200 HTML/JSON | 302 |
| POST | `/origins` | session | form `origin` | 303 | 302 |
| POST | `/origins/delete` | session | form `origin` | 303 | 302 |
| GET | `/setting` | session | — | 200 HTML | 302 |
| POST | `/setting` | session | `threshold` (0.1, 1.0], `login_limit` 1–100, `identify_limit` 1–1000, `log_retention_days` 1–365, `swagger`, `auto_activate` | 303 `/setting?saved=1` | 302 `?error=threshold\|limit` |
| POST | `/setting/password` | session | `new` (≥8), `confirm` | 303 `/login` (cookie dihapus) | 302 `?error=password` |
| GET | `/media/{id}` | session | — | 200 JPEG person | 302, 404 |
| GET | `/ws/dashboard` | session | WebSocket (`same host` origin) | pesan `{"type":"dashboard:refresh"}` | upgrade gagal |
| GET | `/static/*` | — | — | aset `web/dist` | 404 |
| GET | `/swagger/`, `/swagger/doc.json` | — | — | Swagger UI / spec | 404 bila `swagger_enabled=false` |

Catatan route: `GET /` → 303 `/dashboard` bila ada sesi, selain itu `/login`; path tak dikenal → halaman 404 layout penuh
(pesan Indonesia). Error API memakai `request_id` yang sama dengan header `X-Request-ID`. `POST /logout` (bukan GET).
Switch API key dikirim klien sebagai `PATCH` dengan body form `active=<bool>`; respons JSON memperbarui tombol tanpa reload.

Validasi & batas (kode): upload max **10 MiB** (`MaxBytesReader` + `ParseMultipartForm`); 40 MP hanya di jalur enroll/tambah gambar;
`name` 1–64 char. Paginasi punya **dua semantik**: API `/api/v1/persons` `per_page` bebas ≤ 100 (default `settings.page_size`=20);
halaman dashboard hanya menerima `per_page` ∈ {10,25,50,100} selain itu 10. Rate limit identify
**30/menit per IP** (`identify_rate_limit_per_min`, key `id:<ip>`) dan login **5/menit per IP**
(`login_rate_limit_per_min`, key `login:<ip>`). Identify yang diblokir → **429** + `Retry-After: 60`; login yang diblokir
→ tetap **200** dengan pesan "too many attempts, try again later" (tanpa `Retry-After`).

## 6. Alur fitur

### 6.1 Login & ganti password
```mermaid
sequenceDiagram
  participant U as User
  participant S as Server
  participant DB as settings

  U->>S: GET /login
  S-->>U: login.html (+ DefaultPassword bila hash kosong)
  U->>S: POST /login {password}
  S->>S: rate limit login:<ip> 5/menit
  S->>DB: dashboard_password_hash
  alt hash kosong
    S->>S: bandingkan constant-time dengan "12345678"
  else hash ada
    S->>S: bcrypt.CompareHashAndPassword
  end
  alt gagal
    S-->>U: 200 login.html "wrong password"
  else sukses
    S->>S: IssueJWT(HS256, ttl 24j, claims sub/iat/exp/pv)
    S-->>U: 303 /dashboard + Set-Cookie dash_token
  end
```

| Hal | Nilai saat ini |
|---|---|
| Cookie | nama `dash_token`, `Path=/`, `HttpOnly`, `SameSite=Lax`, `MaxAge=86400` (24 jam), `Secure` hanya bila request HTTPS / `X-Forwarded-Proto: https` dari proxy tepercaya |
| JWT | HS256, secret `JWT_SECRET` (production wajib env; dev pakai konstanta), claims `sub=dashboard`, `iat`, `exp` (+24 jam), `pv` |
| `pv` | 8 char HMAC-SHA256(secret, hash password). Password berubah → `pv` berubah → **semua token lama mati** |
| Password default | `12345678` bila `dashboard_password_hash` kosong; halaman login menandai "DefaultPassword" |
| Ganti password | `POST /setting/password`; butuh sesi + same-origin; **tidak** meminta password lama; `new` ≥ 8 char dan `new == confirm`; bcrypt `DefaultCost` (10); tanpa rate limit; cookie langsung dihapus → 303 `/login`; tidak ada audit log |
| CSRF | Tidak ada token CSRF; proteksi = `SameSite=Lax` + cek `sameOrigin()` (bandingkan host `Origin` dengan `r.Host`) untuk POST/PATCH dashboard → 403 `invalid origin`. **`Origin` kosong diizinkan**, dan `POST /login` berada di luar `requireSession` sehingga tanpa cek origin |
| Rate limit login | 5/menit per IP, dihitung termasuk percobaan gagal; pesan "too many attempts, try again later" |

### 6.2 Navigasi dashboard

```mermaid
flowchart LR
  A["Klik nav sidebar"] --> B["hx-get ke route<br/>hx-target=#page<br/>hx-swap=innerHTML<br/>hx-push-url=true"]
  B --> C["Server: HX-Request=true<br/>render fragmen 'content' saja"]
  C --> D["htmx menukar isi #page"]
  D --> E["htmx:afterSwap → syncSocket<br/>GSAP transisi + active state"]
  E --> F{"Ada flash/toast?"}
  F -- ya --> G["toast dikirim lewat OOB swap"]
  F -- tidak --> H["selesai"]
  I["Buka URL langsung / refresh"] --> J["Tanpa HX-Request<br/>render layout penuh (sidebar, topbar, toast, dialog)"]
  K["Route tidak ada"] --> L["notFound(): layout penuh<br/>+ komponen confirm/toast/page-header"]
```

| Hal | Nilai saat ini |
|---|---|
| Mekanisme | htmx: `hx-get` + `hx-target="#page"` + `hx-swap="innerHTML"` + `hx-push-url="true"` di setiap nav |
| Server | `render()`: bila `HX-Request: true` → parse fragmen (`datatable`, `page-header`, `photo-input`, `toast`, view) dan render `content`; selain itu render `layout` penuh |
| Active state | Template membandingkan `.Menu` (`dashboard`, `dataset`, `training`, `playground`, `api-keys`, `origins`, `setting`) |
| Breadcrumb | `base()` menambahkan `Dashboard` untuk semua menu kecuali dashboard; halaman detail menambah crumb kedua |
| Sidebar | Brand `sawangfr` → Dashboard · Dataset · Training · Playground · **Evaluate** · API Keys · Origins · Settings · Logout; label grup (`MAIN/ACCESS/SYSTEM`) dihapus, jarak grup via `nav-group-start` |
| Topbar | Hanya tombol tema (light/dark); chip model v0 sudah dihapus |
| Kontrol form | Satu set aturan kanonik untuk `input[text|password|search|number|file]`, `input:not([type])`, `select`, `textarea` — base/hover/focus/dark, **wajib longhand** (`background-color` dll). Shorthand `background` pada aturan tema mereset `background-repeat/size` dan membuat panah `select` berulang (bug yang pernah terjadi di `.dt-size`) |
| Select datatable | `select.dt-size`: `width:auto`, `min-width:64px`, panah SVG `no-repeat` + `12px 12px` di base **dan** dark |
| Toast | Dikirim out-of-band (`hx-swap-oob` karena berada di luar `#page`; sukses auto-dismiss, error bertahan |
| Refresh tabel | Tombol refresh → `fetch(url + '?format=json')` → `renderDatatable()`; gagal → fallback `htmx.ajax` fragmen. `dtJSON.page` selalu `0` (field tak diisi) — klien mengabaikannya |
| 404 dalam app | `notFound()` merender layout penuh; `TestAllPagesRenderFullLayout` menjaga regresi template |
| WebSocket | Hanya pada `/dashboard`; pesan `{"type":"dashboard:refresh"}` → debounce 250ms lalu `htmx.ajax("GET","/dashboard")`; reconnect 2s; write deadline 2s per klien; server tidak mengirim data selain broadcast |

### 6.3 Mulai training (review)
```mermaid
flowchart TD
  A["Identify / Playground wajah terdeteksi"] --> B{"distance > 0?"}
  B -- tidak --> Z["tidak masuk antrean"]
  B -- ya --> C{"lolos throttle?"}
  C -- "person: last_insert_review_at < 60s" --> Z
  C -- "UNKNOWN: ada review NULL < 60s" --> Z
  C -- lolos --> D["simpan JPEG ke storage/photos/tmp/<uuid>.jpg<br/>+ INSERT identify_reviews (embedding, box_json)"]
  D --> E["/training: satu review acak<br/>kartu kiri foto, kanan person"]
  E --> F{"Keputusan"}
  F -- approve --> G["INSERT vectors ke person kandidat<br/>DELETE review + hapus file"]
  F -- reject --> H["DELETE review + hapus file"]
  F -- assign --> I["INSERT vectors ke person pilihan (UNKNOWN)<br/>DELETE review + hapus file"]
  F -- promote --> J["pindah foto ke storage/photos/<uuid>.jpg<br/>INSERT persons baru + vector<br/>DELETE review"]
  G --> K["notifyDashboard + 303 /training"]
  H --> K
  I --> K
  J --> K
```

| Hal | Nilai saat ini |
|---|---|
| Kandidat | `captureReviews()`: semua wajah `distance > 0` (MATCH & UNKNOWN), 1 review per wajah per request |
| Lokasi foto | `storage/photos/tmp/<uuidv7>.jpg` (0o600) |
| Throttle | `settings.review_min_gap_seconds` (default **60**); MATCH per person via `persons.last_insert_review_at`, UNKNOWN **global** (maks 1 kandidat UNKNOWN per 60 detik untuk seluruh sistem, bukan per IP) |
| Pemilihan antrean | `ORDER BY RANDOM() LIMIT 1` (`RandomPendingReview`) |
| Queue count | `CountReviews()` → `Pending` di header kartu + stat "Menunggu training" di dashboard |
| Keputusan | `POST /training/review/{id}` `decision=approve\|reject\|assign\|promote` (+ `person_id` untuk assign, `name` untuk promote) |
| Efek DB | approve/assign/promote → `vectors` baru; semua keputusan menghapus baris `identify_reviews`; `promote` membuat `persons` baru + memindahkan file |
| Vektor immutable | Training hanya **menambah** baris `vectors`; tidak pernah mengubah/menghapus vektor lama |
| Retensi | `PruneReviews(14×24h)` saat boot + tiap 04:00; file review > 14 hari dihapus |
| UNKNOWN di UI | Tab **Assign** (default) dan **New** berada di kolom kanan (`aside.review-side`) tepat di bawah baris `distance …`: Assign menampilkan dropdown person, New menampilkan input nama; di bawahnya tombol **Save** + **Decline**. `.review-actions` adalah stack vertikal, bukan baris selebar kartu. Panel MATCH memakai `Yes, add vector` + `Decline`. `decision` hanya dikirim lewat tombol (bukan hidden+tombol, yang membuat `FormValue` salah); Decline memakai `formnovalidate`; atribut `hidden` dipasang JS (`web/src/training.js`) agar tanpa JS kedua field tetap bisa dipakai |

### 6.4 Switch swagger
```mermaid
flowchart LR
  A["GET /swagger/ atau /swagger/doc.json"] --> B{"settings.swagger_enabled"}
  B -- "false" --> C["404 Not Found"]
  B -- "true / belum di-set" --> D["Swagger UI (DocExpansion=list)<br/>spec dari swag.ReadDoc()"]
  E["POST /setting: checkbox swagger=on"] --> F["settings.swagger_enabled = true|false<br/>(cache di-update, tanpa restart)"]
```

| Hal | Nilai saat ini |
|---|---|
| Key | `settings.swagger_enabled` |
| Default | **nyala** (`"" != "false"` → true) |
| Titik baca | `swaggerUI()` dan `swaggerDoc()` di `internal/api/api.go` |
| Saat mati | Kedua route mengembalikan **404** (bukan redirect) |
| Generator | `make swagger` → `swag init -g cmd/sawangfr/main.go -o docs --parseInternal` |
| Skrip doc | `docs/swagger.yaml` & `docs.go` **basi**: masih memuat `/train`, `/models`, `/model/{id}`, `/model/{id}/activate` dan `dto.Model*` yang sudah dihapus (route-nya 404/405, ada test) |
| Anotasi | `@BasePath /api/v1`, security `ApiKeyAuth` header `X-API-Key`; endpoint dashboard tidak didokumentasikan |

### 6.5 Identify banyak wajah
```mermaid
flowchart TD
  A["POST /api/v1/identify/faces"] --> B["rate limit 30/menit per IP"]
  B -- lewat --> C["readUpload (max 10 MiB)"]
  C --> D["imageSize (max 40 MP)"]
  D --> E["DetectAll"]
  E --> F{"jumlah wajah"}
  F -- "0" --> G["200: faces=[] (bukan error)"]
  F -- "1..20" --> H["matchFace per wajah"]
  F -- "> 20" --> I["422 too many faces (max 20)"]
  H --> J["captureReviews + auditIdentify per wajah"]
  J --> K["200 FacesResponse{width,height,faces[],request_id}"]
  L["POST /api/v1/identify (single)"] --> M["DetectSingle"]
  M --> N{"tepat 1 wajah?"}
  N -- tidak --> O["422 exactly one face is required"]
  N -- ya --> P["200 dto.Identify"]
```

| Hal | Nilai saat ini |
|---|---|
| Endpoint multi | `POST /api/v1/identify/faces` |
| Batas wajah | 20 (lebih → 422 `too many faces (max 20)`); 0 wajah → 200 dengan `faces: []` |
| Koordinat box | Piksel gambar asli (`width`/`height` di respons), bukan persen |
| Review per request | Satu kandidat review per wajah, dengan throttle masing-masing |
| Audit | Satu baris `identify_logs` **per wajah** (`source='api'`, `request_id` sama). `api_key_id` **selalu NULL**: `apiKeyIDKey` tidak pernah diisi middleware (bug) |
| Dashboard/Playground | Tidak memakai batas 20; memakai `DetectAll` yang sama. `/playground` **tidak** di-rate-limit dan tidak mengecek 40 MP |

### 6.5a Playground Stream (WebRTC + ffmpeg)

```mermaid
flowchart TD
    A["Playground tab Stream"] --> B["getUserMedia (constraint dari settings)"]
    B --> C["WS /ws/stream: offer"]
    C --> D["pion: answer + ICE (trickle)"]
    D --> E["RTP → SampleBuilder (VP8/H264)"]
    E --> F["VP8 → IVF writer · H264 → annex-B"]
    F --> G["ffmpeg stdin → rawvideo rgb24 stdout"]
    G --> H["frame RGB → JPEG → DetectAll"]
    H --> I["matchFace + max_faces dari settings"]
    I --> J["data channel results → canvas overlay"]
    H --> K["captureReviews (throttle per person 60 dtk)"]
    H --> L["identify_logs 1 baris/sesi (source=stream)"]
```

| Hal | Nilai saat ini |
|---|---|
| Lingkungan | `GET /ws/stream` (WebSocket, grup `/ws/` seperti `/ws/dashboard`), bukan HTTP POST |
| Data channel | **Dibuat klien** (`pc.createDataChannel("results")`); server menerima lewat `OnDataChannel` (m-label aplikasi hanya bisa dinegosiasikan dari offer). Hasil dikirim server di channel itu |
| Tombol | Start tampil saat idle; Stop tersembunyi sampai `starting`/`live` (atribut `hidden`, bukan hanya `disabled`) |
| Status teks | `Requesting camera permission…`, `Stream active`, `Stream stopped`, `Camera unavailable`, `Stream connection lost` |
| Canvas | Ukuran disamakan dengan video sejak metadata siap; overlay digambar walau belum ada payload, dibersihkan saat stop |
| Auth | sesi dashboard (cookie) **atau** `X-API-Key` saat handshake; bukan query string |
| Sesi | maksimum **1** per identitas (sesi/key); permintaan kedua → **409** `stream session already active` |
| Codec | VP8 (dibungkus **IVF** sendiri karena ffmpeg tanpa demuxer raw VP8) dan H264 (annex-B); codec lain → pesan `error` |
| Decode | `pion.SampleBuilder` → pipe ke `ffmpeg -i - -vf scale=W:H -f rawvideo -pix_fmt rgb24` |
| Sampling | `stream_fps` (1–30, default 5); wajah per frame `stream_max_faces` (1–20, default 3) |
| Data channel | `results` berisi `{"w","h","faces":[{box,match,distance,status}]}` |
| Log | 1 baris `identify_logs` per sesi, `status` = wajah pertama, `source='stream'`, `request_id` per sesi |
| Review | lewat `captureReviews` → throttle **per person** `review_min_gap_seconds` (60 dtk), bukan per sesi |
| Idle | 30 detik tanpa pesan → koneksi ditutup |
| Log sesi | `stream: session start id=… auth=… fps=… res=… max_faces=…`, `ffmpeg ready codec=…`, `data channel open`, `frame #N faces=K sent=yes -> STATUS d=…`, `review created person=… distance=…`, `no face yet frames=… packets=…` (maks tiap 5 detik), `session end id=… duration=… packets=… frames=… faces=…` |
| Tanpa kamera / tanpa ffmpeg | pesan `camera unavailable` di UI, `error: ffmpeg not installed on server` di WS |
| Overlay | `<canvas>` 2D di atas `<video>`: hijau MATCH, kuning UNKNOWN; tanpa ringkasan sesi |

### 6.5b Menu Evaluate

| Hal | Nilai saat ini |
|---|---|
| Route | `GET /evaluate` (sesi dashboard), state **hanya di memori** (hilang saat pindah halaman) |
| Data | `GET /api/v1/person/{id}/distances` — `vec_l2` di SQL, pasangan unik `a.id < b.id`, **pasangan jarak 0 dibuang** |
| UI | `Add person` → dropdown → kartu: foto person kiri, line chart kanan, garis putus-putus merah = `match_threshold`, ringkasan `min/max/mean` + jumlah pasangan, tombol `Remove` |
| Kosong | Tanpa person → pesan "Belum ada person" + tautan ke Dataset; person 1 vektor → `pairs: []` |

### 6.6 Konfigurasi
| Env (bootstrap) | Default | Fungsi |
|---|---|---|
| `PORT` | `5000` | Port HTTP app |
| `APP_ENV` | `development` | `production` mewajibkan `JWT_SECRET` dan menolak password default |
| `JWT_SECRET` | konstanta dev | Signing key JWT; wajib env proses di production |
| `API_KEY` | — | Bootstrap API key (hanya bila tabel kosong); tidak disetup di `.env` |
| `MAX_CONCURRENT_IDENTIFY` | `0` | `0` = tanpa batas; >0 menjadi semaphore deteksi (identify/faces/verify) |
| `CORS_ORIGINS` | — | Fallback allowlist origin bila `settings.allowed_origins` kosong |
| `TRUSTED_PROXIES` | — | CIDR/IP proxy; hanya dari sini `X-Forwarded-Proto` dipercaya |
| `NO_BANNER` | — | `1` = tanpa banner |
| `BANNER_COLOR` | — | `1` = warna cyan (dibatalkan `NO_COLOR`) |
| `COLUMNS` | — | Fallback lebar terminal bila `GetSize` gagal |

| Key `settings` | Default | Validasi / efek |
|---|---|---|
| `match_threshold` | `0.45` | 0.1–1.0; batas MATCH |
| `verify_threshold` | `0.45` | 0.1–1.0; ambang `POST /api/v1/verify` |
| `login_rate_limit_per_min` | `5` | 1–100 |
| `identify_rate_limit_per_min` | `30` | 1–1000; juga dipakai `/identify/faces` |
| `log_retention_days` | `30` | 1–365; dibaca **sekali saat boot** → ubah butuh restart |
| `review_min_gap_seconds` | `60` | throttle antrean review |
| `swagger_enabled` | nyala | `false` → 404 |
| `stream_resolution` | `640x480` | hanya `320x240`/`640x480`/`1280x720`; constraint `getUserMedia`, server pakai dimensi nyata |
| `stream_fps` | `5` | 1–30; sampling frame stream |
| `stream_max_faces` | `3` | 1–20 (**batas atas hanya dari sini**) |
| `page_size` | `20` | 10–100 (di luar itu → 20); **tidak ada form di Setting** dan tidak dirender (nilai dihitung tapi tidak dipakai template), hanya bisa lewat DB |
| `allowed_origins` | kosong | menimpa `CORS_ORIGINS`, **tetapi allowlist CORS dibekukan saat `Routes()`** → origin baru/terhapus butuh restart |
| `dashboard_password_hash` | kosong | kosong = password default `12345678` |
| `auto_activate_training` | `true` | disimpan & ditampilkan; tanpa trainer, **tidak berefek** (sisa dari train head) |

`.env` opsional; precedence: env proses > `.env` > default kode. Yang di-commit hanya `.env.example`.

### 6.7 Banner & mode aplikasi
| Perintah | Mode |
|---|---|
| `./sawangfr` / `./sawangfr serve` | App HTTP |
| `./sawangfr healthcheck` | Cek `http://127.0.0.1:$PORT/api/v1/health` (3s timeout) |
| `./sawangfr vector <img>` / `learn <dir>` / `test <dir>` | CLI mode test (pipeline sama dengan app) |
| build `-X main.dockerBuild=true` + `vector`/`learn`/`test` | Ditolak (exit 1); `healthcheck` tetap boleh |

- Banner dicetak hanya untuk mode app, hanya bila stdout TTY **dan** lebar ≥ 100 kolom; isi: art `banner.txt` apa adanya,
  `Sawang Face Recognition <version>`, `commit · built · go · os/arch`, URL dashboard & health, path storage.
- Versi/commit/tanggal dari ldflags (`version`, `commit`, `buildDate`), fallback `debug.ReadBuildInfo()` (`vcs.revision`, `vcs.time`).
- Docker: `-ldflags "-X main.dockerBuild=true"`, entrypoint tanpa argumen, healthcheck `sawangfr healthcheck`,
  volume `./storage:/app/storage`, `TZ=Asia/Jakarta` untuk scheduler 04:00.



### 6.8 Perintah, build & distribusi

| Perintah | Isi |
|---|---|
| `make build` | `CGO_ENABLED=1 go build -o bin/sawangfr ./cmd/sawangfr` (butuh dlib/openblas/libjpeg) |
| `make dev` | `air` foreground (jangan background); `.air.toml` tidak diubah kecuali struktur folder berubah |
| `make trigger` | sentuh file pemicu agar air restart (`.agents/scripts/touch_trigger.sh`) |
| `make lint` | `golangci-lint run ./...` dengan `.golangci.yml` yang ada (jangan diubah) |
| `make test` | gofmt + golangci-lint + `go vet` + `go test` + Vitest (`node node_modules/vitest/vitest.mjs run`) |
| `make check` | `make lint` + `make test` |
| `make web` | `deno install` + `deno task build` → `web/dist` (di-`go:embed`) |
| `make e2e` | Playwright; reset `./storage`, port **5051** (AirPlay macOS memakai 5000) |
| `make swagger` | `swag init -g cmd/sawangfr/main.go -o docs --parseInternal` |
| `make backup` / `make restore` | `bin/sawangfr backup [DIR]` / `restore DIR [--force]` (VACUUM INTO, face.db + photos, tanpa models) |
| `make verify` | `make test` + `make e2e` |
| `./learn.sh` → `./test.sh` | regresi CLI pada `uji/`, baseline **9/9**; jangan ubah `dataset/` atau `uji/` |
| `docker compose up --build` | app di `:5000`, volume `./storage:/app/storage`, `TZ=Asia/Jakarta` |
| `.agents/scripts/archive_plan.sh` | validasi PLAN selesai + reset; snapshot direvisi manual |

- Urutan verifikasi wajib: unit backend → Vitest → E2E. E2E merah = perbaiki, ulangi sampai hijau.
- Jumlah test saat ini: **77 fungsi** Go (api 46, store 14, auth 5, media 2, domain 1, face 1, cli 4, scheduler 1, banner 3) + 2 file Vitest.
- Test yang wajib tetap ada: `TestAllPagesRenderFullLayout` (semua halaman + 404 memakai layout penuh — menangkap regresi template seperti toast tidak ikut di-parse), handler `httptest` (401 tanpa key, 409 nama duplikat, 422 wajah ≠ 1, MATCH/UNKNOWN, JWT kedaluwarsa), migrasi v3→v4 (`migrate_v4_test.go`), `nextRunAt`, `TestFormatBytesCompact`, banner TTY/non-TTY, Vitest pemetaan data chart.
- Tidak boleh: `time.Sleep` untuk menunggu, test yang bergantung jaringan, backend di background (`&`/`nohup`/`setsid`).
- **ffmpeg** wajib untuk fitur Stream: sudah ada di image Docker (`apt-get install ffmpeg`) dan di host dev (`brew install ffmpeg`). Tanpa ffmpeg, tab Stream menampilkan error jelas (bukan crash).
- Distribusi: `.github/workflows/release.yml` — **satu runner ubuntu** menghasilkan binary linux (native) + windows (mingw + dlib), lalu satu release berisi semuanya; `release_notes.py` mengelompokkan per Conventional Commit + tanggal + artefak + checksums + kontributor; versi dari tag `vX.Y.Z` (semver ketat, prerelease ditolak).
- Definition of done: `make build`, `make test`, `./test.sh` 9/9, `make e2e`, `make swagger`, setting di tabel `settings`, UI sesuai `DESIGN.md`, PLAN 100%, commit dengan working tree bersih.

### 6.9 Struktur repo, aset & data contoh

| Path | Isi |
|---|---|
| `cmd/sawangfr/` | composition root: `main.go` (mode switch, banner, guard container), `scheduler.go` (retensi 04:00), mode test CLI (`vector`, `learn`, `test`) |
| `banner.go`, `banner.txt` | paket `banner` + art ASCII (`go:embed`) |
| `internal/api/` | `api.go` (router, middleware, konfigurasi stream, API handler), `handlers.go` (dashboard + review + settings + evaluate), `ws.go` (hub WebSocket dashboard), `stream.go` (signaling WebRTC + pipeline ffmpeg), `ivf.go` (writer IVF untuk VP8), `dto/`, `static/`, `templates/` |
| `internal/store/` | `store.go` (Open/Close/migrasi/snapshot) + `person.go`, `vector.go`, `review.go`, `log.go`, `settings.go`, `apikeys.go`, `distances.go` |
| `internal/face/` | adapter `go-face` (cgo): `DetectAll`, `DetectSingle`, `DecodeBytes/File` |
| `internal/auth/` | `auth.go` (SHA-256 API key, bcrypt password, JWT HS256 + `pv`) |
| `internal/config/` | `config.go` (env bootstrap + dotenv) |
| `internal/domain/` | entity + port (tanpa import internal lain), dijaga `TestDomainNoInternalImports` |
| `internal/usecase/` | `app.go` — orkestrasi match/review/audit/keputusan training |
| `internal/media/` | `media.go` — `Normalize` (EXIF auto-orient, JPEG q100) |
| `internal/devtrigger/` | pemicu restart air |
| `models/` | `embed.go` + file dlib `.dat` (`go:embed`) — dipakai `face.New` |
| `web/src/` | `main.js` (entry: htmx + CSS), `legacy.js` (dialog, toast, datatable + refresh JSON, GSAP, WebSocket, switch API key), `ui.js`, `photo-input.js` (tab File/Kamera, 1280×720 JPEG 0.92), `stream.js` (Playground Stream: WS + RTCPeerConnection + overlay canvas), `evaluate.js` (kartu Evaluate + Chart.js line), `chart.js`, `app.css`, `login.css`, `fonts/`; unit test Vitest: `chart.test.js`, `photo-input.test.js` |
| `web/public/templates/` | `layouts/app.html`, `components/` (datatable, page-header, photo-input, toast, confirm-dialog), `views/app/*.html`, `views/auth/login.html`, `error/` |
| `web/dist/` | hasil build (di-`go:embed` lewat `web/embed.go`); **jangan diedit manual** |
| `dataset/` | 30 foto, 10 per orang (raffi-ahmad, maudy-ayunda, nagita-slavina) — sumber `learn.sh` |
| `uji/` | 9 foto (3 per orang) — target regresi `test.sh` **9/9**, dibekukan |
| `docs/` | hasil `make swagger`; **gitignored**, dibuat ulang sebelum build di clone bersih |
| `e2e/` | `playwright.config.ts` + spec; `make e2e` → `deno task e2e` (port 5051, reset `./storage`) |
| `.agents/` | script (`archive_plan.sh`, `new_plan.sh`, `touch_trigger.sh`), workflow, rules, skills |
| `THIRD_PARTY.md`, `.tool-versions`, `Dockerfile`, `docker-compose.yml`, `.env.example` | lisensi, pin tool, image, env contoh |

- Jarak acuan model dlib (dipakai memilih threshold): intra ≤ **0.325**, inter ≥ **0.506** (margin ≥ 0.195). Vektor **tidak dinormalisasi**, konsisten di enroll & identify.
- `learn.sh` menghapus `storage/database/face.db` + `storage/photos` + `storage/models`, lalu `go run ./cmd/sawangfr learn dataset`; `test.sh` menjalankan `go run ./cmd/sawangfr test uji`.
- Dependency runtime: `go-face` (dlib, cgo), `viant/sqlite-vec` + `modernc.org/sqlite`, `google/uuid`, `golang-jwt/jwt/v5`, `golang.org/x/crypto` (bcrypt), `joho/godotenv`, `swaggo/swag` + `http-swagger/v2`, `gorilla/websocket`, `golang.org/x/term`. Frontend: Vite, Tailwind, Chart.js, GSAP, htmx, Vitest, Playwright (via Deno/`package.json`).
- **Tidak ada** target `make docker`; image dibangun lewat `docker compose up --build` / `docker build`.
- EXIF auto-orient **tidak** diimplementasi: box memakai piksel file apa adanya.


## 7. Riwayat pekerjaan & batasan

### 7.1 Riwayat (ringkas, tanpa tanggal)

| Area | Yang dikerjakan |
|---|---|
| Fondasi | CLI → app HTTP berlapis, JWT + API key, dashboard glassmorphism, Vite/Tailwind/Chart.js, swagger, E2E Playwright dari DB kosong, mode app vs CLI |
| Datatable | toolbar ikon (tambah + refresh) kiri search, footer Indonesia, `AddURL`/`RefreshURL`, nama bukan link, satu kolom statistik, aksi per baris (vektor, edit nama), tambah person & edit nama dari dashboard, fokus search pulih |
| Dialog & animasi | dialog konfirmasi reusable menggantikan `window.confirm` di semua aksi hapus, aksi hapus pindah dari card ke baris tabel, workflow pindah ke `.agents/workflows/development.md` + mermaid |
| Refresh & tema | refresh tabel via JSON (`?format=json`) + render klien, sidebar/tema dengan GSAP (reduced-motion aman), dialog center, tombol destructive merah saat hover, route `/dataset/{id}/new-vector` |
| Toast | satu komponen untuk semua pesan form; sukses auto-dismiss, error bertahan sampai ditutup, animasi + tombol tutup |
| Animasi kontrol | transisi hover/active semua button (warna, shadow, angkat 1px) dan hover/focus semua input, konsisten light & dark |
| API key | copy ke clipboard ("Tersalin"), tombol add dihapus dari datatable, switch aktif/nonaktif via `PATCH` berdampingan dengan delete permanen, prefix 8 + suffix 4 dipotong di backend |
| Training review | train head/versi model/accuracy dihapus (tabel `models`, `internal/train`, `head.json`, `dto.ModelVersion`, chip model v0); kartu review Ya/Tidak/assign/promote, pengambilan acak, UNKNOWN ikut antre, prune 14 hari, jumlah antrean di header |
| Playground | dua sisi: foto + box tergambar di kiri, foto person di kanan, datatable dihapus, foto tmp dibersihkan TTL |
| Input foto | komponen reusable tab File/Kamera (1280×720 JPEG 0.92) di form person, form vektor, playground; ikon & label sejajar (diukur pusat svg vs tombol) |
| Perapian UI | chip model v0 & label grup sidebar dihapus, tombol ikon topbar persegi & ikon terpusat, Logout merah saat hover, animasi hover semua nav sidebar |
| Skema v4 | `identify_log` → `identify_logs`, `VARCHAR(36)` + UUIDv7, `last_insert_review_at`, review `person_id` nullable, `CHECK (distance > 0)`, kolom audit `request`/`response`/`api_key_id`/`review_id`, index, migrasi rebuild + test |
| Retensi | cronjob 04:00 (`TZ=Asia/Jakarta`): log > 30 hari, review > 14 hari; juga saat boot; `nextRunAt` + test |
| Branding & distribusi | judul produk "Sawang Face Recognition" lewat `AppName`, htmx penuh via Vite (vendor + task `vendor` dihapus), banner dari `banner.txt`, log `req=108.4KB`, `IS_DOCKER` dihapus (guard ldflags), release workflow satu runner + `release_notes.py` |
| Playground Stream | tab Identify/Stream, signaling WebSocket `/ws/stream` (pion offer/answer/ICE), decode `SampleBuilder` → ffmpeg (`VP8` via IVF writer, `H264` annex-B) → `rawvideo rgb24`, data channel `results`, sesi unik per identitas, log 1 baris/sesi `source='stream'`, review ikut throttle per person |
| Perbaikan UI form | satu blok CSS kanonik untuk semua kontrol form + larangan shorthand `background` (memperbaiki panah `select.dt-size` berulang di dark dan field stream Setting yang tampil putih); `.dt-size` lebar mengikuti isi |
| Kartu review Training | tab Assign | New + Save/Decline untuk kandidat UNKNOWN (menggantikan dua form berdampingan), panel MATCH `No` → `Decline`, teks kartu ke Inggris |
| Perbaikan Stream | data channel dibuat klien (server `OnDataChannel`) — sebelumnya dua sisi sama-sama `createDataChannel` sehingga hasil tidak pernah sampai; hapus `-fflags nobuffer` yang membuat VP8 gagal didekode; teruskan semua frame (jangan dibuang per fps); header IVF: rate numerator/denominator + timestamp nomor frame; tombol Start/Stop tidak tampil bersamaan; canvas disamakan ukurannya dengan video; log sesi stream lengkap |
| Settings stream & Evaluate | settings `stream_resolution`/`stream_fps`/`stream_max_faces` + `GET /api/v1/stream/config`; menu **Evaluate** (`/evaluate`) + `GET /api/v1/person/{id}/distances` (intra-person, jarak 0 dibuang), kartu foto + line chart threshold |
| Audit & Setting | `requireAPIKey` menyimpan ID key ke context sehingga `identify_logs.api_key_id` terisi; pesan `?error=` di Setting per kode (`password`/`threshold`/`limit`/`stream`); style `select`/`textarea`/`input[type=number]` |
| Perbaikan 404 | `notFound()` memuat komponen layout lengkap, tidak lagi bergantung urutan slice `files[3:]`, `TestAllPagesRenderFullLayout` menjaga regresi |

### 7.2 Batasan & keputusan yang mengikat

- Vektor **immutable**: hanya hapus person (CASCADE) atau hapus vektor manual dari dashboard yang mengurangi `vectors`.
- Training hanya menambah vektor lewat keputusan review; **tidak ada** training head/CNN dari folder foto dan tidak ada model versioning.
- `storage/` satu-satunya state runtime; konfigurasi runtime di tabel `settings`, bukan env. State UI tidak disimpan di localStorage.
- Tanpa CDN, tanpa font eksternal, tanpa emoji sebagai ikon, tanpa gradient text/hero marketing; token warna/radius/blur dari `DESIGN.md`.
- Security default aman: cookie HttpOnly, CSP ketat, rate limit, pagination wajib; longgar harus opt-in. `JWT_SECRET` wajib di production (yang juga menolak password default).
- Non-goal: multi-tenant, liveness/anti-spoof, mobile SDK. Deteksi banyak wajah **sudah** ada di API (`/identify/faces`, max 20) dan dashboard.
- Jangan commit `storage/`, `.env`, `dataset/`, `uji/`, model besar, atau secret. Commit per pekerjaan selesai, stage eksplisit, tanpa push/amend tanpa diminta.

### 7.3 Aturan kerja & UI yang berlaku

| Aturan | Isi |
|---|---|
| Gerbang PLAN | Prompt biasa = hanya ubah `PLAN.md`. Kode hanya setelah perintah yang menyebut `PLAN.md` persis (case-sensitive). |
| Loop Engineering | Pekerjaan selesai hanya kalau checklist `PLAN.md` + `DESIGN.md` 100%; deviasi → perbaiki dan ulangi. |
| Commit | Satu commit per pekerjaan (`type(scope): ringkasan`), stage eksplisit (bukan `git add .`), tanpa push/amend tanpa diminta. |
| Yang tidak boleh di-commit | `storage/`, `.env`, `dataset/`, `uji/`, model besar, secret. `web/dist/` dan `.env.example` **harus** di-commit. |
| File yang terkunci | `.golangci.yml` tidak diubah; `.air.toml` hanya bila struktur folder berubah. `dataset/` dan `uji/` tidak diubah untuk membuat test lulus. |
| Dev runtime | Backend **jangan** dijalankan di background (`&`/`nohup`/`setsid`); pakai `make dev`, paksa restart `make trigger`. |
| UI — sumber | `DESIGN.md` (token warna/radius/blur, glassmorphism) + skill `anti-ai-slop-design`. Tanpa CDN, tanpa font eksternal, tanpa emoji ikon, tanpa gradient text/hero marketing. |
| UI — gerbang | Semua angka chart/tabel dari query (bukan placeholder); label nyata, `:focus-visible`, kontras ≥ 4.5:1, target ≥ 40px; screenshot 1280px & 390px; Network tanpa request eksternal. |
| Swagger | Setiap endpoint `/api/v1` dianotasi swaggo (ringkasan, multipart, 200/401/403/409/422); security `apiKey` header `X-API-Key`; endpoint dashboard tidak didokumentasikan. |
