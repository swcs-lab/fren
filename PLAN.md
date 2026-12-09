# PLAN — Menu CCTV: server registry, kamera per server, callback multi-face

Dokumen kerja (draft diskusi). Keadaan repo sekarang ada di `WALKTHROUGHS.md` (snapshot point 1-7).

## 1. Konteks

- Belum ada tempat menyimpan sumber kamera eksternal. Stream Playground hanya memakai `getUserMedia` browser.
- Dummy RTSP sudah tersedia dan **terverifikasi hidup**: `rtsp://127.0.0.1:8554/cctv1` → `ffprobe`: `h264 1280x720`.
- Kebutuhan disepakati: dua tingkat data. **Server** (grup kamera dari satu perangkat/DVR, menyimpan kredensial) → **kamera** (anggota server). Saat ada wajah di CCTV yang cocok dengan dataset, server mengirim **POST ke callback endpoint** milik server tersebut, body berupa **array** (multi-face).
- Standar kredensial mengikuti Hikvision: RTSP `rtsp://<user>:<pass>@<host>:<port>/Streaming/Channels/<channel>`, channel default `101`, port default `554`. Kamera menyimpan `channel`; URL penuh bisa di-override untuk merek lain.
- Pola CRUD yang ada (Origins, Dataset) memakai `buildDT` + `confirmForm`, jadi halaman CCTV mengikuti pola yang sama.
- `schemaVersion` saat ini **4** (`internal/store/store.go:18`). Dua tabel baru → migrasi aditif ke **5**.
- Sidebar masih memakai `.nav-group-start` (`app.css:45` → `margin-top:12px`) yang membuat celah setelah **Evaluate** dan **Origins**. Diminta dihapus agar semua item berjarak sama.

## 2. Tujuan

1. Sidebar: menu **CCTV** tepat di bawah **Dataset**; hapus **semua** jarak grup (`nav-group-start` dari template + CSS) sehingga semua item memakai `gap:4px`.
2. **Dua halaman terpisah** (param `page`/`per_page`/`q`/`format=json` tetap standar, tanpa konflik):
   - `GET /cctv` → tabel **CCTV servers** + form tambah server **beserta kamera pertama** (satu transaksi).
   - `GET /cctv/cameras` → tabel **Cameras** + form tambah kamera (dropdown server).
   - Navigasi antar keduanya lewat tautan di header halaman ("Cameras (n)").
3. **Server** punya form: `name`, `host`, `port` (default 554), `username`, `password`, `callback URL`, `callback secret` (opsional).
   - **Form tambah server wajib menyertakan kamera pertama**: `camera_name`, `camera_format`, `camera_channel`, `camera_url_override`. Server + kamera dibuat dalam **satu transaksi**, sehingga setiap server baru langsung punya kamera untuk diuji.
   - **Form edit server hanya field server** (tanpa kamera); kamera dikelola di `/cctv/cameras`.
   - Kredensial disimpan **terenkripsi** (AES-256-GCM, kunci turunan `JWT_SECRET`), **tidak pernah** dikembalikan ke UI/log; form hanya bisa menimpa, bukan membaca.
4. **Kamera** punya form: `server` (dropdown), `name`, `format` (dropdown `RTSP`/`RTMP`/`HTTP`/`HLS`), `channel` (untuk RTSP Hikvision, default `101`), `URL override`.
   - **RTSP**: URL dibangun otomatis dari host/port/channel + kredensial server.
   - **RTMP/HTTP/HLS**: `URL override` **wajib** diisi (URL lengkap); bila kosong → validasi menolak (`?error=url`) karena pola path-nya tidak standar.
5. Aksi per baris: **Edit**, **Test** (server: `ffprobe` ke URL kamera pertamanya; kamera: `ffprobe` ke URL hasil bangun), **Delete** (dialog konfirmasi).
5a. **Edit** tersedia untuk server dan kamera:
   - Server: `name`, `host`, `port`, `username`, `password`, `callback_url`, `callback_secret`, plus checkbox **`clear_password`**. Password **kosong = pertahankan yang lama**; `clear_password` dicentang → `password_enc` dikosongkan (server publik tanpa kredensial). Form tidak pernah menampilkan password.
   - Kamera: `server_id`, `name`, `format`, `channel`, `url_override`.
   - Kamera: `server_id`, `name`, `format`, `channel`, `url_override`.
   - Uniqueness saat edit memakai aturan yang sama (server: nama global unik; kamera: unik per server).
6. **Callback** (kontrak tetap): saat pipeline CCTV menemukan wajah yang MATCH, kirim
   ```json
   POST <callback URL>
   Content-Type: application/json
   X-Sawang-Signature: sha256=<hex hmac-sha256(secret, body)>   // hanya bila secret diisi

   [{"camera_id":"…","camera_name":"…","person_id":"…","person_name":"…",
     "distance":0.31,"status":"MATCH","captured_at":"RFC3339","box":{"x":1,"y":2,"w":3,"h":4}}]
   ```
   Satu request per kejadian; body selalu **array** (multi-face), walau hanya satu wajah.
7. Callback dikirim melalui dispatcher dengan timeout **5 detik**, **tanpa retry**, gagal dicatat ke log (`cctv: callback failed …`) tanpa memblokir pipeline.
8. Semua teks UI berbahasa Inggris; tidak ada secret di DTO/log.

## 3. Perubahan (rencana teknis)

### 3.1 Skema database (v4 → v5, aditif)

```sql
CREATE TABLE IF NOT EXISTS cctv_servers (
  id              VARCHAR(36) PRIMARY KEY,            -- UUIDv7
  name            VARCHAR(64) NOT NULL UNIQUE COLLATE NOCASE,
  host            VARCHAR(255) NOT NULL,
  port            INTEGER NOT NULL DEFAULT 554,
  username        VARCHAR(64) NOT NULL DEFAULT '',
  password_enc    TEXT NOT NULL DEFAULT '',           -- AES-256-GCM, base64(nonce|ciphertext)
  callback_url    VARCHAR(512) NOT NULL DEFAULT '',
  callback_secret TEXT NOT NULL DEFAULT '',
  created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS cameras (
  id            VARCHAR(36) PRIMARY KEY,              -- UUIDv7
  server_id     VARCHAR(36) NOT NULL REFERENCES cctv_servers(id) ON DELETE CASCADE,
  name          VARCHAR(64) NOT NULL,
  format        VARCHAR(16) NOT NULL,                 -- rtsp | rtmp | http | hls
  channel       VARCHAR(16) NOT NULL DEFAULT '101',
  url_override  VARCHAR(512) NOT NULL DEFAULT '',
  created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (server_id, name)
);

CREATE INDEX IF NOT EXISTS cameras_server ON cameras(server_id);
CREATE INDEX IF NOT EXISTS cameras_created ON cameras(created_at);
CREATE INDEX IF NOT EXISTS cctv_servers_created ON cctv_servers(created_at);
```

```mermaid
erDiagram
    persons ||--o{ vectors : "memiliki"
    persons ||--o{ identify_reviews : "kandidat review"
    persons ||--o{ identify_logs : "logged"
    api_keys ||--o{ identify_logs : "dipakai"
    identify_reviews ||--o{ identify_logs : "melahirkan"
    cctv_servers ||--o{ cameras : "memiliki"

    persons {
        VARCHAR(36) id PK
        VARCHAR(64) name UK "COLLATE NOCASE"
        VARCHAR(255) photo
        DATETIME created_at
        DATETIME last_insert_review_at
    }
    vectors {
        VARCHAR(36) id PK
        VARCHAR(36) person_id FK "ON DELETE CASCADE"
        BLOB embedding "128 float32"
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
        VARCHAR(36) person_id FK "NULL = UNKNOWN, ON DELETE CASCADE"
        REAL distance "CHECK (distance > 0)"
        VARCHAR(255) photo_path
        VARCHAR(255) box_json
        BLOB embedding
        DATETIME created_at
    }
    identify_logs {
        INTEGER id PK
        VARCHAR(36) person_id FK "ON DELETE SET NULL"
        VARCHAR(36) api_key_id FK "ON DELETE SET NULL"
        VARCHAR(36) review_id FK "ON DELETE SET NULL"
        REAL distance
        VARCHAR(16) status "MATCH | UNKNOWN"
        VARCHAR(16) source "api | dashboard | playground | stream"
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
    cctv_servers {
        VARCHAR(36) id PK
        VARCHAR(64) name UK "unik, case-insensitive, 1-64 char"
        VARCHAR(255) host
        INTEGER port "default 554"
        VARCHAR(64) username
        TEXT password_enc "AES-256-GCM, base64(nonce|ciphertext)"
        VARCHAR(512) callback_url "http(s) saja, boleh kosong"
        TEXT callback_secret "HMAC-SHA256 opsional"
        DATETIME created_at
    }
    cameras {
        VARCHAR(36) id PK
        VARCHAR(36) server_id FK "ON DELETE CASCADE"
        VARCHAR(64) name "UNIQUE(server_id, name), case-insensitive"
        VARCHAR(16) format "rtsp | rtmp | http | hls"
        VARCHAR(16) channel "default 101 (Hikvision)"
        VARCHAR(512) url_override "bila diisi dipakai apa adanya"
        DATETIME created_at
    }
```

Catatan migrasi:
- `schemaVersion` 4 → **5**.
- DB baru: `createSchema()` memuat kedua tabel + index (konstanta skema diperluas; isinya menjadi definisi v5).
- DB v4 yang ada: `migrate()` mendapat cabang baru — bila `v < 5` **dan** tabel `persons` sudah ada → `CREATE TABLE IF NOT EXISTS cctv_servers/cameras` + index, lalu `PRAGMA user_version = 5`. **Tanpa rebuild**, data lama tidak disentuh.
- **Jebakan yang wajib ditangani**: `migrateLegacy()` (jalur v1/v3) membangun semua tabel dari konstanta skema dengan sufiks `__v4`, lalu me-rename **hanya** daftar tetap `persons, vectors, api_keys, identify_reviews, identify_logs, settings` (`store.go:308`). Kalau `schemaV5`/`createOnly` sudah memuat `cctv_servers`/`cameras` tetapi daftar rename tidak diperbarui, tabel baru tertinggal sebagai `cctv_servers__v4` → aplikasi error "no such table". Wajib: masukkan kedua nama ke daftar drop/rename, **atau** buat kedua tabel baru setelah blok rename. Ditutup test migrasi dari DB v3.
- Batas ditegakkan di kode: `name` 1–64, `format` ∈ empat nilai, `port` 1–65535, `channel` 1–4 digit, `url_override` ≤ 512 dan skemanya cocok dengan `format`, `callback_url` hanya `http`/`https`.

### 3.2 Enkripsi kredensial (`internal/auth/secret.go` baru)
- `EncryptSecret(secret, plaintext string) (string, error)` dan `DecryptSecret(secret, encoded string) (string, error)`.
- Kunci: `sha256(JWT_SECRET)` (32 byte) untuk AES-256-GCM; nonce acak 12 byte per enkripsi; output `base64(nonce||ciphertext||tag)`.
- Bila `JWT_SECRET` berubah → kredensial lama tidak bisa didekripsi; **tidak** crash: `Test` pada kamera server itu mengembalikan error jelas ("credentials unreadable, re-enter password").
- Tidak ada kredensial di DTO: response hanya `has_password: true/false`.

### 3.3 Store (`internal/store/store.go`)
- `type CCTCServer struct{ ID, Name, Host string; Port int; Username, PasswordEnc, CallbackURL, CallbackSecret string; CreatedAt time.Time }`
- `type Camera struct{ ID, ServerID, ServerName, Name, Format, Channel, URLOverride string; CreatedAt time.Time }`
- `CreateCCTCServerWithCamera(server CCTCServer, camera Camera) (serverID string, err error)` — satu transaksi; rollback bila kamera gagal (mis. nama duplikat).
- CRUD: `CreateCCTCServer`, `UpdateCCTCServer(id, name, host string, port int, username, passwordEnc, callbackURL, callbackSecret string, clearPassword bool)`, `ListCCTCServers(page,size,q)`, `DeleteCCTCServer(id)`, `CCTCServerByID(id)`, `CamerasByServer(serverID)`.
- `CreateCamera`, `UpdateCamera(id, serverID, name, format, channel, urlOverride string)`, `ListCameras(page,size,q)` (join nama server), `CameraByID`, `DeleteCamera`.
- Test: create/list/update/delete + duplikat nama (global untuk server, per server untuk kamera) + cascade (hapus server menghapus kameranya).

### 3.4 URL builder (`internal/api/cctv.go`)
- `cameraURL(server, camera) (string, error)`:
  - bila `camera.URLOverride != ""` → pakai itu apa adanya.
  - `rtsp` → `rtsp://[user:pass@]host:port/Streaming/Channels/<channel>` (Hikvision; user/pass di-escape `url.UserPassword`). Channel disanitasi: hanya digit, 1–4 karakter.
  - `rtmp`/`http`/`hls` **tanpa** `url_override` → error `url_override required for this format` (dipakai validasi saat simpan dan saat Test).
  - `port` server **hanya dipakai RTSP**; untuk format lain URL penuh berasal dari `url_override` sehingga port diabaikan.
  - Kredensial hanya dipakai saat membangun URL untuk ffprobe/pipeline; **tidak** pernah ditampilkan di UI (kolom URL di tabel menampilkan versi tersamarkan: `rtsp://***:***@host:554/…`).

### 3.5 Handler + route (`internal/api`)
| Method | Path | Auth | Isi |
|---|---|---|---|
| GET | `/cctv` | sesi | halaman servers: tabel + form tambah (`?format=json` untuk refresh tabel) |
| GET | `/cctv/cameras` | sesi | halaman kamera: tabel + form tambah (`?format=json`) |
| POST | `/cctv/servers` | sesi + origin | form server + kamera pertama (name, host, port, username, password, callback_url, callback_secret, camera_name, camera_format, camera_channel, camera_url_override) → server+kamera dalam satu transaksi |
| GET | `/cctv/servers/{id}/edit` | sesi | form edit server (password tidak ditampilkan) |
| POST | `/cctv/servers/{id}/edit` | sesi + origin | simpan perubahan; password kosong = tidak diubah; `clear_password=on` mengosongkan |
| POST | `/cctv/servers/{id}/delete` | sesi + origin | hapus server (cascade kamera) |
| POST | `/cctv/servers/{id}/test` | sesi + origin | ffprobe ke kamera pertama server; tanpa kamera → toast `No cameras to test for this server` (tombol juga disabled) |
| POST | `/cctv/cameras` | sesi + origin | form kamera (server_id, name, format, channel, url_override) |
| GET | `/cctv/cameras/{id}/edit` | sesi | form edit kamera |
| POST | `/cctv/cameras/{id}/edit` | sesi + origin | simpan perubahan kamera |
| POST | `/cctv/cameras/{id}/delete` | sesi + origin | hapus kamera |
| POST | `/cctv/cameras/{id}/test` | sesi + origin | ffprobe ke URL kamera |

- Validasi → redirect `?error=name|format|url|port|duplicate|server`.
- `menuDescriptions["cctv"] = "Manage CCTV servers, their cameras, and match callbacks."`
- Test: `ffprobe -v error -rtsp_transport tcp -select_streams v:0 -show_entries stream=codec_name,width,height -of default=nw=1 <url>` lewat `exec.CommandContext` dengan timeout **5 detik**; sukses → toast `Camera OK: h264 1280x720`; gagal → `Camera unreachable: <stderr ringkas>`; `ffprobe` tidak ada → `ffprobe not installed on server`.

### 3.6 Callback dispatcher (`internal/api/cctv_callback.go`)
- `type cctvMatch struct{ CameraID, CameraName, PersonID, PersonName, Status string; Distance float64; CapturedAt time.Time; Box faceBox }`
- `func (s *Server) notifyCCTV(serverID string, matches []cctvMatch)`:
  - baca server; bila `callback_url` kosong → return.
  - marshal **array** (walau 1 elemen).
  - `http.Client{Timeout: 5s}`, POST `application/json`; bila `callback_secret` diisi → header `X-Sawang-Signature: sha256=<hmac hex>`.
  - dijalankan di goroutine, **tanpa retry**; gagal → `log.Printf("cctv: callback failed url=%s err=%v", …)`; status non-2xx → log.
  - body tidak memuat kredensial apa pun.
- Dispatcher **belum** dipanggil pipeline (integrasi CCTV → pipeline stream = pekerjaan terpisah); pada PLAN ini ia diuji dengan `httptest.Server` penerima.

### 3.7 UI
- `views/app/cctv.html`: dua `section.card`.
  1. Server: form (`name`, `host`, `port`, `username`, `password`, `callback URL`, `callback secret`) + datatable (`Name`, `Host`, `Cameras`, `Callback`, `Added`, aksi Test/Delete).
  2. Cameras: form (`server` dropdown, `name`, `format` dropdown, `channel`, `URL override`) + datatable (`Name`, `Server`, `Format`, `URL (masked)`, `Added`, aksi Test/Delete).
- Sidebar: item **CCTV** setelah Dataset.
- CSS: hapus `.nav-group-start` beserta kelasnya di template.

### 3.8 Test
- Go: `TestSecretEncryptDecrypt` (roundtrip + salah kunci gagal), `TestCCTCServerCRUD` (termasuk update, password kosong = tidak berubah), `TestCameraCRUD` (+ cascade, duplikat per server), `TestCameraURLBuilder` (Hikvision, override, escaping password), `TestCCTVValidation` (nama/format/port/url/duplikat), `TestCCTVCallback` (array body, signature benar, non-2xx tidak panic, timeout), `TestMigrateV4ToV5` dan `TestMigrateV3ToV5` (tabel lama utuh, tabel CCTV ada dan tidak bersufiks `__v4`, `user_version=5`).
- E2E: sidebar memuat CCTV; `/cctv` tambah server, `/cctv/cameras` tambah kamera; URL tersamarkan (tidak ada password di HTML); Test menghasilkan toast (OK/unreachable keduanya diterima); Delete kamera & server; assert tidak ada `nav-group-start` dan `marginTop` semua item = 0.

```mermaid
flowchart TD
    F0["F0 — Pisahkan migrasi ke migration.go"] --> F1["F1 — Skema v5: cctv_servers + cameras, migrasi aditif, test"]
    F1 --> F2["F2 — auth: AES-GCM Encrypt/DecryptSecret + test"]
    F2 --> F3["F3 — Store CRUD server & kamera (cascade) + test"]
    F3 --> F4["F4 — Handler/route /cctv + URL builder + validasi"]
    F4 --> F5["F5 — Callback dispatcher (POST array, HMAC, timeout 5s) + test"]
    F4 --> F6["F6 — Template cctv.html (2 tabel) + Test(ffprobe)/Delete"]
    F6 --> F7["F7 — Sidebar: menu CCTV + hapus nav-group-start"]
    F5 --> F8["F8 — E2E + verifikasi penuh + snapshot + commit"]
    F7 --> F8

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F0,F1,F2,F3,F4,F5,F6,F7,F8 todo
```

## 3.9 Pekerjaan pendukung: pisahkan kode migrasi ke `internal/store/migration.go`

- Saat ini seluruh kode skema+migrasi berada di `internal/store/store.go`: `schemaVersion` (baris 18), `schemaV4` (124–340), `migrate()`, `createSchema()`, `migrateLegacy()` (104–341) — bercampur dengan CRUD (persons, vectors, reviews, api_keys, logs, settings, 375–1058).
- Pekerjaan CCTV (F1) akan mengubah **tepat** bagian itu (schemaVersion 5, tabel baru, daftar rename di `migrateLegacy`). Memisahkan dulu membuat perubahan itu terkonsentrasi di satu file.

Rencana pemisahan:
1. Buat `internal/store/migration.go` (package `store`) berisi: `schemaVersion`, konstanta skema (`schemaV5` setelah F1; sementara tetap `schemaV4`), `migrate()`, `createSchema()`, `migrateLegacy()`.
   - **Rename** `internal/store/migrate_v4_test.go` → `internal/store/migration_test.go` (isi tetap sama; hanya nama file yang mengikuti nama file sumbernya).
2. `internal/store/store.go` hanya menyisakan tipe, `Open`, `Close`, dan CRUD; tidak ada `CREATE TABLE`/`PRAGMA`.
3. Tidak ada perubahan perilaku: isi fungsi dipindah apa adanya (tanpa refactor tambahan); test migrasi dipindah nama menjadi `migration_test.go` dengan isi tidak diubah.
4. Verifikasi: `go build ./...`, `make test`, `./test.sh` 9/9; diff harus menunjukkan pemindahan (bukan penulisan ulang) — fungsi identik sebelum/sesudah.
5. Urutan: dikerjakan **sebelum F1** agar F1 menyentuh satu file saja.

## 4. Fase
- [ ] F0 — Pisahkan kode migrasi ke `internal/store/migration.go` (`schemaVersion`, konstanta skema, `migrate`, `createSchema`, `migrateLegacy`); rename `migrate_v4_test.go` → `migration_test.go`; `store.go` tinggal tipe + `Open`/`Close` + CRUD; tanpa perubahan perilaku
- [ ] F1 — `store.go`: `cctv_servers` + `cameras` (FK cascade), `schemaVersion = 5`, migrasi aditif v4→v5, **perbaiki daftar drop/rename di `migrateLegacy()`**, index, `TestMigrateV4ToV5` + `TestMigrateV3ToV5`
- [ ] F2 — `internal/auth/secret.go`: AES-256-GCM `EncryptSecret`/`DecryptSecret` (kunci `sha256(JWT_SECRET)`), test roundtrip + kunci salah
- [ ] F3 — Store: `CreateCCTCServerWithCamera` (transaksi), CRUD server & kamera termasuk **Update** (`UpdateCCTCServer`, `UpdateCamera`), `ListCameras` join nama server, cascade delete, test
- [ ] F4 — `api.go`/`handlers.go`: route `/cctv*` (list, create, **edit**, delete, test), validasi (`?error=…`), `menuDescriptions["cctv"]`, URL builder + masking + test
- [ ] F5 — `cctv_callback.go`: dispatcher POST array, HMAC opsional, timeout 5s, tanpa retry, log; test dengan `httptest`
- [ ] F6 — Template: `cctv.html` (servers, form tambah + kamera pertama) + `cctv-cameras.html` (cameras) + form edit (server saja / kamera saja); aksi Edit/Test (ffprobe 5s)/Delete; tautan antar halaman
- [ ] F7 — `layouts/app.html` + `app.css`: menu CCTV setelah Dataset, hapus `nav-group-start` (template + CSS)
- [ ] F8 — `make web`, `make build`, `make test`, `./test.sh` 9/9, `make e2e`, screenshot `/cctv`, `/cctv/cameras`, dan form edit 1280px (light+dark), revisi `WALKTHROUGHS.md`, arsip PLAN, commit

## 5. Risiko
1. **Kredensial tersimpan**: enkripsi kunci dari `JWT_SECRET`. Bila secret berubah, kredensial lama tidak terbaca → pesan jelas + admin menimpa password. Tidak ada jalur dekripsi tanpa secret.
2. **SSRF**: `callback_url` dan `host` diisi admin dan server melakukan request keluar. Mitigasi: hanya `http`/`https` untuk callback, hanya skema kamera yang dikenal, dashboard sesi tunggal, `127.0.0.1` sengaja diizinkan (dummy RTSP).
3. **Test menggantung**: `exec.CommandContext` + timeout 5 detik, `Kill` saat timeout.
4. **Migrasi**: menambah jalur aditif harus **tidak** memicu `migrateLegacy()` untuk DB v4; kalau salah, data bisa ter-rebuild. Ditutup `TestMigrateV4ToV5`.
4a. **`migrateLegacy()` daftar rename tetap**: tabel baru (`cctv_servers`, `cameras`) harus ikut di drop/rename atau dibuat setelah rename, kalau tidak DB v1/v3 akan berakhir dengan tabel `*__v4` dan aplikasi error. Ditutup `TestMigrateV3ToV5` (data lama utuh + tabel CCTV ada).
5. **Cascade**: hapus server menghapus kamera. Dialog konfirmasi wajib menyebut jumlah kamera terdampak.
6. **Callback membanjiri target**: tanpa retry tetapi bisa sering; dispatcher hanya dipanggil bila pipeline CCTV aktif (belum di PLAN ini). Bila nanti aktif, tambahkan throttle per kamera.
7. **`ffprobe` tidak ada** di host tertentu → toast jelas, bukan 500.
8. **Masking URL**: pastikan password tidak bocor lewat HTML, JSON datatable, log ffprobe, atau pesan error (`url.Error` bisa memuat URL lengkap → harus disanitasi sebelum ditampilkan).
9. **Dua halaman**: menambah kamera butuh server yang sudah ada. Bila belum ada server, halaman `/cctv/cameras` menampilkan pesan + tautan ke `/cctv`, dan form tambah kamera disembunyikan.
10. **`url_override` untuk RTMP/HTTP/HLS**: pengguna harus tahu URL lengkap; validasi menolak skema yang tidak cocok dengan `format`.
11. **Pemindahan kode migrasi + rename test**: `migrate_v4_test.go` → `migration_test.go`; isi test tidak diubah, hanya nama file, agar sejajar dengan `migration.go`. Risiko salah salin/ubah isi saat memindah. Mitigasi: pindah apa adanya, `git diff` hanya menambah/menghapus file, test migrasi lama tidak diubah, dan `./test.sh` 9/9 sebagai bukti tidak ada regresi data.

## 6. Pertanyaan terbuka
Tidak ada; semua pertanyaan sudah dijawab dan keputusannya tercatat di §2, §3, dan di bawah ini.

### 6.1 Keputusan yang mengikat
1. **Kredensial disimpan per server**, bukan per kamera. Kamera hanya membawa `channel` (dan `url_override` bila perlu). Satu DVR = satu akun.
2. **`callback_secret` opsional.** Bila diisi, dispatcher mengirim header `X-Sawang-Signature: sha256=<hex hmac-sha256(secret, body)>`; bila kosong, callback dikirim tanpa header itu.
3. **Test pada baris server menguji kamera pertama** server tersebut (satu probe cukup membuktikan host + kredensial). Kamera lain punya tombol Test sendiri per baris.
4. **Callback body selalu array** (multi-face), walau hanya satu wajah.
5. **Tanpa retry**: callback gagal hanya dicatat di log (`cctv: callback failed ...`), tidak memblokir pipeline.
6. **Kredensial tidak pernah keluar**: tidak ada di DTO/JSON/HTML/log; kolom URL di tabel disamarkan (`rtsp://***:***@host:554/...`).
7. **Edit tersedia** untuk server dan kamera. Pada form edit server, `password` kosong berarti **tidak diubah** (form tidak pernah menampilkan nilai lama).
8. **Nama kamera unik per server** (`UNIQUE (server_id, name)`), bukan unik global; nama server tetap unik global.
9. **Callback pada PLAN ini hanya dispatcher + test**, belum dipanggil pipeline. Wiring ingest RTSP → deteksi → `notifyCCTV` dibuat pada PLAN terpisah.
10. **Dua halaman terpisah**: `/cctv` (servers) dan `/cctv/cameras` (cameras). Tidak ada dua datatable dalam satu halaman, sehingga `page`/`per_page`/`q`/`format=json` tetap standar.
11. **URL non-RTSP wajib `url_override`**: RTMP/HTTP/HLS tidak dibangun otomatis; menyimpan tanpa override ditolak `?error=url`.
12. **Password bisa dikosongkan**: checkbox `clear_password` di form edit server; tanpa checkbox, password kosong berarti tidak diubah.
13. **Tambah server wajib menyertakan kamera pertama** (satu transaksi). Edit server **tidak** menyentuh kamera. Tujuannya: setiap server baru langsung bisa di-Test.
14. **`port` hanya untuk RTSP**; RTMP/HTTP/HLS memakai `url_override` apa adanya (port server diabaikan).
15. **Test server tanpa kamera**: tombol disabled + toast `No cameras to test for this server` bila tetap dipanggil (mis. server lama setelah kameranya dihapus).
