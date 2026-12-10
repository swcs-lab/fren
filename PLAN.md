# PLAN — Menu CCTV: server registry, kamera per server, callback multi-face

Dokumen kerja (draft diskusi). Keadaan repo sekarang ada di `WALKTHROUGHS.md` (snapshot point 1-7).

## 1. Konteks

- Belum ada tempat menyimpan sumber kamera eksternal. Stream Playground hanya memakai `getUserMedia` browser.
- Dummy RTSP sudah tersedia dan **terverifikasi hidup**: `rtsp://127.0.0.1:8554/cctv1` → `ffprobe`: `h264 1280x720`.
- Kebutuhan disepakati: dua tingkat data. **Server** (grup kamera dari satu perangkat/DVR, menyimpan kredensial) → **kamera** (anggota server). Saat ada wajah di CCTV yang cocok dengan dataset, server mengirim **POST ke callback endpoint** milik server tersebut, body berupa **satu objek** dengan array `faces` (multi-face).
- Standar Hikvision memakai path `/Streaming/Channels/101`, tetapi **tidak semua** server begitu: dummy kita `rtsp://127.0.0.1:8554/cctv1` hanya punya path `cctv1`. Karena itu kamera menyimpan **`path` bebas** (bukan `channel` bernomor), dan URL = `rtsp://[user:pass@]host:port/<path>`.
- **Kredensial opsional**: sebagian server (termasuk dummy `cctv1`) tidak butuh user/password. Form server memakai checkbox `Use credentials` di atas field username; bila tidak dicentang, username & password **disabled** dan tidak disimpan.
- Callback perlu tahan backend tujuan mati: kirim ulang maksimal **3 percobaan** dengan jeda **5 detik**, setelah itu dinyatakan gagal. Karena itu pengiriman tidak boleh langsung dari request/pipeline; butuh **tabel outbox** + worker.
- **Tab** saat ini memakai garis bawah (`border-bottom`) di `.tabs`/`.tab` (playground) dan `.review-tabs`/`.review-tab` (training). Diminta gaya **tab browser** (Chrome-like): menempel panel, aktif menyatu dengan konten.
- **Playground Stream** baru punya satu sumber (kamera browser). Diminta tab bertingkat di dalam Stream: **WebRTC** (kamera browser, perilaku sekarang) dan **CCTV** (pilih server → kamera → putar).
- Dummy CCTV terverifikasi: `rtsp://127.0.0.1:8554/cctv1` → **H264 1280x720 + AAC**, jadi video bisa di-*passthrough* (`-c:v copy`) tanpa transcode.
- **Integrasi lintas aplikasi** butuh penanda stabil: `id` (UUIDv7) berubah tiap instalasi, `name` bisa di-rename. Karena itu ditambahkan `key` (slug unik, diisi admin) pada **person**, **server CCTV**, dan **kamera**, dan dikirim di body callback.
- Belum ada halaman dokumentasi. Diminta tombol **Documentation** di atas **Logout** pada sidebar, berisi panduan memakai aplikasi.
- Pola CRUD yang ada (Origins, Dataset) memakai `buildDT` + `confirmForm`, jadi halaman CCTV mengikuti pola yang sama.
- `schemaVersion` saat ini **4** (`internal/store/store.go:18`). Empat tabel baru (`cctv_servers`, `cctv_cameras`, `cctv_callbacks`, `audit_log`) → migrasi aditif ke **5**.
- Sidebar masih memakai `.nav-group-start` (`app.css:45` → `margin-top:12px`) yang membuat celah setelah **Evaluate** dan **Origins**. Diminta dihapus agar semua item berjarak sama.

## 2. Tujuan

1. **Tab bergaya browser** untuk semua komponen tab: `Identify | Stream` (Playground) dan `Assign | New` (Training).
   - Gaya: sudut atas membulat, tab aktif menyatu dengan panel (latar sama, border atas/kiri/kanan, **tanpa** border bawah), tab non-aktif transparan + teks muted, jarak antar tab kecil (2–4px), `:focus-visible` tetap terlihat, `prefers-reduced-motion` dihormati.
   - Satu komponen CSS (`.tabs`/`.tab`), dipakai ulang oleh kedua halaman — hapus `.review-tabs`/`.review-tab` yang terpisah.
2. Sidebar: menu **CCTV** tepat di bawah **Dataset**; hapus **semua** jarak grup (`nav-group-start` dari template + CSS) sehingga semua item memakai `gap:4px`.
2. **Dua halaman terpisah** (param `page`/`per_page`/`q`/`format=json` tetap standar, tanpa konflik):
   - `GET /cctv` → tabel **CCTV servers** + form tambah server **beserta kamera pertama** (satu transaksi).
   - `GET /cctv/cameras` → **wajib pilih server dulu**: tanpa `?server=` hanya tampil dropdown server (+ pesan); setelah dipilih, tampil tabel kamera server itu + form tambah kamera (server terisi otomatis).
   - `GET /cctv/servers/{id}/callbacks` → tabel **CCTV Callback** milik satu server (dibuka dari aksi baris **Callbacks** di tabel server).
   - Navigasi antar halaman lewat tautan di header ("Cameras (n)") dan aksi per baris.
3. **Server** punya form: `name`, `host`, `port` (default 554), checkbox **`Use credentials`** (di atas username), `username`, `password`, `callback URL`, `callback secret` (opsional).
   - **`Use credentials` tidak dicentang** → field `username` dan `password` **disabled** di form, dan server disimpan **tanpa** kredensial (`username=''`, `password_enc=''`). Ini yang membuat `rtsp://127.0.0.1:8554/cctv1` bisa dipakai.
   - `Use credentials` dicentang → username wajib, password wajib saat create (boleh kosong saat edit = tidak diubah).
   - **Form tambah server wajib menyertakan kamera pertama**: `camera_name`, `camera_format`, `camera_path`, `camera_url_override`. Server + kamera dibuat dalam **satu transaksi**, sehingga setiap server baru langsung punya kamera untuk diuji.
   - **Form edit server hanya field server** (tanpa kamera); kamera dikelola di `/cctv/cameras`.
   - Kredensial disimpan **terenkripsi** (AES-256-GCM, kunci turunan `JWT_SECRET`), **tidak pernah** dikembalikan ke UI/log; form hanya bisa menimpa, bukan membaca.
4. **Kamera** punya form: `server` (dropdown), `name`, `format` (dropdown `RTSP`/`RTMP`/`HTTP`/`HLS`), **`path`**, `URL override`.
   - **RTSP**: URL dibangun otomatis = `rtsp://[user:pass@]host:port/<path>`; kredensial hanya disisipkan bila server punya `Use credentials`.
   - `path` bebas tanpa garis miring di depan: `cctv1`, `Streaming/Channels/101`, `live/ch1`. Default form `Streaming/Channels/101` (Hikvision) tetapi bisa diganti apa saja.
   - **RTMP/HTTP/HLS**: `URL override` **wajib** diisi (URL lengkap); bila kosong → validasi menolak (`?error=url`) karena pola path-nya tidak standar.
5. Aksi per baris: **Edit**, **Test** (server: `ffprobe` ke URL kamera pertamanya; kamera: `ffprobe` ke URL hasil bangun), **Delete** (dialog konfirmasi).
5a. **Edit** tersedia untuk server dan kamera:
   - Server: `name`, `host`, `port`, checkbox `use_credentials`, `username`, `password`, `callback_url`, `callback_secret`. Password & secret **kosong = pertahankan yang lama**; keduanya disimpan terenkripsi (`password_enc`, `callback_secret_enc`) dan form tidak pernah menampilkan nilai lama. `use_credentials` dimatikan → `username`/`password_enc` dikosongkan (setara "clear"). (Checkbox `clear_password` sebelumnya **digantikan** oleh `use_credentials`.)
   - Kamera: `server_id`, `name`, `format`, `path`, `url_override`.
   - Uniqueness saat edit memakai aturan yang sama (server: nama global unik; kamera: unik per server).
   - **Promote review** (`+ New person` di Training) juga wajib `key`: form punya field `name` + `key`; `DecideReview(promote)` menerima `key` dan menolak duplikat (`422 invalid review decision` versi key → dipetakan ke `?error=key`).
6. **Stream bertingkat di Playground**: tab luar `Identify | Stream`; di dalam `Stream` ada tab `WebRTC | CCTV`.
   - **WebRTC** = perilaku sekarang (kamera browser → `/ws/stream`).
   - **CCTV** = dropdown **Server** → dropdown **Camera** (terisi setelah server dipilih) → tombol `Start`/`Stop` → video RTSP diputar di browser lewat WebRTC, dengan deteksi wajah + box/nama + callback.
   - Dropdown di-disabled saat streaming; tanpa server/kamera → tombol `Start` disabled + pesan.
   - **Pindah tab (Stream → Identify) atau meninggalkan halaman = auto-Stop**: WS ditutup, peer ditutup, proses ffmpeg dimatikan, video disembunyikan.
   - **Satu sesi stream aktif per identitas, total** (kamera browser **atau** CCTV). Mencoba Start sumber kedua → pesan `Stop the current stream first`.
   - **Resolusi deteksi CCTV berasal dari settings** (`cctv_detect_resolution`, dropdown, default `640x480`), bukan dipaksa dari resolusi kamera.
7. **Callback** (kontrak tetap): satu objek per kejadian, berisi info server + kamera, **satu foto frame penuh**, dan array `faces`.
   - **Dipicu hanya bila minimal satu wajah `status="MATCH"`.** Frame yang seluruhnya UNKNOWN **tidak** menghasilkan baris outbox. Wajah UNKNOWN pada frame yang punya MATCH tetap ikut di `faces`.
   ```json
   POST <callback URL>
   Content-Type: application/json
   X-Sawang-Signature: sha256=<hex hmac-sha256(secret, body)>   // hanya bila secret diisi

   {
     "server_id": "…",
     "server_key": "…",
     "server_name": "…",
     "camera_id": "…",
     "camera_key": "…",
     "camera_name": "…",
     "photo": "data:image/jpeg;base64,<foto penuh>",
     "faces": [
       {
         "person_id": "…",
         "person_key": "…",
         "person_name": "…",
         "distance": 0.31,
         "status": "MATCH",
         "captured_at": "RFC3339",
         "box": { "x": 1, "y": 2, "w": 3, "h": 4 }   // piksel pada photo
       }
     ]
   }
   ```
   Satu request per kejadian; `faces` selalu **array** (multi-face), walau hanya satu wajah.
   - **`photo` = satu foto penuh frame** (bukan crop wajah) **dari frame yang sama dengan yang dideteksi** (sudah diskalakan ke `cctv_detect_resolution`, mis. 640×480), JPEG quality 85, prefix `data:image/jpeg;base64,`. Bila file frame sudah tidak ada, key `photo` dihilangkan (bukan `null`).
   - **Di DB tidak ada base64**: baris `cctv_callbacks` menyimpan **path file** (`photos/cctv/<callback-id>.jpg`) di dalam payload internal; base64 hanya dibentuk **saat mengirim** (worker membaca file). Dashboard membaca file langsung lewat route gambar, bukan base64.
   - **`photo` hanya ada sampai sukses terkirim**: setelah status `sent`, file dihapus, `photo_path` dibuang dari payload, dan ditambah `"photo_dropped": true` di level atas. Baris `pending`/`failed` tetap menyimpan file agar retry mengirim bukti yang sama.
   - **`captured_at` per wajah = waktu kejadian (deteksi + match)**, bukan waktu retry; dibekukan di payload saat enqueue.
   - **Jumlah elemen `faces` dibatasi `settings.stream_max_faces`** (1–20, default 3). Kelebihan dipotong dan dicatat (`cctv: payload trimmed n=… max=…`).
   - `server_name`/`camera_name` diambil saat enqueue (snapshot), jadi tetap ada walau nama diubah/dihapus setelahnya.
7. Callback dikirim lewat **outbox + worker**:
   - Dispatcher hanya **menulis baris** ke `cctv_callbacks` (status `pending`); tidak ada HTTP di jalur request.
   - Worker **mengklaim** baris dengan CAS (`status='pending'` → `sending`), lalu POST dengan timeout **5 detik**.
   - Sukses (**2xx**) → status `sent`.
   - **Semua non-2xx, timeout, dan error jaringan** → `attempts++`; bila `attempts < 3` → `status='pending'`, `next_attempt_at = now + 5 detik`; bila `attempts = 3` → status `failed` (berhenti, tidak ada percobaan ke-4).
   - Baris `sending` yang lebih tua dari **1 menit** (proses mati saat mengirim) dikembalikan ke `pending` oleh worker.
   - **`callback_url` kosong saat worker mengambil baris** → langsung `failed`, `last_error='callback url empty'`, `attempts` **tidak** dinaikkan, log `cctv: callback skipped, url empty`.
   - **Retry manual**: tombol `Retry failed` di `/cctv` mengembalikan semua baris `failed` → `pending` dengan `attempts=0` dan `next_attempt_at=now`; payload (termasuk `captured_at` asli) tidak diubah.
   - Kegagalan dicatat (`cctv: callback failed id=… attempts=… err=…`) tanpa memblokir pipeline.
   - Baris `sent`/`failed` lebih tua dari **7 hari** dipangkas saat boot dan scheduler retensi harian (beserta file fotonya).
8. Semua teks UI berbahasa Inggris; tidak ada secret di DTO/log.
9. **`key` pada person, server, dan kamera**:
   - Kolom `key VARCHAR(64)` unik, format slug: huruf kecil `a-z`, angka `0-9`, tanda hubung; 1–64 karakter; tidak diawali/diakhiri `-`; tanpa `--`.
   - **Diisi manual oleh admin** di form (tambah & edit). `name` boleh berubah, **`key` tidak ikut berubah** otomatis (mengganti key harus lewat form edit secara sadar, dengan peringatan).
   - **Wajib di dashboard & API**: dashboard (`/dataset/new`), API (`POST /api/v1/persons`, field `key`). Tanpa key → dashboard `?error=key`, API `400 key is required`.
   - **CLI `learn` tidak wajib `--key`**: `learn <dir>` tanpa flag tetap jalan dan key diturunkan dari nama memakai aturan backfill yang sama (`slug(name)`, bentrok `-2`/`-3`, slug kosong → `key-<8 char id>`). `--key <name>=<slug>` (berulang per person) **menimpa** hasil otomatis itu. `learn.sh` tidak perlu diubah.
   - Data lama di-backfill saat migrasi: `slug(name)`, bentrok diberi akhiran `-2`, `-3`, dst.
   - Ikut dikirim di body callback sebagai `person_key`, `server_key`, `camera_key`.
   - **Kolom `Key` tampil di datatable**: Dataset (setelah Name), CCTV servers, dan Cameras — supaya bisa diaudit tanpa membuka form edit.
10. **Halaman CCTV Callback** (`GET /cctv/servers/{id}/callbacks`): datatable read-only berisi `Created`, `Status`, `Attempts`, `Next attempt`, `Last error`, `Payload` (ringkas: jumlah wajah + nama orang), aksi **View** untuk melihat payload JSON lengkap (dialog/`<details>`), dan **Retry** per baris `failed`. Di halaman ini juga ada tombol `Retry failed` untuk server tersebut.
11. **Audit log terpusat**: satu tabel `audit_log` mencatat create/update/delete untuk **data master**: `persons`, `cctv_servers`, `cctv_cameras`, `api_keys`, `settings`. Tabel operasional (`identify_logs`, `identify_reviews`, `cctv_callbacks`, `vectors`) **tidak** dicatat.
    - Kolom: `table_name`, `table_id`, `action` (`create|update|delete`), `last_data` (JSON snapshot), `record_at`.
    - Retensi **90 hari**, dipangkas saat boot dan scheduler harian 04:00.
    - Halaman **`/audit`** (sesi): datatable read-only dengan filter `table_name` + `action`, kolom `Recorded`, `Table`, `Action`, `Record`, `Data` (View JSON).
12. **Tombol Documentation** di sidebar, tepat **di atas Logout**, membuka `/documentation`: satu halaman statis berisi cara memakai aplikasi (login, dataset, training review, playground, evaluate, API keys, origins, settings, CCTV server+kamera+callback, contoh `curl` API, troubleshooting). Tanpa tabel database; isi diperbarui manual saat fitur berubah.

## 3. Perubahan (rencana teknis)

### 3.1 Skema database (v4 → v5, aditif)

```sql
-- persons: kolom key ditambahkan (SQLite tidak bisa ADD COLUMN ... UNIQUE)
ALTER TABLE persons ADD COLUMN key VARCHAR(64) NOT NULL DEFAULT '';
-- 1) backfill dulu (Go, bukan SQL): key = slug(name), bentrok -2/-3, kosong -> key-<id8>
-- 2) baru buat unique index; kalau dibuat sebelum backfill semua baris '' dan bentrok
CREATE UNIQUE INDEX IF NOT EXISTS persons_key ON persons(key);

CREATE TABLE IF NOT EXISTS cctv_servers (
  id              VARCHAR(36) PRIMARY KEY,            -- UUIDv7
  name            VARCHAR(64) NOT NULL UNIQUE COLLATE NOCASE,
  key             VARCHAR(64) NOT NULL UNIQUE COLLATE NOCASE,
  host            VARCHAR(255) NOT NULL,
  port            INTEGER NOT NULL DEFAULT 554,
  use_credentials INTEGER NOT NULL DEFAULT 0,         -- 0 = tanpa user/password
  username        VARCHAR(64) NOT NULL DEFAULT '',
  password_enc    TEXT NOT NULL DEFAULT '',           -- AES-256-GCM, base64(nonce|ciphertext)
  callback_url    VARCHAR(512) NOT NULL DEFAULT '',
  callback_secret_enc TEXT NOT NULL DEFAULT '',
  created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS cctv_cameras (
  id            VARCHAR(36) PRIMARY KEY,              -- UUIDv7
  server_id     VARCHAR(36) NOT NULL REFERENCES cctv_servers(id) ON DELETE CASCADE,
  name          VARCHAR(64) NOT NULL,
  key           VARCHAR(64) NOT NULL COLLATE NOCASE,
  format        VARCHAR(16) NOT NULL,                 -- rtsp | rtmp | http | hls
  path          VARCHAR(255) NOT NULL DEFAULT '',     -- cctv1 | Streaming/Channels/101 | live/ch1
  url_override  VARCHAR(512) NOT NULL DEFAULT '',
  created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (server_id, name),
  UNIQUE (server_id, key)
);

CREATE TABLE IF NOT EXISTS cctv_callbacks (
  id              VARCHAR(36) PRIMARY KEY,            -- UUIDv7
  server_id       VARCHAR(36) NOT NULL REFERENCES cctv_servers(id) ON DELETE CASCADE,  -- hapus server = hapus callbacks
  camera_id       VARCHAR(36) NOT NULL DEFAULT '',    -- tanpa FK: baris `sent` tetap untuk riwayat walau kamera dihapus
  payload         TEXT NOT NULL,                      -- JSON objek (server+camera+faces[]+`photo_path` internal, tanpa base64/kredensial)
  status          VARCHAR(16) NOT NULL DEFAULT 'pending',  -- pending | sending | sent | failed
  attempts        INTEGER NOT NULL DEFAULT 0,
  last_error      TEXT NOT NULL DEFAULT '',
  next_attempt_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS audit_log (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  table_name  VARCHAR(32) NOT NULL,                   -- persons | cctv_servers | cctv_cameras | api_keys | settings
  table_id    VARCHAR(64) NOT NULL,                    -- id baris (settings: key)
  action      VARCHAR(16) NOT NULL,                    -- create | update | delete
  last_data   TEXT NOT NULL DEFAULT '',                -- JSON snapshot sesudah perubahan (delete: sebelum hapus)
  record_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS cctv_cameras_server ON cctv_cameras(server_id);
CREATE INDEX IF NOT EXISTS audit_log_record ON audit_log(record_at);
CREATE INDEX IF NOT EXISTS audit_log_table ON audit_log(table_name, action);
CREATE INDEX IF NOT EXISTS cctv_callbacks_due ON cctv_callbacks(status, next_attempt_at);
CREATE INDEX IF NOT EXISTS cctv_callbacks_created ON cctv_callbacks(created_at);
CREATE INDEX IF NOT EXISTS cctv_callbacks_camera ON cctv_callbacks(camera_id);
CREATE INDEX IF NOT EXISTS cctv_cameras_created ON cctv_cameras(created_at);
CREATE INDEX IF NOT EXISTS cctv_servers_created ON cctv_servers(created_at);
```

```mermaid
erDiagram
    persons ||--o{ vectors : "memiliki"
    persons ||--o{ identify_reviews : "kandidat review"
    persons ||--o{ identify_logs : "logged"
    api_keys ||--o{ identify_logs : "dipakai"
    identify_reviews ||--o{ identify_logs : "melahirkan"
    cctv_servers ||--o{ cctv_cameras : "memiliki"
    cctv_servers ||--o{ cctv_callbacks : "antrean callback"


    persons {
        VARCHAR(36) id PK
        VARCHAR(64) name UK "COLLATE NOCASE"
        VARCHAR(64) key UK "UNIQUE, slug untuk integrasi"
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
        VARCHAR(16) source "api | dashboard | playground | stream | cctv"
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
        VARCHAR(64) key UK "UNIQUE global, slug untuk callback"
        VARCHAR(255) host
        INTEGER port "default 554"
        INTEGER use_credentials "0 = tanpa kredensial"
        VARCHAR(64) username
        TEXT password_enc "AES-256-GCM, base64(nonce|ciphertext)"
        VARCHAR(512) callback_url "http(s) saja, boleh kosong"
        TEXT callback_secret_enc "AES-256-GCM, HMAC-SHA256 opsional"
        DATETIME created_at
    }
    cctv_callbacks {
        VARCHAR(36) id PK
        VARCHAR(36) server_id FK "ON DELETE CASCADE, tanpa camera_id FK"
        TEXT payload "JSON objek: server+camera+faces[]+photo_path"
        VARCHAR(36) camera_id "'' bila tak dikenal, tanpa FK"
        VARCHAR(16) status "pending | sending | sent | failed"
        INTEGER attempts "0..3"
        TEXT last_error
        DATETIME next_attempt_at
        DATETIME created_at
        DATETIME updated_at
    }
    cctv_cameras {
        VARCHAR(36) id PK
        VARCHAR(36) server_id FK "ON DELETE CASCADE"
        VARCHAR(64) name "UNIQUE(server_id, name), case-insensitive"
        VARCHAR(64) key "UNIQUE(server_id, key), slug untuk callback"
        VARCHAR(16) format "rtsp | rtmp | http | hls"
        VARCHAR(255) path "cctv1 | Streaming/Channels/101"
        VARCHAR(512) url_override "bila diisi dipakai apa adanya"
        DATETIME created_at
    }
    audit_log {
        INTEGER id PK
        VARCHAR(32) table_name "persons | cctv_servers | cctv_cameras | api_keys | settings"
        VARCHAR(64) table_id "id baris; settings pakai key"
        VARCHAR(16) action "create | update | delete"
        TEXT last_data "snapshot JSON"
        DATETIME record_at
    }
```

Catatan migrasi:
- `schemaVersion` 4 → **5**.
- DB baru: `createSchema()` memuat **empat** tabel baru (`cctv_servers`, `cctv_cameras`, `cctv_callbacks`, `audit_log`) + index-nya (konstanta skema diperluas; isinya menjadi definisi v5).
- DB v4 yang ada: `migrate()` mendapat cabang baru — bila `v < 5` **dan** tabel `persons` sudah ada → `CREATE TABLE IF NOT EXISTS cctv_servers/cctv_cameras/cctv_callbacks/audit_log` + index, lalu `PRAGMA user_version = 5`. **Tanpa rebuild**, data lama tidak disentuh.
- **Jebakan yang wajib ditangani**: `migrateLegacy()` (jalur v1/v3) membangun semua tabel dari konstanta skema dengan sufiks `__v4`, lalu me-rename **hanya** daftar tetap `persons, vectors, api_keys, identify_reviews, identify_logs, settings` (`store.go:308`). Kalau `schemaV5`/`createOnly` sudah memuat `cctv_servers`/`cctv_cameras`/`cctv_callbacks` tetapi daftar rename tidak diperbarui, tabel baru tertinggal sebagai `cctv_servers__v4` → aplikasi error "no such table". Wajib: masukkan kedua nama ke daftar drop/rename, **atau** buat kedua tabel baru setelah blok rename. Ditutup test migrasi dari DB v3.
- **Backfill `key`** (bagian dari migrasi v5): untuk `persons` (ALTER + unique index), dan untuk baris lama `cctv_servers`/`cctv_cameras` bila ada (tabel baru, jadi biasanya kosong). Aturan slug: lowercase, non-`[a-z0-9]` → `-`, buang `-` di ujung, maks 64; bentrok → `-2`, `-3`, dst. Bila slug kosong → `key-<8 char id>`.
- Batas ditegakkan di kode: `name` 1–64, `key` slug 1–64 (regex `^[a-z0-9]+(-[a-z0-9]+)*$`), `format` ∈ empat nilai, **`host` 1–255 tanpa skema/port/path** (hostname, IPv4, atau IPv6 tanpa bracket; tolak `://`, `/`, `@`, spasi, `?`, `#`; URL dibangun dengan `net.JoinHostPort`), `port` 1–65535, `path` ≤ 255 (tanpa `://`, tanpa garis miring di depan), `url_override` ≤ 512 dan skemanya cocok dengan `format`, `callback_url` hanya `http`/`https`.
- **Hapus kamera**: `cctv_callbacks` tidak memakai FK ke `cctv_cameras` (supaya baris `sent` tetap jadi riwayat), jadi `DeleteCamera` **wajib** menghapus baris `pending`/`sending`/`failed` dengan `camera_id` itu dalam transaksi yang sama; baris `sent` dibiarkan.

### 3.1a Settings resolusi deteksi CCTV
- Key baru di tabel `settings` (**bukan perubahan skema**, hanya baris):
  | key | default | validasi |
  |---|---|---|
  | `cctv_detect_resolution` | `640x480` | hanya `320x240`, `640x480`, `1280x720` |
- Halaman `/setting` menambah **dropdown** `CCTV detection resolution`; `saveSetting` menolak nilai lain (`?error=stream`).
- Dipakai pipeline deteksi CCTV sebagai `-vf scale=<w>:<h>` sebelum frame dideteksi; `faces[].box` tetap dikirim relatif ke `photo`/video yang dikirim ke browser (diskalakan balik).

### 3.2 Enkripsi kredensial (`internal/auth/secret.go` baru)
- `EncryptSecret(secret, plaintext string) (string, error)` dan `DecryptSecret(secret, encoded string) (string, error)`.
- Kunci: `sha256(JWT_SECRET)` (32 byte) untuk AES-256-GCM; nonce acak 12 byte per enkripsi; output `base64(nonce||ciphertext||tag)`.
- **Tolak menyimpan kredensial saat `JWT_SECRET` masih default**: bila `cfg.JWTSecret == config.DefaultJWTSecret` (`config.go:15,58`) → server dengan `use_credentials=true` ditolak (`?error=secret`, API 422 `set JWT_SECRET before storing credentials`). Server tanpa kredensial (dummy `cctv1`) tetap boleh, begitu juga dev yang menyetel `JWT_SECRET` sendiri.
- Bila `JWT_SECRET` berubah → kredensial lama tidak bisa didekripsi; **tidak** crash: `Test` pada kamera server itu mengembalikan error jelas ("credentials unreadable, re-enter password").
- Tidak ada kredensial di DTO: response hanya `has_password: true/false`.

### 3.3 Store (`internal/store/store.go`)
- `type CCTCServer struct{ ID, Key, Name, Host string; Port int; UseCredentials bool; Username, PasswordEnc, CallbackURL, CallbackSecretEnc string; CreatedAt time.Time }`
- `type Camera struct{ ID, Key, ServerID, ServerName, Name, Format, Path, URLOverride string; CreatedAt time.Time }`
- `CreateCCTCServerWithCamera(server CCTCServer, camera Camera) (serverID string, err error)` (keduanya wajib `key`) — satu transaksi; rollback bila kamera gagal (mis. nama duplikat).
- CRUD: `CreateCCTCServer`, `UpdateCCTCServer(id, key, name, host string, port int, useCredentials bool, username, passwordEnc, callbackURL, callbackSecretEnc string)`, `ListCCTCServers(page,size,q)`, `DeleteCCTCServer(id, audit bool)` (kumpulkan `photo_path` semua callback sebelum delete, lalu hapus file setelah commit), `CCTCServerByID(id)`, `CamerasByServer(serverID)`.
- `CreateCamera(camera Camera, audit bool)`, `UpdateCamera(id, key, serverID, name, format, path, urlOverride string, audit bool)`, `ListCameras(serverID string, page, size int, q string)` (join nama server, **wajib difilter server**), `CameraByID`, `DeleteCamera(id string, audit bool)`.
- `SetSettings(values map[string]string, audit bool) error` — baca nilai lama dalam transaksi, **hanya key yang berubah** yang di-`UPSERT` + dicatat audit (satu baris per key yang berubah, `table_id` = key); klik Save tanpa perubahan tidak menghasilkan audit.

**Audit** (`internal/store/audit.go`):
- `type AuditEntry struct{ ID int64; Table, TableID, Action, LastData string; RecordAt time.Time }`
- `Audit(table, tableID, action string, data any) error` — marshal `data` ke JSON (nilai `password_enc`/`callback_secret_enc`/`dashboard_password_hash`/`api_keys.hash` diganti `***`), insert satu baris. Dipanggil dari store **di dalam transaksi yang sama** dengan perubahan (rollback bersama).
- `ListAudit(page, size int, table, action string) ([]AuditEntry, int, error)` — filter `table_name`, `action`; urut `record_at DESC`.
- `PruneAudit(olderThan time.Duration) (int64, error)` — hapus `record_at < cutoff`.
- **CLI `learn` tidak menulis audit**: rebuild dataset lewat CLI bukan perubahan operasional. Implementasi yang dikunci: setiap method store yang mencatat audit menerima parameter **`audit bool`** (`CreatePerson(..., audit bool)`, `DeleteCamera(id string, audit bool)`, `SetSetting(k, v string, audit bool)`, dst.); CLI mengirim `false`, dashboard/API `true`. Insert audit memakai **transaksi yang sama** dengan perubahan → rollback bersama.
- Hook yang mencatat (jalur dashboard/API): `CreatePerson`/`UpdatePersonKey`/`RenamePerson`/`DeletePerson`, `CreateCamera`/`UpdateCamera`/`DeleteCamera`, `CreateCCTCServer*`/`UpdateCCTCServer`/`DeleteCCTCServer`, `InsertAPIKey`/`SetAPIKeyActive`/`DeleteAPIKey`, `SetSetting`, dan `SetSetting("allowed_origins", …)` dari halaman **Origins** (satu baris audit per perubahan origin).
- **Persons**: `CreatePerson(name, key, photo string, embeddings [][]byte)` (key wajib), `UpdatePersonKey(id, key string) error`, dan `key` ikut di `GetPerson`/`ListPersons`/`PersonByName` + DTO `/api/v1/persons`.
- Test: create/list/update/delete + duplikat nama **dan key** (global untuk server, per server untuk kamera) + cascade (hapus server menghapus kameranya; hapus kamera menghapus callback `pending`/`failed` miliknya, `sent` tetap).

**Outbox callback** (di `migration.go`/`store.go`, tipe di `store.go`):
- `type CCTCallback struct{ ID, ServerID, CameraID, Payload, Status, LastError string; Attempts int; NextAttemptAt, CreatedAt, UpdatedAt time.Time }`
- `EnqueueCCTCallback(id, serverID, cameraID, payload string) error` — **id (UUIDv7) dibuat dispatcher** supaya nama file `<id>.jpg` sudah ada sebelum insert; status `pending`, `attempts=0`, `next_attempt_at=CURRENT_TIMESTAMP`; `payload` memuat `photo_path` internal (bukan base64).
- `DueCCTCallbacks(now time.Time, limit int) ([]CCTCallback, error)` — `status='pending' AND next_attempt_at <= now ORDER BY next_attempt_at LIMIT ?`.
- `MarkCCTCallbackSent(id string) error` — `status='sent'`, `updated_at=CURRENT_TIMESTAMP`, **`payload` ditulis ulang tanpa `photo_path`** + `"photo_dropped": true` di level atas (bukan per elemen `faces`). **Tidak menyentuh filesystem**: worker menghapus file setelah commit.
- `ClaimCCTCallback(id string, now time.Time) (bool, error)` — `UPDATE cctv_callbacks SET status='sending', updated_at=CURRENT_TIMESTAMP WHERE id=? AND status='pending'`; return `rowsAffected == 1`.
- `ResetStaleCCTCallbacks(olderThan time.Duration) (int64, error)` — `sending` dengan `updated_at < cutoff` → `pending`.
- `MarkCCTCallbackRetry(id string, attempts int, nextAttempt time.Time, lastErr string) error` — `status='pending', attempts=?, next_attempt_at=?, last_error=?, updated_at=CURRENT_TIMESTAMP`.
- `CountCCTCallbacks() (pending, failed int, err error)` — untuk ringkasan di `/cctv` (hitung juga `sending` sebagai pending).
- `RetryFailedCCTCallbacks(serverID string) (int64, error)` — `UPDATE … WHERE status='failed' AND server_id=?` (serverID kosong = semua server).
- `RetryCCTCallback(id string) (bool, error)` — satu baris `failed` → `pending`, `attempts=0`; return `rowsAffected == 1` (untuk aksi `Retry` per baris).
- `ListCCTCallbacks(serverID string, page, size int, status, q string) ([]CCTCallback, int, error)` — untuk halaman callback; urut `created_at DESC`; filter `status` (`pending|sending|sent|failed|""` = semua) dan `q` (nama orang di payload / last_error).
- `CCTCallbackByID(id string) (CCTCallback, error)` — untuk aksi View.
- `MarkCCTCallbackFailed(id string, attempts int, lastErr string) error` — `status='failed', attempts=?, last_error=?`.
- `PruneCCTCallbacks(olderThan time.Duration) ([]string, error)` — hapus `status IN ('sent','failed') AND created_at < cutoff`, kembalikan daftar `photo_path` yang filenya wajib dihapus pemanggil (scheduler).
- `DeleteCallbacksByCamera(cameraID string) ([]string, error)` — dipanggil `DeleteCamera` dalam transaksi yang sama: hapus baris `pending`/`sending`/`failed` milik kamera itu, kembalikan `photo_path` untuk dihapus setelah commit; baris `sent` tetap.
- Test: enqueue → due → sent (file frame terhapus, payload tanpa `photo_path`); enqueue → 3x retry → failed; prune hanya menghapus sent/failed (pending tidak tersentuh) beserta filenya.

### 3.4 URL builder (`internal/api/cctv.go`)
- `cameraURL(server, camera) (string, error)`:
  - bila `camera.URLOverride != ""` → pakai itu apa adanya.
  - `rtsp` → `rtsp://[user:pass@]host:port/<path>`:
    - kredensial **hanya** disisipkan bila `server.UseCredentials` (user/pass di-escape `url.UserPassword`);
    - `path` disanitasi: buang garis miring di depan/belakang, tolak `://`, tolak kosong saat format RTSP.
    - contoh: `path=cctv1` → `rtsp://127.0.0.1:8554/cctv1`; `path=Streaming/Channels/101` → `rtsp://user:pass@192.168.1.10:554/Streaming/Channels/101`.
  - `rtmp`/`http`/`hls` **tanpa** `url_override` → error `url_override required for this format` (dipakai validasi saat simpan dan saat Test).
  - `port` server **hanya dipakai RTSP**; untuk format lain URL penuh berasal dari `url_override` sehingga port diabaikan.
  - Kredensial hanya dipakai saat membangun URL untuk ffprobe/pipeline; **tidak** pernah ditampilkan di UI (kolom URL di tabel menampilkan versi tersamarkan: `rtsp://***:***@host:554/…`; **query string ikut disamarkan** menjadi `?***` karena `url_override` bisa memuat token).

### 3.5 Handler + route (`internal/api`)
| Method | Path | Auth | Isi |
|---|---|---|---|
| GET | `/cctv` | sesi | halaman servers: tabel + form tambah (`?format=json` untuk refresh tabel) |
| GET | `/cctv/cameras?server=<id>` | sesi | tabel kamera server itu + form tambah; tanpa `?server=` hanya dropdown server (`?format=json` untuk refresh tabel) |
| GET | `/cctv/servers/{id}/cameras` | sesi | JSON `{data:[{id,key,name,format}]}` untuk dropdown kamera di Playground (tanpa HTML) |
| POST | `/cctv/servers` | sesi + origin | form server + kamera pertama (name, host, port, **use_credentials**, username, password, callback_url, callback_secret, camera_name, camera_format, **camera_path**, camera_url_override) → server+kamera dalam satu transaksi |
| GET | `/cctv/servers/{id}/edit` | sesi | form edit server (password & secret tidak ditampilkan; checkbox `Clear callback secret`, `has_password`/`has_secret`) |
| POST | `/cctv/servers/{id}/edit` | sesi + origin | simpan perubahan; password/secret kosong = tidak diubah; `use_credentials` dimatikan → kredensial dikosongkan; `clear_secret=on` → `callback_secret_enc` dikosongkan |
| POST | `/cctv/servers/{id}/delete` | sesi + origin | hentikan sesi CCTV server itu, lalu hapus server (cascade kamera + callbacks + file foto) |
| POST | `/cctv/servers/{id}/test` | sesi + origin | ffprobe ke kamera pertama server; tanpa kamera → toast `No cameras to test for this server` (tombol juga disabled) |
| GET | `/ws/stream/cctv?camera=<id>` | sesi **atau** API key (WebSocket) | streaming CCTV passthrough H264 + hasil deteksi; kamera divalidasi sebelum `answer` |
| GET | `/cctv/servers/{id}/callbacks` | sesi | halaman tabel callback server tsb (`?format=json` untuk refresh) |
| GET | `/cctv/callbacks/{id}` | sesi | payload JSON lengkap untuk aksi View — `photo_path` diganti `photo_url` (`/cctv/callbacks/{id}/photo`), **tanpa** base64 |
| GET | `/cctv/callbacks/{id}/photo` | sesi | JPEG frame dari file (`Cache-Control: no-store`); 404 bila file sudah dihapus |
| POST | `/cctv/servers/{id}/callbacks/retry` | sesi + origin | retry semua `failed` milik server itu |
| POST | `/cctv/callbacks/{id}/retry` | sesi + origin | retry satu baris `failed` |
| GET | `/audit` | sesi | halaman audit: datatable + filter `table` & `action` (`?format=json`) |
| POST | `/cctv/callbacks/retry` | sesi + origin | semua baris `failed` → `pending` (attempts=0), payload & `captured_at` tidak diubah |
| POST | `/cctv/cameras` | sesi + origin | form kamera (server_id, name, format, **path**, url_override) |
| GET | `/cctv/cameras/{id}/edit` | sesi | form edit kamera |
| POST | `/cctv/cameras/{id}/edit` | sesi + origin | simpan perubahan kamera |
| POST | `/cctv/cameras/{id}/delete` | sesi + origin | hapus kamera (+ callback `pending`/`failed` miliknya) |
| POST | `/cctv/cameras/{id}/test` | sesi + origin | ffprobe ke URL kamera |

- Validasi → redirect `?error=name|format|url|port|duplicate|key|server|credentials|secret` (`secret` = kredensial ditolak karena `JWT_SECRET` masih default).
- **Key duplikat selalu ditolak** (tidak auto-akhiran): dashboard `?error=key`, API `409 {"error":"key already exists"}`, CLI `learn` gagal dengan daftar key bentrok.
- Test kamera: `ffprobe -v error -rtsp_transport tcp -select_streams v:0 -show_entries stream=codec_name,width,height -of default=nw=1 <url>` lewat `exec.CommandContext` dengan timeout **5 detik**; sukses → toast `Camera OK: h264 1280x720`; gagal → `Camera unreachable: <stderr ringkas>`; `ffprobe` tidak ada → `ffprobe not installed on server`.
- `menuDescriptions["cctv"] = "Manage CCTV servers, their cameras, and match callbacks."`, `menuDescriptions["documentation"] = "How to use Sawang Face Recognition."`, `menuDescriptions["audit"] = "Changes to master data and settings."`

### 3.5a Halaman dokumentasi (`/documentation`)
- Route `GET /documentation` (sesi), template **statis** `views/app/documentation.html`, **tanpa** query DB dan tanpa editor (perubahan lewat commit/deploy).
- Sidebar: tombol **Documentation** di atas **Logout** (di luar `<nav>`, sejajar dengan form Logout).
- Isi (bahasa Inggris, satu halaman, gunakan `<section class="card">` + daftar bernomor, tanpa gambar eksternal):
  1. **Getting started** — login, password default, ganti password di Settings.
  2. **Dataset** — tambah person (nama + **key** slug, File/Camera), kelola vektor, edit nama/key, hapus.
  3. **Training** — review kandidat, tab Assign/New, Save/Decline, arti UNKNOWN.
  4. **Playground** — tab Identify (unggah) dan Stream (kamera browser, tanpa rekaman sesi).
  5. **Evaluate** — intra-person distance, garis threshold, state hilang saat pindah halaman.
  6. **CCTV** — buat server (name, **key**, host/port, `Use credentials` opsional — hanya bila `JWT_SECRET` disetel, callback URL + secret), tambah kamera, Test dengan ffprobe, arti pesan error; catatan bahwa selama sesi hidup password RTSP terlihat di daftar proses host (pakai host single-user/container).
  6a. **CCTV Callback** — format body (satu objek dengan array `faces`, field per wajah, `photo`), header `X-Sawang-Signature` beserta contoh verifikasi HMAC, retry 3x jeda 5 detik, halaman `/cctv/servers/{id}/callbacks` (View/Retry, filter status).
  7. **API** — `X-API-Key` lewat menu API Keys, contoh `curl` untuk `/api/v1/identify` dan `/api/v1/identify/faces`, bentuk respons.
  7a. **Audit** — apa yang dicatat (`persons`, `cctv_servers`, `cctv_cameras`, `api_keys`, `settings`), retensi 90 hari, dan cara memfilter `table`/`action` di `/audit`.
  8. **Troubleshooting** — `Camera unreachable` (cek host/port/path), `ffprobe not installed`, `credentials unreadable` (JWT_SECRET berubah).
- Tanpa JS khusus; cukup htmx nav seperti halaman lain.

### 3.6 Callback: dispatcher (enqueue) + worker (retry 3x)

**Dispatcher** (`internal/api/cctv_callback.go`, dipanggil pipeline nanti):
- `type cctvMatch struct{ CameraID, CameraKey, CameraName, PersonID, PersonKey, PersonName, Status string; Distance float64; CapturedAt time.Time; Box faceBox }`
- `type cctvPayload struct{ ServerID, ServerKey, ServerName, CameraID, CameraKey, CameraName, PhotoPath string; PhotoDropped bool; Faces []cctvMatch }` — JSON tag: `server_id`, `server_key`, `server_name`, `camera_id`, `camera_key`, `camera_name`, `photo_path` (internal, tidak pernah dikirim), `photo_dropped`, `faces`. Saat mengirim, `photo_path` dibaca → `photo` base64 ditambahkan ke body; `photo_path` tidak ikut.
- `func (s *Server) notifyCCTV(serverID string, matches []cctvMatch) error`:
  - **cooldown 10 detik per `(camera_id, person_id)`** di memori server (map dengan mutex, dibersihkan saat sesi berhenti): frame dikirim bila **minimal satu** wajah MATCH belum cooldown, dan `faces[]` tetap memuat **semua** wajah di frame (termasuk yang masih cooldown).
  - bila **tidak ada** satu pun `matches[i].Status == "MATCH"` → return nil (tidak ada baris outbox).
  - baca server; bila `callback_url` kosong → return nil.
  - potong `matches` sampai `stream_max_faces` wajah (bila lebih, catat log).
  - bangun **payload** `{server_id, server_key, server_name, camera_id, camera_key, camera_name, photo_path, faces:[…]}` tanpa kredensial; `faces` selalu array (walau 1), tiap elemen membawa `captured_at` asli; base64 `photo` baru dibentuk worker saat mengirim.
  - buat `id = uuid.NewV7()`, tulis frame JPEG ke `storage/photos/cctv/<id>.jpg` (q85, ukuran `cctv_detect_resolution`) — direktori dibuat **saat boot** (bukan lazy per request) — lalu `EnqueueCCTCallback(id, serverID, cameraID, payload)` dengan `photo_path` relatif (`photos/cctv/<id>.jpg`) — **tidak ada HTTP di sini**; payload dibekukan sehingga retry mengirim timestamp yang sama.
  - bila penulisan file gagal, tetap enqueue tanpa `photo_path` (`photo_dropped: true` di body nanti) dan log error.
  - error hanya di-log (`cctv: enqueue failed …`), tidak memblokir pemanggil.

**Format pengiriman callback (kontrak tetap)**

| Aspek | Nilai |
|---|---|
| Method | `POST` |
| URL | `cctv_servers.callback_url` (hanya `http`/`https`, dibaca saat pengiriman) |
| Header wajib | `Content-Type: application/json` |
| Header opsional | `X-Sawang-Signature: sha256=<hex>` — HMAC-SHA256 atas **body mentah** dengan `callback_secret_enc` yang didekripsi saat kirim; hanya dikirim bila secret diisi |
| Timeout | 5 detik per percobaan |
| Sukses | status **2xx** apa pun (body respons diabaikan) |
| Gagal | semua non-2xx, timeout, error jaringan |
| Body | **objek** JSON dengan array `faces` (walau 1 wajah), maksimal `settings.stream_max_faces` elemen `faces`; `photo` base64 dibentuk saat kirim dari `photo_path` (file), bukan dari DB |
| Pemicu | hanya bila minimal satu `faces[].status = "MATCH"`; frame semua-UNKNOWN tidak dikirim |
| Referensi box | piksel pada `photo` terkirim = frame deteksi (`cctv_detect_resolution`), bukan frame asli |

Contoh body (2 wajah: MATCH + UNKNOWN, `photo_dropped` tidak ada karena belum terkirim):

```json
{
  "server_id": "01a2c3d4-1111-7222-8333-444455556666",
  "server_key": "dvr-office",
  "server_name": "DVR Office",
  "camera_id": "01a2c3d4-5e6f-7a8b-9c0d-1e2f3a4b5c6d",
  "camera_key": "front-door",
  "camera_name": "Front Door",
  "photo": "data:image/jpeg;base64,/9j/4AAQSkZJRgABAQ…",
  "faces": [
    {
      "person_id": "01a2c3d4-0000-7000-8000-000000000001",
      "person_key": "raffi-ahmad",
      "person_name": "Raffi Ahmad",
      "distance": 0.312,
      "status": "MATCH",
      "captured_at": "2026-12-09T19:12:03+07:00",
      "box": { "x": 421, "y": 180, "w": 190, "h": 190 }
    },
    {
      "person_id": "",
      "person_key": "",
      "person_name": "",
      "distance": 0.641,
      "status": "UNKNOWN",
      "captured_at": "2026-12-09T19:12:03+07:00",
      "box": { "x": 980, "y": 210, "w": 150, "h": 150 }
    }
  ]
}
```

Setelah berhasil terkirim (status `sent`), payload di DB berubah menjadi:

```json
{
  "server_id": "…", "server_key": "dvr-office", "server_name": "DVR Office",
  "camera_id": "…", "camera_key": "front-door", "camera_name": "Front Door",
  "photo_dropped": true,
  "faces": [ { "person_id": "…", "person_name": "…", "distance": 0.312, "status": "MATCH", "captured_at": "…", "box": { "x": 421, "y": 180, "w": 190, "h": 190 } } ]
}
```

Aturan field:
- `server_id`/`server_key`/`server_name`: server pemilik `callback_url`, di-snapshot saat enqueue. `server_key` adalah penanda stabil lintas instalasi.
- `camera_id`/`camera_key`/`camera_name`: kamera sumber; `camera_key` stabil untuk integrasi.
- `camera_id`/`camera_name`: kamera sumber di server itu.
- `photo`: **satu foto frame penuh** (bukan crop) = frame yang dideteksi (`cctv_detect_resolution`, default 640×480); key **dihilangkan** bila frame tidak tersedia. Semua `box` memakai piksel foto ini (jadi `box` = koordinat deteksi, tanpa perlu diskalakan). Setelah `sent` → `photo` hilang, `photo_dropped: true`.
- `faces[].person_id`/`person_key`/`person_name`: **kosong** (`""`) untuk `status="UNKNOWN"`; tidak pernah `null`.
- `faces[].distance`: float 3 desimal (`vec_l2`), `0` bila belum ada kandidat.
- `faces[].status`: hanya `"MATCH"` atau `"UNKNOWN"`.
- `faces[].captured_at`: RFC3339 zona waktu server = waktu kejadian, dibekukan di payload.
- `faces[].box`: piksel pada **`photo` yang dikirim** (frame deteksi, `cctv_detect_resolution`), integer — penerima bisa langsung menggambar kotak di atas foto tanpa hitung rasio.
- Tidak ada kredensial, host, path, atau `url_override` di body.

Contoh verifikasi tanda tangan di sisi penerima (Python):

```python
body = request.get_data()
expected = hmac.new(secret.encode(), body, hashlib.sha256).hexdigest()
provided = request.headers.get("X-Sawang-Signature", "")
ok = hmac.compare_digest(provided, "sha256=" + expected)
```

**Worker** (`internal/api/cctv_worker.go`):
- `func (s *Server) startCCTVWorker(ctx context.Context)` dijalankan dari `serve` (goroutine, berhenti saat ctx selesai).
- Tick tiap **2 detik**: ambil `DueCCTCallbacks(now, 10)`, lalu kirim **paralel maksimal 4 goroutine** (semaphore) supaya target lambat tidak menahan baris lain.
- Sebelum mengirim, **klaim** baris: `ClaimCCTCallback(id, now)` → bila `false` (sudah diambil worker lain) lewati.
- Per baris terklaim: baca server dan baca file `photo_path` → `photo` base64 (bila file hilang: kirim tanpa `photo`, tambah `photo_dropped: true`); bila `callback_url` kosong → `MarkCCTCallbackFailed(id, attempts, "callback url empty")` (attempts tidak dinaikkan), log `cctv: callback skipped, url empty`, lanjut baris berikutnya.
- Bila ada URL: dekripsi `callback_secret_enc`; bila gagal → `MarkCCTCallbackFailed(id, attempts, "callback secret unreadable")` tanpa mengirim. `POST server.callback_url` dengan `http.Client{Timeout: 5s}`; HMAC bila secret diisi.
  - **2xx** → `MarkCCTCallbackSent(id)`, lalu worker menghapus file `photoPath` (gagal hapus hanya di-log).
  - **selain 2xx** (termasuk 4xx), timeout, atau error jaringan → `attempts+1`; bila `attempts < 3` → `MarkCCTCallbackRetry(id, attempts, now+5s, err)`; bila `attempts >= 3` → `MarkCCTCallbackFailed(id, attempts, err)`.
- Setiap tick juga memanggil `ResetStaleCCTCallbacks(1 * time.Minute)` agar baris `sending` dari proses yang mati tidak menggantung.
- Log ringkas tiap kegagalan (`cctv: callback failed id=… attempts=… err=…`) dan tiap sukses hanya bila recovery (`cctv: callback sent after N attempts`).
- **Tidak ada retry keempat**: `attempts` berhenti di 3, status `failed`.
- URL/secret dibaca dari server saat pengiriman (bukan disimpan di payload), jadi perubahan callback URL langsung berlaku untuk baris pending.

**Retensi**: jalur boot (`cmd/sawangfr` saat start, sama seperti log/review) dan scheduler harian 04:00 (`cmd/sawangfr/scheduler.go`) sama-sama memanggil `PruneCCTCallbacks(7*24h)` (hapus `sent`/`failed` > 7 hari beserta filenya; `pending` tidak pernah dipangkas) **dan** `PruneAudit(90*24h)` (hapus audit > 90 hari).

**Dipanggil pipeline di F10**: stream CCTV → deteksi → `matchFace` → `notifyCCTV` (cooldown) → outbox. Dispatcher + worker tetap diuji terpisah dengan `httptest.Server` sebelum wiring.

### 3.7 UI — komponen tab & Playground

**3.7a Komponen tab bergaya browser**
- `web/src/app.css`: satu set `.tabs`/`.tab` (gaya browser) menggantikan gaya garis bawah sekarang, dan **hapus** `.review-tabs`/`.review-tab`.
  ```css
  .tabs { display:flex; gap:2px; padding-left:4px; border-bottom:1px solid var(--line); }
  .tab  { border:1px solid transparent; border-bottom:0; border-radius:10px 10px 0 0;
          background:transparent; color:var(--muted); padding:9px 16px; min-height:40px;
          margin-bottom:-1px; font:inherit; font-weight:600; cursor:pointer; }
  .tab:hover:not(.is-active) { background:rgba(127,127,127,.10); }
  .tab.is-active { background:var(--panel); border-color:var(--line);
                   border-bottom-color:var(--panel); color:var(--text); }
  .tab:focus-visible { outline:none; box-shadow:0 0 0 3px rgba(47,107,255,.25); }
  ```
- `web/src/tabs.js` (baru): `initTabs(root)` generik — memasang listener pada `[data-tabs]`, memindah `is-active`, `aria-selected`, `hidden` pada `[data-panel]`; idempoten (aman `htmx:afterSwap`). Scroll: `tabindex` roving, `ArrowLeft`/`ArrowRight`/`Home`/`End` memindah fokus + aktivasi, `role="tab"`, `aria-controls`, panel `role="tabpanel"` + `aria-labelledby`. Menggantikan logika tab di `stream.js` dan `training.js`.
- Training: ganti `class="review-tab"`/`review-tabs` → `tab`/`tabs`, `data-review-tab` → `data-tab`; `training.js` tinggal memanggil `initTabs`.
- Playground: tab luar memakai `data-tabs` + `data-panel`.

**3.7b Playground: tab bertingkat WebRTC | CCTV**
- Struktur template:
  ```html
  <div class="tabs" data-tabs="identify-stream">
    <button data-tab="identify">Identify</button>
    <button data-tab="stream">Stream</button>
  </div>
  <section data-panel="identify"> … form unggah … </section>
  <section data-panel="stream">
    <div class="tabs tabs-inner" data-tabs="stream-source">
      <button data-tab="webrtc">WebRTC</button>
      <button data-tab="cctv">CCTV</button>
    </div>
    <div data-panel="webrtc"> … kontrol kamera browser (sekarang) … </div>
    <div data-panel="cctv">
      <form class="row" data-cctv-form>
        <label>Server <select name="server_id" data-cctv-server>…</select></label>
        <label>Camera <select name="camera_id" data-cctv-camera disabled>…</select></label>
        <button class="primary" type="button" data-cctv-start>Start</button>
        <button class="btn-ghost" type="button" data-cctv-stop hidden>Stop</button>
        <span class="muted" data-cctv-status></span>
      </form>
      <div class="stream-stage"><video data-cctv-video playsinline autoplay muted hidden></video><canvas data-cctv-canvas></canvas></div>
    </div>
  </section>
  ```
- `web/src/cctv-stream.js` (baru):
  - Saat `data-cctv-server` berubah → `fetch('/cctv/servers/'+id+'/cameras')` → isi dropdown kamera (kosongkan & disable bila server tanpa kamera).
  - `Start` → buka `WS /ws/stream/cctv?camera=<id>` (lihat §3.7c), kirim offer/ICE seperti mode WebRTC, terima `answer`/`ready`, pasang `srcObject` ke `<video>`, gambar box dari data channel `results` ke `<canvas>`.
  - `Stop` → tutup WS/pc + sembunyikan video.
  - Status teks: `Select a server`, `Select a camera`, `Connecting…`, `Streaming`, `Stream stopped`, `Camera unreachable`, `Stop the current stream first`.
  - **Auto-stop**: `hide`/`htmx:beforeSwap` pada panel Stream memanggil `stop()`; `pagehide` juga. Berlaku untuk kedua sumber (WebRTC & CCTV).
- Server dropdown berisi `servers` + jumlah kamera; kamera dropdown didelegasikan ke endpoint JSON terpisah `GET /cctv/servers/{id}/cameras` (tanpa `?format=json`).

**3.7c CCTV stream backend (passthrough H264)**
- Endpoint baru: `GET /ws/stream/cctv?camera=<id>` (WebSocket, sesi atau API key). Klien hanya mengirim `offer`/`ice` seperti stream browser; server memvalidasi `camera` **sebelum** mengirim `answer`, dan error (`camera not found`, `Camera unreachable`) dikirim sebagai pesan `error` di WS yang sama.
- Alur:
  1. Ambil kamera + server; bangun URL RTSP lewat `cameraURL(server, camera)`.
  2. `ffmpeg -rtsp_transport tcp -i <url> -an -c:v copy -f rtp rtp://127.0.0.1:<port>`: ffmpeg melakukan RTP payloading ke UDP loopback (port ephemeral per sesi); server membaca socket itu dan meneruskan paket apa adanya ke `TrackLocalStaticRTP` — tanpa parsing SDP, tanpa re-packetize. Socket ditutup saat Stop.
  3. Teruskan paket RTP H264 ke `TrackLocalStaticRTP` milik peer (browser menerima video langsung, tanpa decode di server).
  4. **Deteksi**: jalankan ffmpeg kedua untuk frame (decode → `scale=<cctv_detect_resolution>` → rgb24, fps `stream_fps`, maks `stream_max_faces`) → `matchFace` → data channel `results` (sama seperti kamera) → `notifyCCTV` bila ada MATCH → catat **1 baris** `identify_logs` per sesi (`source='cctv'`, `status` = status wajah pertama, `request_id` = id sesi).
  5. Sesi unik per identitas (sama seperti WebRTC); `Stop` menutup proses ffmpeg.
- Bila kamera bukan H264 → kirim WS `{"type":"error","message":"camera codec not H264"}` (tanpa transcode).
- **Kamera mati/tidak bisa dijangkau saat Start** → WS `{"type":"error","message":"Camera unreachable"}`, sesi ditutup, UI menampilkan pesan dan tombol Start kembali. **Tanpa auto-retry**; pengguna klik Start lagi setelah kamera hidup.
- Dockerfile: `ffmpeg` sudah ada di runtime stage; `libx264` tidak diperlukan karena video di-passthrough (`-c:v copy`).

### 3.8 UI — halaman CCTV, Audit, Dokumentasi
- `views/app/cctv.html` (servers): **ringkasan antrean callback** di atas tabel (`Pending: n · Failed: n`) + tombol **`Retry failed`** (POST `/cctv/callbacks/retry`), dari `CountCCTCallbacks()`, form `name`, **`key`**, `host`, `port`, checkbox **`Use credentials`** (di atas `username`, **default tidak dicentang**), `username`, `password`, `callback URL`, `callback secret`, lalu blok **First camera** (`camera_name`, `camera_format`, `camera_path`, `camera_url_override`) + datatable (`Name`, `Key`, `Host`, `Cameras`, `Callback`, `Added`, aksi **Callbacks**/Edit/Test/Delete).
  - JS kecil (`web/src/cctv.js`): checkbox `Use credentials` men-toggle `disabled` pada `username` + `password`; format kamera men-toggle `required` pada `path` vs `url_override`.
- `views/app/cctv-callbacks.html`: judul + nama server, ringkasan `Pending/Failed`, tombol `Retry failed`, **pencarian teks + dropdown status** (`All`/`Pending`/`Sent`/`Failed` → `?status=`) di toolbar datatable, datatable (`Created`, `Status`, `Attempts`, `Next attempt`, `Last error`, `Payload`, aksi `View`/`Retry`), tautan kembali ke `/cctv`.
- `views/app/cctv-cameras.html`: **pemilih server** di atas (`?server=<id>`); tanpa server → pesan `Select a server to see its cameras` + tautan ke `/cctv`. Setelah server dipilih: form (`server` terisi, `name`, **`key`**, `format`, `path`, `URL override`) + datatable (`Name`, `Key`, `Format`, `URL (masked)`, `Added`, aksi Edit/Test/Delete).
- `views/app/cctv-servers-edit.html` & `cctv-cameras-edit.html`: form edit (server tanpa kamera; kamera tanpa blok server).
- `views/app/documentation.html`: halaman panduan (§3.5a).
- `views/app/audit.html`: datatable (`Recorded`, `Table`, `Action`, `Record`, `Data` dengan aksi `View` → **pretty JSON read-only** di `<pre>`, tanpa editor), filter `table` (dropdown: all/persons/cctv_servers/cctv_cameras/api_keys/settings) dan `action` (all/create/update/delete), EmptyText `No audit entries yet.`
- Sidebar: item **Audit** setelah **Origins**, sebelum **Settings** (ikon list/clock).
- Sidebar: item **CCTV** setelah Dataset; tombol **Documentation** di atas Logout.
- CSS: hapus `.nav-group-start` beserta kelasnya di template.

### 3.9 Test
- Go: `TestSecretEncryptDecrypt` (roundtrip + salah kunci gagal), `TestCCTVCredentialsRequireSecret` (`use_credentials=true` + `JWTSecret == DefaultJWTSecret` → 422/`?error=secret`, tanpa kredensial tetap 200), `TestCCTCServerCRUD` (termasuk update, password kosong = tidak berubah, `use_credentials` dimatikan mengosongkan kredensial), `TestCameraCRUD` (+ cascade, duplikat per server), `TestCameraURLMasking` (userinfo **dan** query `?token=…` tersamarkan; error ffprobe disanitasi), `TestCameraURLBuilder` (path `cctv1` tanpa kredensial, Hikvision dengan kredensial, escaping password, override, path invalid), `TestCameraURLNoCredentials` (server `use_credentials=false` → URL tanpa `@`), `TestCCTVValidation` (nama/format/**host** ketat/port/url/duplikat + **key** slug/duplikat), `TestCCTCServerSecretEncrypted` (`callback_secret` disimpan sebagai ciphertext, `has_secret` benar, kosong saat edit = tidak berubah), `TestSlugify` (lowercase, spasi→`-`, simbol dibuang, bentrok `-2`), `TestCameraKeyPerServer` (key sama di dua server diterima, di server yang sama ditolak), `TestPersonKeyBackfill` (migrasi v5 mengisi key dari nama, bentrok diberi akhiran), `TestPersonKeyRename` (ganti nama tidak mengubah key), `TestPersonKeyDuplicate` (API 409 `key already exists`, dashboard `?error=key`), `TestPromoteRequiresKey` (promote tanpa key → 422/redirect error, dengan key → person punya key), `TestAuditOnCRUD` (create/update/delete person, termasuk origin `allowed_origins`, server, kamera, api key, setting menghasilkan baris audit dengan action & last_data benar), `TestAuditSkipsCLI` (learn tidak menulis audit), `TestCamerasJSONRoute` (`/cctv/servers/{id}/cameras` mengembalikan id/key/name/format), `TestAuditNoOperationalTables` (identify_logs/identify_reviews/cctv_callbacks/vectors tidak menghasilkan audit), `TestAuditFilter` (filter table/action), `TestAuditPrune` (> 90 hari dihapus), `TestAuditSanitized` (`password_enc`, `callback_secret_enc`, `dashboard_password_hash`, `api_keys.hash` menjadi `***` di `last_data`), `TestLearnKeyOptional` (`learn` tanpa `--key` → key dari `slug(name)`, bentrok diberi akhiran; `--key` menimpa hasil otomatis), `TestCCTVCallback` (enqueue dengan id dispatcher menghasilkan baris pending + file `<id>.jpg`, body objek dengan `faces` array, signature benar, tanpa callback_url tidak membuat baris), `TestCCTVWorkerRetry` (gagal 2x lalu sukses pada percobaan ke-3 → status `sent`, attempts 3), `TestCCTVWorkerFailed` (gagal 3x → status `failed`, tidak ada percobaan ke-4), `TestCCTVCallbackPrune` (sent/failed > 7 hari dihapus, pending tetap), `TestCCTVCallbackClaim` (dua klaim berurutan: yang kedua gagal / rowsAffected 0), `TestCCTVCallbackStaleSending` (baris `sending` > 1 menit kembali ke `pending`), `TestCCTVCallbackRetryOn4xx` (400 tetap diulang sampai 3x), `TestCCTVCallbackEmptyURL` (URL kosong → `failed`, attempts tetap 0), `TestCCTVCallbackRetryFailed` (failed → pending, attempts 0, payload/`captured_at` tidak berubah), `TestCCTVCallbackPayloadCap` (matches > `stream_max_faces` dipotong), `TestCCTVCallbackPhoto` (foto = frame deteksi ditulis ke `storage/photos/cctv/`, body keluar berisi `photo` data URI, `photo_path` tidak pernah muncul di body), `TestCCTVCallbackPhotoFileMissing` (`photo_path` ada tapi file hilang → body tanpa `photo` + `photo_dropped: true`, tidak gagal), `TestCCTVCallbackPhotoServed` (`GET /cctv/callbacks/{id}/photo` mengembalikan JPEG; 404 setelah `sent`), `TestCCTVCallbackSentByWorker` (`MarkCCTCallbackSent` mengubah payload tanpa `photo_path`; worker menghapus file setelah commit, gagal hapus hanya di-log), `TestCCTVCallbackPruneDeletesFiles` (prune menghapus baris dan filenya), `TestCCTVCallbackList` (halaman per server hanya memuat baris server itu; filter status; payload ringkas), `TestCCTVCallbackView` (JSON per id memuat `photo_url` dan **tidak** memuat base64/`photo_path`), `TestCCTVCallbackRetryOne` (satu baris failed → pending), `TestCCTVCallbackPhotoDropped` (setelah `sent`, payload tanpa `photo_path` dan `photo_dropped: true` di level atas), `TestCCTVCallbackServerCascade` (hapus server menghapus kamera + callbacks termasuk pending), `TestCCTVCallbackCameraDelete` (hapus kamera menghapus callback `pending`/`failed` miliknya, baris `sent` kamera itu tetap ada), `TestCCTVCallbackFilterStatus` (filter `?status=` hanya mengembalikan status itu), `TestCCTVPageRequiresServer` (tanpa `?server=` tidak ada tabel; dengan server hanya kamera server itu), `TestDatasetShowsKeyColumn` (kolom Key muncul di datatable Dataset), `TestCCTVDetectResolutionSetting` (validasi dropdown `320x240|640x480|1280x720`, default 640x480), `TestTabsRender` (markup tab memakai `data-tabs`/`data-panel`, `aria-selected` benar, `role=tab`/`tabpanel` + `aria-controls`), `TestTabsKeyboard` (ArrowLeft/Right/Home/End memindah fokus + panel; Vitest/jsdom), `TestCCTVStreamURLBuilder` (URL RTSP dari camera+server dipakai untuk ffmpeg), `TestCCTVStreamCodecGuard` (kodec non-H264 → pesan error, tanpa transcode), `TestCCTVStreamSessionLimit` (sesi kedua ditolak dengan `Stop the current stream first`), `TestCCTVStreamLogOnce` (satu baris `identify_logs` per sesi, `source='cctv'`, `request_id` = id sesi), `TestCCTVStreamUnreachable` (kamera mati → `Camera unreachable`, tanpa retry), `TestCCTVCallbackRequiresMatch` (frame hanya UNKNOWN → tidak ada baris outbox; frame MATCH+UNKNOWN → 1 baris dengan 2 `faces`), `TestCCTVCallbackCooldown` (wajah sama 3 frame beruntun → 1 baris; 2 orang berbeda → 2 baris; setelah 10s wajah sama boleh lagi), `TestCCTVCallbackWorkerParallel` (4 target lambat diproses bersamaan: total waktu < 4x timeout), `TestCCTVCallbackBoxScaled` (box = koordinat pada frame deteksi/photo, bukan koordinat frame asli kamera), `TestMigrateV4ToV5` dan `TestMigrateV3ToV5` (tabel lama utuh, tabel CCTV ada dan tidak bersufiks `__v4`, `user_version=5`).
- E2E: `/cctv` aksi `Callbacks` membuka `/cctv/servers/{id}/callbacks` dan hanya memuat baris server itu; klik `View` menampilkan JSON payload; `/documentation` terbuka dari sidebar dan memuat judul bagian utama; sidebar memuat CCTV; `/cctv` tambah server, `/cctv/cameras` tambah kamera; URL tersamarkan (tidak ada password di HTML); Test menghasilkan toast (OK/unreachable keduanya diterima); Delete kamera & server; assert tidak ada `nav-group-start` dan `marginTop` semua item = 0.

```mermaid
flowchart TD
    F0["F0 — Pisahkan migrasi ke migration.go"] --> F1["F1 — Skema v5: cctv_servers + cctv_cameras, migrasi aditif, test"]
    F1 --> F2["F2 — auth: AES-GCM Encrypt/DecryptSecret + test"]
    F2 --> F3["F3 — Store CRUD server & kamera (cascade) + test"]
    F3 --> F4["F4 — Handler/route /cctv + URL builder + validasi"]
    F4 --> F5["F5 — Callback outbox + worker retry 3x + prune"]
    F4 --> F6["F6 — Template cctv + cctv-cameras + edit + Test/Delete"]
    F6 --> F7["F7 — Sidebar: CCTV + Documentation, hapus nav-group-start"]
    F7 --> F7a["F7a — Halaman /documentation"]
    F5 --> F8["F8 — E2E + verifikasi penuh + snapshot + commit"]
    F7a --> F9["F9 — Tab gaya browser"]
    F8a["F8a — Audit log + /audit"]
    F8b["F8b — CLI learn --key"]
    F1 --> F8a
    F3 --> F8b
    F8a --> F8
    F8b --> F8
    F9 --> F10["F10 — Playground CCTV stream"]
    F10 --> F8

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F0,F1,F2,F3,F4,F5,F6,F7,F7a,F8a,F8b,F9,F10,F8 todo
```

### 3.10 Pekerjaan pendukung: pisahkan kode migrasi ke `internal/store/migration.go`

- Saat ini seluruh kode skema+migrasi berada di `internal/store/store.go`: `schemaVersion` (baris 18), `schemaV4` (124–180), `migrate()` (106–122), `createSchema()` (182–195), `migrateLegacy()` (197–340) — bercampur dengan CRUD (persons, vectors, reviews, api_keys, logs, settings, 342–1058).
- Pekerjaan CCTV (F1) akan mengubah **tepat** bagian itu (schemaVersion 5, tabel baru, daftar rename di `migrateLegacy`). Memisahkan dulu membuat perubahan itu terkonsentrasi di satu file.

Rencana pemisahan:
1. Buat `internal/store/migration.go` (package `store`) berisi: `schemaVersion`, konstanta skema (`schemaV5` setelah F1; sementara tetap `schemaV4`), `migrate()`, `createSchema()`, `migrateLegacy()`.
   - **Rename** `internal/store/migrate_v4_test.go` → `internal/store/migration_test.go` (isi tetap sama; hanya nama file yang mengikuti nama file sumbernya).
2. `internal/store/store.go` hanya menyisakan tipe, `Open`, `Close`, dan CRUD; tidak ada `CREATE TABLE`/`PRAGMA`.
3. Tidak ada perubahan perilaku: isi fungsi dipindah apa adanya (tanpa refactor tambahan); test migrasi dipindah nama menjadi `migration_test.go` dengan isi tidak diubah.
4. Verifikasi: `go build ./...`, `make test`, `./test.sh` 9/9; diff harus menunjukkan pemindahan (bukan penulisan ulang) — fungsi identik sebelum/sesudah.
5. Urutan: dikerjakan **sebelum F1** agar F1 menyentuh satu file saja.

## 4. Fase

**Urutan lintas bagian: §7 (G0–G10) → §8 (H0–H6, refactor SOLID) → fase CCTV di bawah ini** — §7 tidak menyentuh skema, dan semaphore/EXIF yang ditambahkannya sudah dipakai jalur CCTV; §8 menyiapkan struktur file sebelum CCTV menambah file baru. **Satu fase = satu commit** (`feat(api): G3 ...`, `refactor(api): H2 ...`, `feat(cctv): F4 ...`).

- [ ] F0 — Pisahkan kode migrasi ke `internal/store/migration.go` (`schemaVersion`, konstanta skema, `migrate`, `createSchema`, `migrateLegacy`); rename `migrate_v4_test.go` → `migration_test.go`; **hapus direktori kosong `internal/dashboard/{static,templates}`**; `store.go` tinggal tipe + `Open`/`Close` + CRUD; tanpa perubahan perilaku
- [ ] F1 — Skema v5 (+ `key` pada persons/server/cameras, `audit_log`, backfill slug) + settings `cctv_detect_resolution`: `cctv_servers` + `cctv_cameras` + `cctv_callbacks` (FK cascade), migrasi aditif v4→v5, **perbaiki daftar drop/rename di `migrateLegacy()`**, index, `TestMigrateV4ToV5` + `TestMigrateV3ToV5` + `TestPersonKeyBackfill`
- [ ] F2 — `internal/auth/secret.go`: AES-256-GCM `EncryptSecret`/`DecryptSecret` (kunci `sha256(JWT_SECRET)`), test roundtrip + kunci salah
- [ ] F3 — Store: `key` di CreatePerson/UpdatePerson & CRUD CCTV (wajib, unik), `UpdatePersonKey`, `PATCH /api/v1/person/{id}` menerima `key` + `dto.Person.Key` + test 409/422 slug, `audit bool` di method yang mencatat audit, `CreateCCTCServerWithCamera` (transaksi), CRUD server & kamera termasuk **Update** (`UpdateCCTCServer`, `UpdateCamera`), `ListCameras` join nama server, `DeleteCallbacksByCamera` + `RetryCCTCallback`, cascade delete (server → kamera + callbacks; kamera → callback `pending`/`failed` + file), test
- [ ] F4 — `api.go`/`handlers.go`: route `/cctv*` (list, create, edit, delete, test, **callbacks list/view/photo/retry**, cameras **wajib `?server=`**), validasi (`?error=…`), `menuDescriptions["cctv"]`, URL builder (`path`, kredensial opsional) + masking, auto-stop sesi CCTV saat kamera/server dihapus + test
- [ ] F5 — `cctv_callback.go` (tulis frame ke `storage/photos/cctv/` + enqueue outbox dengan `photo_path`) + `cctv_worker.go` (tick 2s, baca file → `photo` base64 saat kirim, klaim CAS `pending`→`sending`, reset stale 1 menit, retry 3x jeda 5s untuk semua non-2xx, HMAC opsional, timeout 5s per percobaan) + store method outbox (`Claim/ResetStale/Mark*/Count/List/Retry/Prune`) + prune 7 hari di boot **dan** scheduler (baris + file); test `httptest`
- [ ] F6 — Template: form **key** (person, server, kamera) + `cctv.html` (servers, ringkasan `Pending/Failed` + `Retry failed`, form tambah + kamera pertama, checkbox `Use credentials`, aksi **Callbacks**/Edit/Test/Delete) + `cctv-cameras.html` + `cctv-callbacks.html` (pencarian + filter status, View dengan `<img src="/cctv/callbacks/{id}/photo">`, tanpa base64) + dua form edit + `web/src/cctv.js`; tautan antar halaman
- [ ] F7 — `layouts/app.html` + `app.css`: menu CCTV setelah Dataset, **menu Audit setelah Origins**, **tombol Documentation di atas Logout**, hapus `nav-group-start` (template + CSS)
- [ ] F7a — Halaman `/documentation`: route + template statis `views/app/documentation.html` (panduan §3.5a) + `menuDescriptions["documentation"]`
- [ ] F9 — Tab bergaya browser: `app.css` (`.tabs`/`.tab` baru, hapus `.review-tabs`/`.review-tab`) + `web/src/tabs.js` generik; Training & Playground memakai `data-tabs`/`data-panel`
- [ ] F10 — Playground CCTV: tab bertingkat `WebRTC | CCTV`, dropdown server→kamera (`GET /cctv/servers/{id}/cameras`), `web/src/cctv-stream.js` (auto-stop, satu sesi total), endpoint `GET /ws/stream/cctv` (ffmpeg passthrough H264 → pion, deteksi pada `cctv_detect_resolution`, `source='cctv'`, `notifyCCTV` (cooldown 10s per kamera+person), **`captureReviews` sama seperti stream browser**; cek `exec.LookPath("ffmpeg")`/`ffprobe` saat boot di-log sebagai peringatan)
- [ ] F8a — Audit: tabel `audit_log` + `internal/store/audit.go` (Audit/ListAudit/PruneAudit) + parameter `audit bool` di CRUD master (insert dalam transaksi yang sama, CLI `false`) + `SetSettings(map, audit)` satu transaksi yang hanya mencatat key berubah + halaman `/audit` (filter table/action, View JSON) + prune 90 hari di boot dan scheduler 04:00
- [ ] F8b — CLI `learn --key name=slug` **opsional** (fallback `slug(name)`, `--key` menimpa) + test; `learn.sh` **tidak** diubah
- [ ] F8 — `make web`, `make build`, `make test`, `./test.sh` 9/9, `make e2e`, screenshot `/playground` (tab WebRTC & CCTV), `/training` (tab), `/cctv`, `/cctv/cameras`, form edit, `/documentation` 1280px (light+dark), revisi `WALKTHROUGHS.md`, arsip PLAN, commit

## 5. Risiko
1. **Kredensial tersimpan**: enkripsi kunci dari `JWT_SECRET`, dan **penyimpanan kredensial ditolak selama `JWT_SECRET` masih `DefaultJWTSecret`** (dev tanpa env). Bila secret berubah, kredensial lama tidak terbaca → pesan jelas + admin menimpa password. Tidak ada jalur dekripsi tanpa secret.
2. **SSRF**: `callback_url` dan `host` diisi admin dan server melakukan request keluar. Mitigasi: hanya `http`/`https` untuk callback, hanya skema kamera yang dikenal, dashboard sesi tunggal, `127.0.0.1` sengaja diizinkan (dummy RTSP).
3. **Test menggantung**: `exec.CommandContext` + timeout 5 detik, `Kill` saat timeout.
4. **Migrasi**: menambah jalur aditif harus **tidak** memicu `migrateLegacy()` untuk DB v4; kalau salah, data bisa ter-rebuild. Ditutup `TestMigrateV4ToV5`.
4a. **`migrateLegacy()` daftar rename tetap**: tabel baru (`cctv_servers`, `cctv_cameras`) harus ikut di drop/rename atau dibuat setelah rename, kalau tidak DB v1/v3 akan berakhir dengan tabel `*__v4` dan aplikasi error. Ditutup `TestMigrateV3ToV5` (data lama utuh + tabel CCTV ada).
5. **Cascade**: hapus server menghapus kamera **dan semua baris `cctv_callbacks`** (termasuk `pending`). Dialog konfirmasi menyebut jumlah kamera + jumlah callback yang ikut terhapus.
6. **Callback membanjiri target**: worker mengambil maksimal 10 baris per tick dan mengirimnya paralel (maks 4); dispatcher memakai **cooldown 10 detik per `(camera, person)`** sehingga orang yang berdiri lama tidak menghasilkan puluhan callback. Throttle per kamera global belum ada — tambahkan bila masih terlalu ramai.
6a. **Outbox menumpuk**: bila backend tujuan mati permanen, baris `failed` tetap tersimpan hingga 7 hari. Mitigasi: prune harian + tampilkan jumlah `pending`/`failed` di halaman `/cctv` (opsional, ditunda bila tidak perlu).
6b. **Dua worker paralel**: diklaim dengan CAS (`pending` → `sending`). Baris `sending` yang menggantung > 1 menit dikembalikan ke `pending`; risiko sisa: callback bisa terkirim dua kali bila proses mati tepat setelah POST berhasil (at-least-once) → penerima sebaiknya idempoten.
6o3. **Audit menambah tulis per operasi**: satu baris `audit_log` per create/update/delete; `last_data` menyimpan snapshot JSON (bisa memuat data pribadi). Mitigasi: hanya tabel master, retensi 90 hari, dan **disanitasi**: `password_enc`, `callback_secret_enc`, `dashboard_password_hash`, serta `api_keys.hash` diganti `***`.
6o3a. **Tanpa kolom `actor`**: audit tidak bisa membedakan perubahan dari dashboard, API, atau CLI. Diterima demi menyimpan signature store tetap sederhana. Bila nanti perlu, tambahkan kolom `actor` + parameter context.
6o5. **Operator harus mengingat key**: key wajib di dashboard, API, dan promote sehingga alur cepat jadi lebih lambat; **CLI `learn` dikecualikan** (key otomatis dari slug). Diterima karena integrasi butuh penanda stabil.
6o4. **CLI `--key` opsional**: `learn` tanpa flag tetap jalan dengan key otomatis dari `slug(name)` (bentrok `-2`, slug kosong `key-<8 char id>`); `--key name=slug` menimpa. Tidak ada breaking untuk `learn.sh` maupun skrip pihak ketiga. Konsekuensi: key hasil learn bisa berbeda dari yang diinginkan dan **tidak** bisa diubah massal — perbaikan lewat form edit/API per person.
6o2. **Tanpa batas sesi global**: bila dashboard dipakai banyak orang sekaligus, CPU bisa penuh. Dicatat sebagai batasan; bila perlu, tambahkan `max_stream_sessions` di settings.
6o1. **`camera_key` tidak unik global**: aplikasi sebelah wajib mencocokkan `(server_key, camera_key)`, bukan `camera_key` saja. Didokumentasikan di `/documentation`.
6o. **`key` diisi manual**: salah ketik/duplikat akan ditolak (`?error=key`), tetapi key yang berubah setelah integrasi berjalan akan memutus pencocokan di aplikasi sebelah. Mitigasi: kolom key diberi keterangan "used by integrations, changing it breaks matching", dan rename `name` tidak menyentuh `key`.
6p. **Backfill slug**: nama yang sama setelah slug (mis. "Raffi A." dan "raffi-a") menghasilkan `-2`; admin bisa memperbaiki lewat edit.
6l. **Resolusi deteksi CCTV lebih kecil dari kamera**: wajah jauh/kecil bisa terlewat pada `320x240`. Mitigasi: default `640x480`, bisa dinaikkan ke `1280x720` lewat dropdown Setting (CPU naik).
6m. **Auto-stop saat pindah tab**: stream berhenti dan harus Start lagi. Diterima sebagai keputusan (menghindari sesi menggantung).
6n. **Satu sesi total**: pengguna yang ingin berpindah sumber harus Stop dulu (pesan jelas `Stop the current stream first`).
6p1. **Kamera CCTV tidak auto-reconnect**: bila jaringan putus di tengah sesi, video berhenti dan pengguna harus Start ulang. Diterima (sederhana, tanpa state reconnection).
6j. **CCTV passthrough hanya H264**: kamera H265/MJPEG tidak bisa diputar tanpa transcode (ditolak dengan pesan jelas). Dummy kita H264, jadi jalur ini teruji.
6k. **Dua proses ffmpeg per sesi CCTV** (satu passthrough RTP, satu decode untuk deteksi) → CPU + memori naik. Mitigasi: sesi unik per identitas, `stream_fps` & `stream_max_faces` dari settings, `Stop` membunuh keduanya.
6h. **Frame tanpa MATCH tidak dilaporkan**: orang tak dikenal di CCTV tidak pernah muncul di callback (keputusan produk). Bila nanti perlu, tambahkan opsi per server `notify_unknown`.
6i. **`box` vs frame asli**: koordinat mengacu ke `photo` yang sudah diskalakan; integrator yang memakai frame asli harus menghitung rasio sendiri (`box * frameWidth / photoWidth`).
6g. **Hapus server menghapus callback `pending`**: event yang belum terkirim hilang permanen tanpa jejak. Mitigasi: dialog konfirmasi menyebut jumlah callback terdampak, dan halaman callback menampilkan `Pending` sehingga admin melihat sebelum menghapus.
6f. **Foto ikut terkirim**: `photo` = satu foto penuh frame (base64) membuat body ~20–60 KB per kejadian dan **data biometrik keluar dari server** ke endpoint milik admin. Foto **tidak** disimpan sebagai base64 di DB: payload hanya memuat `photo_path`, file-nya di `storage/photos/cctv/` dan dihapus saat `sent`/prune. Mitigasi: foto memakai frame deteksi (bukan 1080p), `faces` maksimal `stream_max_faces`, callback hanya dikirim bila `callback_url` diisi. Endpoint penerima diperlakukan sebagai sistem tepercaya.
6d. **Payload dipotong ke `stream_max_faces`**: kejadian dengan wajah lebih banyak kehilangan sebagian di callback (tercatat di log). Bila butuh semua, naikkan setting (maks 20).
6e. **`Retry failed` mengirim ulang semua baris gagal sekaligus**: bisa membanjiri backend tujuan saat tombol ditekan. Mitigasi: worker tetap memproses 10 baris per tick dengan jeda 5 detik antar percobaan.
6c. **Retry untuk 4xx**: semua non-2xx diulang 3x. Konsekuensi: error permanen (400/404) memakan 3 x 5 detik + jeda. Diterima karena aturannya paling sederhana.
7. **`ffprobe` tidak ada** di host tertentu → toast jelas, bukan 500.
8. **Masking URL**: pastikan password **dan query string** tidak bocor lewat HTML, JSON datatable, log ffprobe, atau pesan error (`url.Error` bisa memuat URL lengkap → harus disanitasi sebelum ditampilkan; `?token=…` disamarkan `?***`).
9. **Dua halaman**: menambah kamera butuh server yang sudah ada. Bila belum ada server, halaman `/cctv/cameras` menampilkan pesan + tautan ke `/cctv`, dan form tambah kamera disembunyikan.
10. **`url_override` untuk RTMP/HTTP/HLS**: pengguna harus tahu URL lengkap; validasi menolak skema yang tidak cocok dengan `format`.
11. **`Use credentials` dimatikan**: kredensial lama dibuang permanen (tidak ada undo). Mitigasi: konfirmasi kecil di form edit saat mematikan checkbox bila sebelumnya aktif.
12. **`path` bebas**: pengguna bisa salah isi (mis. menyalin URL penuh). Mitigasi: validasi menolak nilai yang memuat `://`, dan membantu normalisasi (buang `/` di depan/belakang).
13. **Halaman dokumentasi cepat basi**: isinya manual. Mitigasi: sebut sebagai bagian DoD — setiap fitur UI berubah, perbarui bagian terkait di `/documentation`.
14. **Pemindahan kode migrasi + rename test**: `migrate_v4_test.go` → `migration_test.go`; isi test tidak diubah, hanya nama file, agar sejajar dengan `migration.go`. Risiko salah salin/ubah isi saat memindah. Mitigasi: pindah apa adanya, `git diff` hanya menambah/menghapus file, test migrasi lama tidak diubah, dan `./test.sh` 9/9 sebagai bukti tidak ada regresi data.
15. **Password RTSP terlihat di `ps`**: F10 menjalankan ffmpeg dengan URL `rtsp://user:pass@host` sebagai argumen, sehingga user OS lain di host yang sama bisa membacanya lewat `ps`/`/proc` selama sesi hidup. Mitigasi: host single-user/container, log & pesan error tetap disanitasi (risiko 8), dan tidak ada kredensial di DTO/HTML. Tidak ada cara menyembunyikan argv ffmpeg tanpa mengganti pipeline.

## 6. Pertanyaan terbuka
Tidak ada; semua pertanyaan sudah dijawab dan keputusannya tercatat di §2, §3, §6.1, §7.6, dan §8.6.

### 6.1 Keputusan yang mengikat
1. **Kredensial disimpan per server**, bukan per kamera (dan boleh kosong). Kamera hanya membawa `path` (dan `url_override` bila perlu). Satu DVR = satu akun.
2. **`callback_secret` opsional dan terenkripsi** (kolom `callback_secret_enc`, AES-256-GCM dengan kunci yang sama seperti password). Bila diisi, dispatcher mengirim header `X-Sawang-Signature: sha256=<hex hmac-sha256(secret, body)>`; bila kosong, callback dikirim tanpa header itu. UI hanya menampilkan `has_secret: true/false`; penghapusan lewat checkbox **`Clear callback secret`** (field kosong = pertahankan).
3. **Test pada baris server menguji kamera pertama** server tersebut (satu probe cukup membuktikan host + kredensial). Kamera lain punya tombol Test sendiri per baris.
4. **Callback body = satu objek** dengan `faces` array (multi-face), walau hanya satu wajah. Bukan array di level atas.
5. **Retry 3x dengan jeda 5 detik** lewat tabel outbox `cctv_callbacks`: `pending → sending → sent` bila 2xx; **semua non-2xx** (termasuk 4xx), timeout, dan error jaringan menaikkan `attempts` sampai 3 lalu `failed`. Tidak ada percobaan ke-4, tidak memblokir pipeline.
5a. **Baris `sent`/`failed` dipangkas setelah 7 hari** oleh jalur boot + scheduler harian 04:00 (file `photos/cctv/` ikut dihapus); baris `pending` tidak pernah dipangkas.
5b. **Klaim CAS**: worker mengubah `pending` → `sending` dengan `WHERE status='pending'`; hanya pemenang klaim yang mengirim. Baris `sending` > 1 menit dikembalikan ke `pending`.
5c. **Ringkasan antrean tampil di `/cctv`**: `Pending: n · Failed: n` + tombol `Retry failed` dari `CountCCTCallbacks()` (`sending` dihitung pending).
5d. **`captured_at` dibekukan di payload** saat enqueue = waktu deteksi+match; retry otomatis maupun retry manual mengirim timestamp yang sama.
5e. **Jumlah wajah per callback dibatasi `settings.stream_max_faces`** (1–20, default 3), bukan angka baru.
5f. **`callback_url` kosong saat pengiriman** → langsung `failed` (`last_error='callback url empty'`), `attempts` tidak dinaikkan.
5g. **Retry manual** mengembalikan semua `failed` → `pending` (attempts=0) tanpa mengubah payload.
5h. **Body callback = satu objek**: `server_key`/`server_id`/`server_name`, `camera_key`/`camera_id`/`camera_name`, `photo` (foto **penuh** = frame deteksi, JPEG q85, base64 dibentuk saat kirim), `faces[]`. Bukan array di level atas.
5h0. **Foto di DB = path, bukan base64**: `identify_reviews.photo_path` (sudah ada) dan `cctv_callbacks.payload.photo_path` menyimpan nama file di `storage/photos/`; base64 hanya dibentuk di response API/callback, sedangkan dashboard menyajikan file langsung (`/media/{id}`, `/cctv/callbacks/{id}/photo`).
5h1. **`faces[]`** berisi `person_id`, `person_key`, `person_name`, `distance`, `status`, `captured_at`, `box`; maksimal `stream_max_faces`; `""` (bukan `null`) untuk UNKNOWN.
5h2. **Pemicu callback: minimal satu MATCH.** Frame yang hanya berisi UNKNOWN tidak dikirim; UNKNOWN hanya ikut sebagai pelengkap pada frame yang punya MATCH.
5h3. **`box` mengacu ke `photo` terkirim** (bukan frame asli), supaya penerima bisa menggambar langsung. `photo` adalah **frame penuh**, bukan crop.
5h4. **`photo` = frame yang sama dengan frame deteksi** (`cctv_detect_resolution`), bukan frame resolusi lebih tinggi. Satu decode saja: CPU hemat dan `box` tidak perlu diskalakan. File disimpan `storage/photos/cctv/<callback-id>.jpg`.
5h6. **Log CCTV 1 baris per sesi**: `source='cctv'`, `status` = status wajah pertama yang terdeteksi, `person_id` + `distance` = wajah pertama itu (NULL/0 bila UNKNOWN), `request_id` = id sesi (sama dengan baris log server), `request`/`response` **NULL** seperti stream browser; `identify_logs` tidak ditulis per sampel.
5h6a. **Wajah CCTV ikut antrean review**: `captureReviews` dipanggil dengan aturan yang sama seperti stream browser (`internal/api/stream.go:521`), termasuk throttle 1 menit per person (`persons.last_insert_review_at`); kandidat muncul di `/training` seperti sumber lain.
5h7. **Kamera offline saat Start = error sekali**: WS `Camera unreachable`, sesi ditutup, tanpa auto-retry; pengguna menekan Start lagi.
5h5. **Tanpa opsi UNKNOWN**: callback tetap hanya dikirim bila ada minimal satu MATCH (tidak ada switch `notify_unknown` pada PLAN ini).
5i. **Isi Documentation = template statis** `views/app/documentation.html`; perubahan lewat commit/deploy, tanpa tabel atau editor.
5j. **UI antrean callback cukup ringkasan** (`Pending: n · Failed: n` + `Retry failed`) di `/cctv`.
5k. **Halaman CCTV Callback per server** dibuka dari aksi baris `Callbacks`; datatable read-only + `View` payload + `Retry` per baris. `View` menampilkan JSON tanpa base64: `photo_path` diganti `photo_url` dan gambar dirender dari `GET /cctv/callbacks/{id}/photo`, tidak di datatable.
5m. **Hapus server = hapus kamera + semua callback** (FK CASCADE), termasuk `pending`; dialog konfirmasi menyebut jumlah keduanya.
5n. **Foto dihapus setelah `sent`**: file `storage/photos/cctv/<id>.jpg` dihapus, `photo_path` dibuang dari payload, `"photo_dropped": true` di level atas. Baris `pending`/`failed` tetap menyimpan file agar retry identik; prune membersihkan sisa file.
5o. **Tabel callback punya filter status** (`?status=pending|sent|failed`) di samping pencarian teks.
5o1. **Retensi adalah konstanta**: audit 90 hari, callback `sent`/`failed` 7 hari — bukan setting, tidak ada field baru di form Setting.
5o2. **Audit memakai `audit bool` di signature store** dan insert dalam transaksi yang sama; CLI `learn` mengirim `false`. Settings disimpan lewat `SetSettings(map, audit)`: satu transaksi, hanya key yang nilainya berubah yang dicatat.
5o3. **Hapus kamera/saat sesi live**: sesi CCTV yang memakai kamera itu dihentikan (WS ditutup, ffmpeg dimatikan) sebelum baris dihapus.
5o4. **`host` divalidasi ketat tanpa DNS**: hostname/IPv4/IPv6 tanpa bracket, tanpa skema/port/path; URL dibangun `net.JoinHostPort`.
5o5. **`callback_secret` terenkripsi** (`callback_secret_enc`), UI hanya `has_secret`; checkbox `Clear callback secret` mengosongkannya, field kosong = pertahankan.
5o6. **Perubahan origin diaudit** sebagai `settings` (`table_id='allowed_origins'`).
5o7. **Restore memakai `PRAGMA user_version`**: DB lebih baru dari `schemaVersion` binary ditolak; DB lebih lama dibiarkan ke `migrate()`.
5o8. **Secret callback tak terbaca = gagal**: bila `DecryptSecret` gagal (mis. `JWT_SECRET` berganti), worker menandai baris `failed` dengan `last_error='callback secret unreadable'` tanpa mengirim.
5o9. **`identify_faces_total` dihitung per wajah** yang diproses (bukan per request).
5o10. **Cooldown callback 10 detik per `(camera_id, person_id)`** di memori dispatcher; frame dikirim bila minimal satu wajah MATCH belum cooldown, tetapi `faces[]` tetap memuat semua wajah di frame.
5o14. **PATCH person membalas `200` + `dto.Person`** (bentuk sama dengan GET).
5o15. **Tab memakai pola WAI-ARIA**: `role=tab`/`tabpanel`, roving tabindex, `ArrowLeft`/`ArrowRight`/`Home`/`End`.
5o11. **Worker mengirim paralel maksimal 4** baris terklaim per tick (timeout 5s per percobaan tetap).
5o12. **Masking URL ikut menyamarkan query string** (`?***`) selain userinfo, termasuk di pesan error ffprobe.
5o13. **ffmpeg/ffprobe dicek saat boot** dengan `exec.LookPath` dan hasilnya di-log sebagai peringatan; aplikasi tetap jalan, error detail muncul di Test/Start.
5o17. **`/ws/stream/cctv?camera=<id>`**: kamera dipilih lewat query param; klien mengirim `offer`/`ice` seperti stream browser, server memvalidasi kamera sebelum `answer`.
5o18. **Passthrough H264 memakai UDP loopback**: ffmpeg `-f rtp rtp://127.0.0.1:<port>` → server baca socket → `TrackLocalStaticRTP`; tanpa parsing SDP/re-packetize, socket ditutup saat Stop.
5o19. **Callback aktif di F10** (bukan PLAN terpisah): deteksi CCTV yang MATCH memanggil `notifyCCTV`.
5o20. **Store tidak menghapus file**: `MarkCCTCallbackSent(id)` hanya DB; worker menghapus `photo_path` setelah commit (konsisten dengan `PruneCCTCallbacks`).
5o16. **`storage/photos/cctv/` dibuat saat boot**: `store.Open` (atau wiring) menambahkan direktori itu bersama `database/`, `photos/`, `models/`; dispatcher tidak bergantung pada `MkdirAll` per kejadian.
5r. **Stream bertingkat**: tab luar `Identify | Stream`; di dalam `Stream` ada `WebRTC | CCTV`.
5s. **CCTV diputar lewat WebRTC passthrough H264** (`ffmpeg -c:v copy` → pion), bukan transcode; codec non-H264 ditolak dengan pesan.
5t. **CCTV tetap dideteksi**: box/nama digambar di canvas, MATCH memicu `notifyCCTV`, dan `identify_logs` dicatat `source='cctv'` (1 baris/sesi).
5u. **Kontrol CCTV**: dropdown Server → dropdown Camera (disabled sampai server dipilih) → `Start`/`Stop`; dropdown disabled saat streaming.
5v. **Auto-stop**: pindah tab atau meninggalkan halaman menghentikan stream (WS/pc ditutup, ffmpeg dimatikan).
5w. **Satu sesi stream total per identitas** (WebRTC atau CCTV); sumber kedua ditolak dengan `Stop the current stream first`.
5y. **`key` (slug) pada person, server, kamera**: format `^[a-z0-9]+(-[a-z0-9]+)*$`, 1–64 char, **wajib diisi admin** di form tambah.
5y0. **Uniqueness**: `persons.key` unik **global**; `cctv_servers.key` unik **global**; `cctv_cameras.key` unik **per server** (`UNIQUE(server_id, key)`) sehingga dua DVR boleh punya `front-door`. Penerima callback mencocokkan pasangan `(server_key, camera_key)`.
5y3. **Wajib di kedua jalur**: dashboard dan `POST /api/v1/persons` (field `key`). Tanpa key → dashboard `?error=key`, API `400 key is required`.
5y4. **Key bisa diubah** di form edit, dengan peringatan `Changing the key breaks existing integrations.`
5z. **Rename `name` tidak mengubah `key`**; key hanya berubah bila admin mengubahnya sendiri di form edit.
5z1. **Backfill saat migrasi v5**: `key = slug(name)` untuk data lama, bentrok diberi akhiran `-2`, `-3`; slug kosong → `key-<8 char id>`.
5z11. **Promote review wajib `key`**: form `+ New person` punya field `name` + `key`; duplikat ditolak.
5z12. **Key duplikat tidak pernah auto-akhiran**: dashboard `?error=key`, API `409 key already exists`, CLI gagal menyebut key bentrok.
5z13. **Kartu review menampilkan `key` person** (bukan hanya nama).
5z6. **CLI `learn` opsional `--key <name>=<slug>`** (berulang per person). Tanpa flag, key diturunkan dari `slug(name)` dengan aturan backfill 5z1; `--key` menimpa. `learn.sh` tidak diubah.
5z7. **Satu tabel `audit_log` untuk semua data master** (`persons`, `cctv_servers`, `cctv_cameras`, `api_keys`, `settings`): kolom `table_name`, `table_id`, `action` (`create|update|delete`), `last_data` (JSON snapshot **sesudah** perubahan; untuk `delete` = sebelum hapus), `record_at`. **Tidak ada `prev_data`** — halaman `/audit` menampilkan snapshot itu apa adanya (pretty JSON), tanpa diff. Tabel operasional tidak dicatat.
5z8. **Retensi audit 90 hari** + halaman `/audit` dengan filter `table` dan `action`; `last_data` disanitasi: `password_enc`, `callback_secret_enc`, `dashboard_password_hash`, dan `api_keys.hash` diganti `***`.
5z9a. **Dua route kamera**: HTML `/cctv/cameras?server=<id>`, JSON dropdown `/cctv/servers/{id}/cameras`.
5z9b. **CLI `learn` tidak menulis audit**; hanya dashboard & API.
5z9c. **Menu Audit** di sidebar setelah Origins, sebelum Settings.
5z9. **`audit_log` tanpa kolom `actor`** (tidak membedakan dashboard/API/CLI) — signature store tetap sederhana.
5z10. **Documentation memuat bagian Audit** (apa yang dicatat, retensi, filter).
5z10a. **Login/logout tidak dicatat** di audit; hanya CRUD data master.
5z10b. **Aksi `Retry` callback tidak dicatat** di audit (tabel operasional).
5z10c. **`View` audit menampilkan pretty JSON read-only** (`<pre>`), tanpa editor/tabel key-value.
5z3. **Kolom `Key` tampil di datatable** Dataset, CCTV servers, dan Cameras (monospace, setelah Name).
5z4. **`/cctv/cameras` wajib pilih server**: tanpa `?server=` tidak ada tabel, hanya dropdown + pesan. Tabel hanya memuat kamera server itu.
5z5. **Batas sesi stream hanya per identitas** (tidak ada batas global pada PLAN ini); dicatat sebagai utang bila nanti multi-user.
5z2. **Key wajib di body callback**: `server_key`, `camera_key`, `person_key` (`""` untuk UNKNOWN) — dipakai aplikasi sebelah untuk mencocokkan data.
5x. **`cctv_detect_resolution`** (settings, dropdown `320x240`/`640x480`/`1280x720`, default `640x480`) mengatur resolusi frame untuk deteksi CCTV; `box` diskalakan ke ukuran photo yang dikirim.
5p. **Documentation memuat kontrak callback** (format body, `X-Sawang-Signature` + contoh verifikasi, retry, halaman callback).
5q. **Tab bergaya browser** (Chrome-like) dipakai untuk semua komponen tab: satu `.tabs`/`.tab` di `app.css` + `web/src/tabs.js` generik; `.review-tabs`/`.review-tab` dihapus.
5l. **Format pengiriman callback** mengikuti tabel kontrak di §3.6 (method, header, timeout, body) — tidak boleh ditambah field tanpa memperbarui bagian itu.
6. **Kredensial tidak pernah keluar**: tidak ada di DTO/JSON/HTML/log; kolom URL di tabel disamarkan (`rtsp://***:***@host:554/...`).
7. **Edit tersedia** untuk server dan kamera. Pada form edit server, `password` kosong berarti **tidak diubah** (form tidak pernah menampilkan nilai lama).
8. **Nama kamera unik per server** (`UNIQUE (server_id, name)`), bukan unik global; nama server tetap unik global.
9. **Callback aktif di F10**: stream CCTV → deteksi → `matchFace` → `notifyCCTV` (cooldown 10s per kamera+person) → outbox. Dispatcher + worker diuji `httptest` sebelum wiring.
10. **Dua halaman terpisah**: `/cctv` (servers) dan `/cctv/cameras` (cameras). Tidak ada dua datatable dalam satu halaman, sehingga `page`/`per_page`/`q`/`format=json` tetap standar.
11. **URL non-RTSP wajib `url_override`**: RTMP/HTTP/HLS tidak dibangun otomatis; menyimpan tanpa override ditolak `?error=url`.
12. **Password bisa dikosongkan**: lewat `Use credentials` yang dimatikan (lihat #16); password kosong tanpa mematikan checkbox berarti tidak diubah.
13. **Tambah server wajib menyertakan kamera pertama** (satu transaksi). Edit server **tidak** menyentuh kamera. Tujuannya: setiap server baru langsung bisa di-Test.
14. **`port` hanya untuk RTSP**; RTMP/HTTP/HLS memakai `url_override` apa adanya (port server diabaikan).
15. **Test server tanpa kamera**: tombol disabled + toast `No cameras to test for this server` bila tetap dipanggil (mis. server lama setelah kameranya dihapus).
16. **Kredensial opsional**: checkbox `Use credentials` di atas `username`. Tidak dicentang → `username`/`password` disabled di form dan dikosongkan di DB; URL dibangun tanpa `user:pass@`. Ini menggantikan checkbox `clear_password` sebelumnya.
16a. **Default checkbox = tidak dicentang** pada form tambah server (dan `use_credentials` default `0` di DB). Server Hikvision yang butuh akun: admin mencentangnya manual.
17. **Kamera menyimpan `path` bebas**, bukan `channel` bernomor. URL RTSP = `rtsp://[user:pass@]host:port/<path>`; default form `Streaming/Channels/101`, dummy `cctv1` juga sah.
18. **Tombol Documentation di atas Logout** → halaman statis `/documentation` (sesi), berisi panduan pemakaian; tanpa tabel database.

## 7. Bagian lanjutan — audit gap API/keamanan (dari branch lama `jefripunza/Planning`)

Bagian ini **tidak menggantikan** §1–§6 (Menu CCTV). Ia menambahkan pekerjaan yang masih benar-benar terbuka di `master` (`8c4f055`), hasil audit kode, bukan rencana dari salinan branch lama.

**Urutan & penomoran**: bagian ini dikerjakan **lebih dulu** daripada §4 (CCTV). Fasenya bernama **G0–G10** (bukan F0–F10) supaya perintah seperti `kerjakan G3 PLAN.md` tidak ambigu dengan F0–F8 CCTV.

### 7.1 Yang sudah ada di master (jangan dikerjakan ulang)

| Hal | Bukti di master |
|---|---|
| Sistem model/training head dihapus | `internal/train` tidak ada; `api_test.go:278-282` menguji endpoint model/train → 404 |
| Training = review kandidat | `identify_reviews` (`store.go:148`), `pageTraining` (`handlers.go:1469`), `POST /training/review/{id}` |
| Rename/edit person di dashboard | `POST /dataset/{id}/edit` (`api.go:293`), `store.RenamePerson` (`store.go:467`) |
| Menu Evaluate & jarak per person | `GET /evaluate` (`handlers.go:875`), `GET /api/v1/person/{id}/distances` |
| CORS sudah mengizinkan `PATCH` | `api.go:492` |
| `TRUSTED_PROXIES` di-parse jadi CIDR | `config.go:46` (`TrustedProxyNets`) |
| Rate limit login/identify | `handlers.go:162`, `api.go:830` |

### 7.1a Yang **dilewati** dari PLAN lama (dan alasannya)

| Item PLAN lama | Status | Alasan |
|---|---|---|
| Bongkar sistem model (drop `models`, hapus `model_version`, `internal/train`, `POST /train`, `/model/{id}/activate`) | **sudah selesai** di master (`8c4f055`) | tabel `models` dan `internal/train` tidak ada; test 404 untuk endpoint lama |
| Training = komparasi manual + tabel `comparisons` + chart FAR/FRR | **dilewati** | master sudah punya Training berbasis review (`identify_reviews`: approve/reject/assign/promote). Dua alur Training akan bertabrakan; kalibrasi FAR/FRR tidak dibuat |
| `vectors.photo` + foto per vektor | **dilewati** | review kandidat sudah menyimpan foto di `storage/photos/tmp`; kebijakan foto tidak diubah |
| `PUT /api/v1/person/{id}` | diganti **`PATCH`** | CORS master sudah mengizinkan `PATCH` (`api.go:492`) dan `PATCH /api-keys/{id}` jadi konvensi |
| `make backup`/`restore` sebelum migrasi CCTV | dipindah ke **G8** | relevan untuk deploy; bukan prasyarat migrasi, jadi tidak mengubah urutan |
| Migrasi `schemaVersion 1→2`, `identify_log` (singular) | **usang** | master sudah `schemaVersion = 4`, `identify_logs`, dan tidak ada `models` |

### 7.2 Tujuan bagian ini

1. API person lengkap: detail + rename (bukan hanya dashboard).
2. Verifikasi 1:1 `POST /api/v1/verify` dengan ambang sendiri (`verify_threshold`).
3. Dua config yang masih mati benar-benar bekerja: `MAX_CONCURRENT_IDENTIFY` (semaphore) dan `TRUSTED_PROXIES` (X-Forwarded-For).
4. Upload konsisten: batas piksel berlaku di semua jalur, EXIF auto-orient diterapkan.
5. Operasional & keamanan yang masih kosong: security header, metrics lengkap, backup/restore, equalisasi waktu login.

Bukan tujuan bagian ini:
- mengulang §1–§6 (CCTV);
- **enroll dari Playground**, mode `verify` berbasis `person_id`, API `/api/v1/comparisons`;
- downscale foto, agregasi per person/centroid, ANN `vec0`, pembersihan `rateLimiter.hits`;
- API review di `/api/v1`;
- `docker build` (di luar mesin ini);
- **tiga utang kecil yang sengaja ditunda** (dicatat, tidak dikerjakan pada siklus ini): setting `page_size` dipakai sebagai default paginasi API (`api.go:774`) dan diisi ke template (`handlers.go:980`) tetapi **tidak** punya field di `web/public/templates/views/app/setting.html` serta `PageSize` tidak dirender template mana pun → hanya bisa diubah lewat DB; `data["Version"] = "dev"` hardcoded di `internal/api/handlers.go:983` (banner memakai `buildVersion()`); `savePassword` (`handlers.go:1068`) tidak memverifikasi password lama dan tanpa rate limit.

### 7.3 Perubahan per area

Tidak ada perubahan skema di bagian ini (ambang `verify_threshold` hidup di tabel `settings`; tidak ada DDL baru), jadi ERD §3.1 tetap berlaku apa adanya.

**Catatan aset**: `models/` (package `models` + `*.dat` dlib) **tetap** — itu aset `go-face`, bukan sistem model. Jangan dihapus saat beres-beres.

**G0 — prasyarat: `make swagger` (docs/ gitignored).** `docs/` tidak di-commit (`.gitignore:12`) padahal `internal/api/api.go:32` meng-import `_ "sawang-face-recognition/docs"`; clone bersih gagal `go build ./...` sebelum `make swagger`. Langkah: jalankan `make swagger` sebelum `make build`/`make test` pertama, dan regenerasi sebelum commit terakhir (§7 G10).

**G1 — detail + rename person di API.** `GET /api/v1/person/{id}` → `getPerson` (DTO `dto.Person`, 404 via `store.ErrNotFound`). `PATCH /api/v1/person/{id}` body JSON `{"name": "..."}` → `patchPerson` memakai `store.RenamePerson` (`store.go:467`); validasi sama dengan dashboard (`trim`, 1..64); cek `PersonByName` dulu → 409, kecuali hasilnya person yang sama (rename kapitalisasi); pelanggaran `UNIQUE COLLATE NOCASE` dipetakan ke 409, bukan 500. **`key` tidak ikut di G1**: kolom `persons.key` baru ada di F1, jadi `PATCH key`, `dto.Person.Key`, dan test-nya dikerjakan di **F3** (lihat §7.6 #22). `PATCH` dipilih karena CORS master sudah memuat `PATCH` (`api.go:492`) dan `PATCH /api-keys/{id}` sudah jadi konvensi. Respons `PATCH` = `200` + `dto.Person` hasil akhir (bentuk sama dengan `GET`), bukan 204. Swagger: `@Router /person/{id} [get]` + `[patch]`.

**G2 — `POST /api/v1/verify` + `verify_threshold`.** Handler menerima multipart `image1` + `image2`, masing-masing wajib tepat satu wajah (422), menghitung jarak euclidean dua descriptor, membandingkan dengan ambang dari `settings.verify_threshold` (default `0.45`, validasi `0.1 < v ≤ 1` seperti `saveSetting` master). **Rate limit memakai limiter identify yang sudah ada**: `s.limiter.allow("id:"+clientIP(r), identify_rate_limit_per_min)` (`api.go:829,867`), tanpa setting baru. Response DTO baru `Verify{match, distance, threshold}` (200). **Stateless**: tidak menulis `identify_logs`, `identify_reviews`, foto, atau file. Tidak butuh model (master tidak punya model). Field setting baru di `/setting` (`Threshold` sudah ada di `handlers.go:977`, tambah baris `VerifyThreshold`).

**G3 — semaphore + batas piksel seragam.** `config.MaxConcurrentID` (`config.go:42`) saat ini tidak dipakai; tambahkan `sem chan struct{}` di `Server`, `acquire(ctx)` blocking terhadap `r.Context()` (bukan 429; rate limit tetap alat anti-abuse), no-op bila `<= 0`. **Dipanggil setelah auth + rate limit tetapi sebelum `readUpload`** (body 10 MiB tidak menumpuk saat deteksi lambat). Dipasang di `identify` (`api.go:826`), `identifyFaces` (`api.go:864`), dan `verify`. Jalur upload (`readUpload`) diberi satu helper validasi yang menegakkan `maxPixels` 40 MP (`api.go:44`): sekarang hanya `embedUpload` (`api.go:702`) yang memeriksanya, sedangkan `identify`, `identifyFaces`, dan `playgroundSubmit` (`handlers.go:1187`) tidak → gambar >40 MP ditolak **400** `image is too large` sebelum `face.Detect*`.

**G4 — `TRUSTED_PROXIES` benar-benar dipakai.** `clientIP` (`api.go:564`) hanya `RemoteAddr`. Ubah: bila `RemoteAddr` ada di `cfg.TrustedProxyNets`, telusuri `X-Forwarded-For` dari **kanan** dan berhenti di hop pertama yang tidak tepercaya; kosong = perilaku sekarang. Ini yang membuat rate limit login/identify benar di belakang reverse proxy (sekarang semua klien berbagi satu IP proxy).

**G5 — EXIF auto-orient.** Master tidak menangani EXIF (`grep Exif|Orientation` kosong) padahal `box` dijanjikan dalam piksel gambar asli. Tambah `internal/media` (pure Go, parse APP1/IFD0 manual tanpa dependency baru) + `Normalize(raw) (jpeg, w, h, err)` yang memutar 90/180/270; `face.DecodeBytes`/`DecodeFile`, `identify`, `identifyFaces`, dan `captureReviews`/`normalizedJPEGs` memakai hasil normalisasi supaya `width`/`height`/`box` konsisten. Foto & vektor lama **tidak** dinormalisasi ulang (vektor immutable) — dicatat sebagai risiko: foto ber-EXIF yang di-enroll sebelum G5 bisa tidak cocok lagi dan harus di-enroll ulang manual. Dataset ber-EXIF bisa menghasilkan vektor berbeda → jalankan `./learn.sh` + `./test.sh` dan laporkan hasilnya (target 9/9).

**G6 — security header.** Belum ada CSP/nosniff/Referrer-Policy/HSTS (grep kosong) padahal aturan `AGENTS.md` no. 11. Tambah middleware global: `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`, `Strict-Transport-Security` saat HTTPS. `/swagger/` diberi CSP longgar per-path (Swagger UI butuh inline style); halaman lain tetap ketat. **Prasyarat: dua atribut `style="..."` di `web/public/templates/views/app/playground.html:35,38`** (rasio foto + koordinat face box) harus dipindah ke JS (`data-x/y/w/h`, lalu `el.style.left = …`) karena atribut inline diblokir `style-src 'self'`. Setelah itu grep `style="` di `web/public/templates` harus kosong.

**G7 — metrics lengkap.** `/metrics` sekarang hanya memuat counter ad-hoc (`api_auth_failed_total`, `login_failed_total`, `person_enrolled_total`, `identify_rate_limited_total`, `identify_total`, `identify_status_*`). Tambah `http_requests_total{method,route,code}` di middleware logging (route dari `r.Pattern`, fallback `other` supaya tidak meledak kardinalitas oleh ID), `identify_faces_total` yang dihitung **per wajah**, dan `db_errors_total` yang di-increment **di package store** (satu helper/hook error query; `store` menerima `domain.Metrics` saat wiring, nil = tanpa hitung) supaya jalur dashboard, API, dan worker CCTV semuanya terhitung. Tambahkan assertion E2E bahwa `/ws/stream` dan `/ws/dashboard` tetap tersambung di bawah CSP `connect-src 'self'` (CSP3 mencakup ws/wss same-origin); browser lama dicatat sebagai risiko, CSP tidak dilonggarkan. Tetap tanpa library baru.

**G8 — backup/restore.** Prosedur di `README.md:86-90` masih manual. Tambah `store.Snapshot(dest)` (`VACUUM INTO` literal ter-escape) + `sawangfr backup [dir]` (default `storage/backup/<RFC3339>/`, isi **`face.db` + `photos/` saja** — `models/` dilewati seluruhnya karena aset dlib sudah `go:embed`, `os.CopyFS`) dan `sawangfr restore <dir> [--force]` (menolak bila `storage/` berisi tanpa `--force` **dan menolak bila `GET /healthz` di `PORT` merespons**; setelah menyalin, buka DB dan tolak bila `PRAGMA user_version` > `schemaVersion` binary — DB lebih lama dibiarkan ke `migrate()`; `face.db-wal`/`face.db-shm` dihapus sebelum menyalin; dijalankan sebelum `store.Open`). Backup diizinkan saat server hidup (VACUUM INTO aman; artefak write-once) dengan peringatan bila healthcheck `PORT` merespons. Guard container: `backup`/`restore` diizinkan (bukan mode test). `Makefile`: `backup: build` dan `restore: build` (target menerima `DIR=<path>` untuk restore).

**G9 — equalisasi waktu login.** `loginSubmit` (`handlers.go:162`) membalas segera saat password salah. Jalankan bcrypt terhadap hash dummy di `internal/auth` supaya dua jalur gagal berdurasi setara (tanpa `time.Sleep`).

**G10 — dokumentasi & verifikasi.** `AGENTS.md` diperbarui bila ada aturan yang terdampak (endpoint baru, `verify_threshold`), `README.md` bagian backup diganti perintah baru, dan swagger diregenerasi dengan pemeriksaan: `/swagger/index.html` **tidak** memuat endpoint model/train, tetapi memuat `/verify` serta `GET/PATCH /person/{id}`.

Test hygiene: PLAN lama meminta menghapus `time.Sleep` di `api_test.go:344`; **sudah tidak ada** `time.Sleep` di seluruh `*_test.go` pada master (diverifikasi), jadi tidak ada pekerjaan di sini — cukup dijaga agar tidak muncul lagi.

Verifikasi akhir: `make build`, `make test`, `./test.sh` 9/9, `make e2e` dari `storage/` kosong (port 5051), lalu commit dengan stage eksplisit.

### 7.4 Fase

- [ ] G0 — jalankan `make swagger` (docs/ gitignored) supaya `make build`/`make test` bisa jalan; regenerasi sebelum commit akhir (G10).
- [ ] G1 — `getPerson` + `patchPerson` (PATCH `name`; `key` dipindah ke F3 karena kolomnya baru ada di F1) + swagger; test `httptest`: 401, 404, 409 (nama duplikat), 422 (kosong/`>64`/JSON rusak), 200 detail, 200 rename lalu `GET` menampilkan nama baru.
- [ ] G2 — `dto.Verify` + `thresholdVerify` + handler + route + swagger; limiter identify dipakai ulang; test: MATCH, NO_MATCH, 422 (0/2 wajah), 400 (>40 MP), 401, 429 (setting limit = 1). Field `verify_threshold` di `/setting` + test simpan valid/invalid.
- [ ] G3 — `sem` + `acquire` (sebelum `readUpload`) di 3 handler (test `MaxConcurrentID=1` dengan channel, tanpa `time.Sleep`) + helper upload bersama (`maxPixels` di identify/identifyFaces/playground) + test 400.
- [ ] G4 — `clientIP` XFF (kanan→kiri, hanya dari `TrustedProxyNets`) + unit test: tanpa env, remote tepercaya, remote tidak tepercaya.
- [ ] G5 — `internal/media` (EXIF + orient) + unit test orientasi 1/3/6/8; `face.DecodeBytes`/`DecodeFile` + identify/identifyFaces/review memakai `Normalize`; test konsistensi `width`/`height`/`box`; `./learn.sh` + `./test.sh` dilaporkan (9/9).
- [ ] G6 — pindahkan `style="..."` di `playground.html` ke JS, lalu middleware security header + test (CSP global `style-src 'self'`, CSP longgar hanya `/swagger/`, HSTS hanya HTTPS). **Revisi snapshot**: klaim "CSP ketat" di `WALKTHROUGHS.md` §7.2 baru benar setelah fase ini (sebelumnya tidak ada header sama sekali di kode).
- [ ] G7 — `http_requests_total` (middleware) + `identify_faces_total` + `db_errors_total` (di-increment di package store); test `/metrics` memuat ketiganya dan tidak memuat nama person.
- [ ] G8 — `Snapshot` + `backup`/`restore` + `make backup`/`make restore` (depend `build`); isi backup **hanya** `face.db` + `photos/` (`models/` dilewati seluruhnya); test DB hasil backup bisa dibuka & berisi data, `models/` tidak ikut, guard `--force` menolak storage berisi, `restore` ditolak saat `/healthz` di `PORT` merespons, `restore` menolak DB dengan `user_version` > `schemaVersion`, `backup`/`restore` diizinkan di container.
- [ ] G9 — dummy bcrypt di jalur gagal + test dua jalur gagal berdurasi sebanding.
- [ ] G10 — `AGENTS.md`/`README.md`/swagger/e2e diperbarui; `make build`, `make test`, `./test.sh` 9/9, `make e2e` hijau; commit `feat(api): ...` dengan stage eksplisit.

```mermaid
flowchart TD
  G0[G0 make swagger prasyarat] --> G1[G1 detail + PATCH rename person]
  G1 --> G10[G10 docs + swagger + verifikasi]
  G2[G2 /verify + verify_threshold] --> G3[G3 semaphore + maxPixels]
  G2 --> G10
  G3 --> G5[G5 EXIF auto-orient]
  G4[G4 TRUSTED_PROXIES XFF] --> G10
  G5 --> G10
  G6[G6 security headers] --> G10
  G7[G7 metrics lengkap] --> G10
  G8[G8 backup + restore] --> G10
  G9[G9 equalisasi waktu login] --> G10
  classDef todo fill:#fff3cd,stroke:#b8860b
  class G0,G1,G2,G3,G4,G5,G6,G7,G8,G9,G10 todo
```

### 7.5 Risiko

1. **`maxPixels` di identify = perubahan perilaku**: klien yang selama ini mengirim gambar >40 MP akan mendapat 400. Dicatat di rilis note; pesan error dibuat jelas.
2. **Semaphore blocking** menahan request saat deteksi lambat. Mitigasi: binding `r.Context()`, dan `MAX_CONCURRENT_IDENTIFY` kosong/`0` = tanpa batas (perilaku sekarang, tanpa regresi).
3. **EXIF mengubah vektor dataset**: foto ber-orientasi menghasilkan embedding berbeda. Mitigasi: G5 mewajibkan `./learn.sh` + `./test.sh`; kalau 9/9 turun, G5 ditahan dan dilaporkan sebelum lanjut. **Vektor lama tidak dinormalisasi ulang** (vektor immutable) — foto ber-EXIF yang di-enroll sebelum G5 bisa gagal cocok dan harus di-enroll ulang manual.
4. **`TRUSTED_PROXIES` salah konfigurasi** membuat IP klien bisa dipalsukan via `X-Forwarded-For` (rate limit bisa diakali). Mitigasi: default kosong, hanya hop tepercaya dipercaya, entri invalid diabaikan.
5. **CSP bisa merusak UI** bila ada inline style/script baru. Mitigasi: hanya `/swagger/` yang dilonggarkan, halaman lain `'self'`; e2e + screenshot 1280px/390px sebagai bukti.
6. **`VACUUM INTO` butuh ruang disk** sebesar DB dan bisa gagal saat disk penuh; error harus jelas, bukan sukses palsu.
7a. **`docs/` gitignored**: clone bersih tidak bisa `go build ./...` sebelum `make swagger` (import `_ "sawang-face-recognition/docs"` di `internal/api/api.go:32`). Mitigasi: G0 dijadikan langkah pertama, dan dicatat di README.
7. **Restore bersifat destruktif**: menimpa `storage/`. Mitigasi: `--force`, dijalankan sebelum `store.Open`, tidak pernah dipanggil otomatis oleh server.
8. **`PATCH` rename memutus referensi nama di luar sistem** (laporan/CSV); `id` dan `created_at` tidak berubah. Key integrasi (`key`) tidak ikut berubah.
10. **Urutan lintas bagian dilanggar**: kalau CCTV (§4) dikerjakan lebih dulu, fase F3/F5 (semaphore, EXIF) akan menyentuh jalur upload yang sama dengan F4/F10 CCTV → konflik dan verifikasi ganda. Mitigasi: §7 (G0–G10) diselesaikan dan diarsipkan dulu; CCTV baru dimulai setelah `PLAN.md` hanya memuat §1–§6.
9. **Foto per vektor tidak relevan di sini**: master menyimpan foto kandidat review di `storage/photos/tmp`; bagian ini tidak mengubah kebijakan foto.

### 7.6 Keputusan yang mengikat (bagian ini)

1. **Rename person di API memakai `PATCH`** (konsisten dengan `PATCH /api-keys/{id}` dan CORS master), bukan `PUT`.
2. **`verify_threshold` terpisah dari `match_threshold`**, default `0.45`, dan rekomendasi angkanya hanya ditampilkan (tidak pernah ditulis otomatis).
3. **`/verify` stateless**: tidak menulis `identify_logs`, `identify_reviews`, atau file; tidak memakai review pipeline.
4. **`MAX_CONCURRENT_IDENTIFY` kosong/`0` = tanpa batas**.
5. **Gambar >40 MP ditolak 400** di semua jalur upload (enroll, identify, identifyFaces, playground, verify).
6. **EXIF mirror (tag 2/4/5/7) diperlakukan sebagai rotasi setara** (`shortcut:` comment di kode; upgrade kalau ada keluhan).
7. **Backup default `storage/backup/<RFC3339>/`**, isinya `face.db` + `photos/` saja (`models/` dilewati karena sudah `go:embed`); restore memakai `--force` dan dijalankan sebelum `store.Open`, serta **ditolak bila healthcheck `/healthz` merespons** (server harus dimatikan dulu).
8. **Security header global, pengecualian hanya `/swagger/`**; CSP `style-src 'self'` dipertahankan sehingga overlay box Playground dipindah ke JS (tanpa `'unsafe-inline'`).
9. **`http_requests_total` memakai `r.Pattern`**, bukan path mentah (hindari kardinalitas).
10. **Login equalisasi memakai bcrypt dummy**, bukan `time.Sleep`.
11. **Tidak ada tabel `comparisons` / komparasi manual**: Training tetap berbasis review. Item itu dari PLAN lama yang sudah digantikan.
12. **`make swagger` adalah prasyarat build** selama `docs/` masih gitignored; dicatat di README/AGENTS bila belum.
13. **Package `models/` tetap** (aset dlib `go-face`), bukan bagian sistem model yang dibongkar.
14. **Tidak ada pekerjaan `time.Sleep`**: master sudah bersih dari `time.Sleep` di test; aturan "jangan pakai time.Sleep" cukup dijaga.
15. **Urutan & penomoran**: §7 (G0–G10) → §8 (H0–H6) → §4 CCTV (F0–F8). Perintah eksekusi menyebut huruf fasenya (`kerjakan G3 PLAN.md`, `kerjakan H2 PLAN.md`).
16. **`/verify` memakai limiter identify** (`id:` + `clientIP`, `identify_rate_limit_per_min`), bukan setting rate limit baru.
17. **Vektor lama tidak dinormalisasi ulang** setelah EXIF: hanya jalur baru (enroll/identify/review) yang memakai `Normalize`; vektor lama dibiarkan, re-enroll manual bila perlu.
18. **Satu fase = satu commit** untuk §4 maupun §7; jangan menggabungkan beberapa fase dalam satu commit.
19. **Kredensial CCTV hanya disimpan bila `JWT_SECRET` ≠ `DefaultJWTSecret`** — dev tanpa env menolak `use_credentials=true`; server tanpa kredensial tetap boleh.
20. **`PATCH /api/v1/person/{id}` menerima `name` dan/atau `key`** (minimal satu), dengan validasi & 409/422 yang sama seperti create.
22. **`PATCH` key dan `dto.Person.Key` dikerjakan di F3**, bukan G1: kolom `persons.key` baru dibuat F1, sedangkan G1 berjalan sebelum F.
21. **Password RTSP terlihat di `ps`**: diterima sebagai batasan (host single-user/container), dicatat di README/`/documentation`; tidak ada mekanisme menyembunyikan argv.

### 7.7 Revisi `WALKTHROUGHS.md` yang tertunda (JANGAN diedit manual)

`WALKTHROUGHS.md` hanya direvisi oleh fase yang mengeksekusi pekerjaannya, bukan oleh prompt revisi PLAN. Empat ketidakcocokan yang ditemukan saat audit PLAN dicatat di sini dan wajib dibereskan pada fase terkait:

| Klaim sekarang (salah) | Kenyataan repo | Dibereskan di |
|---|---|---|
| `internal/media/` disebut sebagai helper path foto (§2.2 diagram, §6.9) | Paket itu **tidak ada** (baru akan dibuat G5) | G5 (buat paket) + H5 (revisi §2.2/§6.9) |
| `internal/api/` berisi `static/` dan `templates/` (§6.9) | Keduanya **tidak ada**; template & aset asli di `web/public/` | H5 (revisi §6.9) |
| `docs/` = “hasil swag init (di-commit)” (§6.9) | `/docs` ada di `.gitignore`, **0 file terlacak**; dibuat dengan `make swagger` | G10 (revisi §6.9) |
| “Security default aman: … CSP ketat …” (§7.2) | **Tidak ada** header CSP/nosniff/HSTS di kode | G6 (revisi §7.2) |
| `identify_logs.source` = `api \| dashboard \| playground` (§3 ERD) | Kode juga menulis `source='stream'` (`internal/api/stream.go:546`) | F10 (tambah `cctv`) + H5 (revisi §3) |
| “Jumlah test saat ini: **48 fungsi** Go” (§6.8) | **59 fungsi** (`grep -c '^func Test'` atas 10 file test), dan rincian 48 itu sendiri berjumlah 50 | H5 (revisi §6.8; rincian per fase dicatat H1/H2) |
| “Tanpa person → pesan ‘Belum ada person’” (§6.5b) | UI berbahasa Inggris: tombol `Add person` (`web/public/templates/views/app/evaluate.html:7`) | H5 (revisi §6.5b) |

Aturan: revisi tetap memakai bentuk snapshot poin 1–7, tanpa entri bertanggal, dan wajib lolos R1–R5.

## 8. Refactor arsitektur SOLID (satu topik = satu file)

Bagian ini **tidak mengubah perilaku** dan **tidak menyentuh skema** (`schemaVersion` tetap seperti hasil §4 F1). Tujuannya hanya struktur: layer nyata + file per topik. Dikerjakan **setelah §7 (G0–G10)**, **sebelum §4 CCTV (F0–F8)**, supaya file baru CCTV langsung lahir di struktur baru.

### 8.1 Konteks

- Kondisi sekarang: `internal/api/handlers.go` **1600 baris / 70 func**, `internal/api/api.go` **938 / 53**, `internal/store/store.go` **1058 / 44**. Tidak ada `internal/domain` maupun `internal/usecase` (dikonfirmasi `WALKTHROUGHS.md` §2.2), padahal `AGENTS.md` bagian "Arsitektur (SOLID)" menggambarkannya.
- Handler saat ini memanggil `store`/`face` langsung; DTO di `internal/api/dto`.
- Tidak ada import cycle yang menghalangi: `api` sudah hanya bergantung ke `store`, `face`, `auth`, `config`, `web`.

### 8.2 Tujuan

1. `internal/domain` = entity + port (interface). **Tidak** mengimpor package `internal/` lain.
2. `internal/usecase` = orkestrasi per topik; hanya bergantung pada port (tidak tahu HTTP/SQLite).
3. `internal/api`, `internal/store`, `internal/face` = adapter tipis: parse/validasi bentuk, SQL, cgo.
4. Satu topik = satu file di setiap layer; tidak ada file > ~400 baris kecuali `migration.go` (skema). Test juga dipecah per topik (lihat H1/H2), bukan satu `api_test.go`.
5. Nol perubahan perilaku: `make test`, `./test.sh` 9/9, `make e2e` tetap hijau di setiap fase.

### 8.3 Perubahan (rencana teknis)

**Struktur target**

```
internal/domain/      person.go vector.go review.go log.go errors.go ports.go
                      cctv.go audit.go            ← dibuat di F1/F3/F8a (setelah H)
internal/usecase/     identify.go dataset.go training.go settings.go stream.go
                      cctv.go audit.go            ← dibuat di F4/F5/F8a (setelah H)
internal/api/         server.go routes.go middleware.go metrics.go respond.go
                      dataset.go training.go playground.go evaluate.go api_keys.go origins.go setting.go photos.go
                      stream.go (transport pion/ffmpeg/IVF) ws.go ivf.go
                      cctv.go cctv_worker.go audit.go documentation.go   ← dibuat di F4/F5/F7a/F8a
                      dto/person.go dto/face.go
                      dto/cctv.go dto/audit.go     ← dibuat di F4/F8a
                      *_test.go per topik (dataset_test.go, training_test.go, setting_test.go, cctv_test.go, ...)
internal/store/       store.go (Open/Close/tx) migration.go person.go vector.go review.go log.go
                      settings.go distances.go backup.go
                      cctv.go callback.go audit.go  ← dibuat di F3/F5/F8a
internal/face/        face.go (adapter domain.FaceEngine)
internal/media/       exif.go normalize.go (dari G5)
cmd/sawangfr/         main.go cli.go scheduler.go wiring.go (composition root)
web/src/              main.js ui.js photo-input.js stream.js
                      tabs.js                     ← dibuat di F9
                      cctv-stream.js              ← dibuat di F10
                      dialog.js toast.js datatable.js theme.js api-keys.js
                      css/base.css css/layout.css css/components.css css/pages.css
```

**Urutan penting**: H berjalan **sebelum** fase CCTV/audit. Semua file bertanda "← dibuat di …" **belum ada saat H** dan harus lahir langsung di struktur baru pada fase pemiliknya — jangan dibuat di H lalu dipindah lagi.

**Port minimal di `internal/domain/ports.go`** (hanya yang benar-benar dipakai lintas layer):

| Port | Method inti |
|---|---|
| `PersonStore` | `CreatePerson`, `GetPerson`, `ListPersons`, `PersonByName`, `RenamePerson`, `UpdatePersonKey`, `DeletePerson` |
| `VectorStore` | `InsertVector(s)`, `ListVectors`, `DeleteVector`, `Nearest`, `PersonDistances` |
| `ReviewStore` | `InsertReview`, `NextReview`, `ListReviews`, `DecideReview`, `PruneReviews` |
| `LogStore` | `InsertIdentifyLog`, `ListLogs`, `PruneLogs` |
| `SettingsStore` | `Get`, `SetSetting`, `SetSettings(values map[string]string, audit bool)` |
| `CCTVStore` | CRUD server/kamera/callback (dibuat di F3/F5) |
| `AuditStore` | `Audit`, `ListAudit`, `PruneAudit` (dibuat di F8a) |
| `FaceEngine` | `DetectAll`, `DetectSingle`, `DecodeBytes`, `DecodeFile` |
| `Metrics` | `Inc(name string)`, `Observe(name string, v float64)` |

**Aturan pemecahan** (mekanis, tanpa menulis ulang logika):

1. Pindahkan fungsi apa adanya (cut/paste + import), bukan menulis ulang. Nama fungsi/route tidak berubah.
2. Satu file = satu topik; isi `handlers.go` habis dibagi ke `dataset.go`, `training.go`, `setting.go`, `api_keys.go`, `origins.go`, `playground.go`, `evaluate.go`, `photos.go`.
3. `api.go` dipecah jadi `server.go` (struct + `New`), `routes.go` (semua `mux.Handle`), `middleware.go` (`require*`, `clientIP`, `sameOrigin`, `recoverer`), `metrics.go`, `respond.go` (`notFound`, `renderError`, `buildDT`).
4. `store.go` tinggal `Open`/`Close`/transaksi + `schemaVersion`; sisanya per topik.
5. `domain` tidak boleh mengimpor `internal/api`, `internal/store`, `internal/face` (dicek `golangci-lint` depguard? **tidak** — `.golangci.yml` dilarang diubah; cukup test `TestDomainNoInternalImports` yang membaca AST).
6. `internal/dashboard/{static,templates}` yang kosong dihapus di **F0** (sudah diputuskan, bukan di bagian ini).

### 8.4 Fase

- [ ] H0 — `internal/domain`: pindahkan entity yang **sudah ada** (`Person`, `Vector`, `Review`, `IdentifyLog`, `ErrNotFound`) dari `store` + tulis `ports.go`; entity `CCTCServer`/`Camera`/`CCTCallback`/`AuditEntry` dibuat langsung di `domain` oleh F1/F3/F8a, bukan di sini; **tidak ada entity `Settings`** (cukup port key/value) dan **tidak ada port `Clock`** (pakai `time.Now`); `store`/`api` tetap memakai tipe itu (alias sementara bila perlu); `TestDomainNoInternalImports`; tanpa perubahan perilaku
- [ ] H1 — pecah `internal/store` per topik (`person.go`, `vector.go`, `review.go`, `log.go`, `settings.go`, `distances.go`) + test per topik (`person_test.go`, `vector_test.go`, `settings_test.go`, `distances_test.go`; migrasi tetap `migration_test.go`); `store.go` tinggal `Open`/`Close`/tx
- [ ] H2 — pecah `internal/api` per topik (`server.go`, `routes.go`, `middleware.go`, `respond.go`, `metrics.go`, `dataset.go`, `training.go`, `playground.go`, `evaluate.go`, `api_keys.go`, `origins.go`, `setting.go`, `photos.go`, `documentation.go`); `handlers.go`/`api.go` hilang; diff murni pemindahan
- [ ] H3 — `internal/usecase`: `identify.go` (identify/identifyFaces/verify + review capture + log), `dataset.go` (enroll/rename/hapus/vektor), `training.go` (next/decide/promote), `settings.go` (validasi + `SetSettings`), `stream.go` (match + capture review + log dari pipeline, tanpa pion/net/http); `cctv.go` dibuat F4/F5 dan `audit.go` dibuat F8a di struktur baru; handler tinggal parse/validate/render
- [ ] H4 — wiring: `cmd/sawangfr/wiring.go` mengonstruksi `domain.*Store` → usecase → `api.New`; hapus akses store langsung dari handler; test `httptest` lama tetap lulus
- [ ] H6 — frontend: `app.css` → `css/base.css` (token/reset/typography), `css/layout.css` (sidebar/topbar/grid), `css/components.css` (button/input/table/dialog/toast/tabs), `css/pages.css` (dataset/training/playground/evaluate/setting); `legacy.js` → `dialog.js`, `toast.js`, `datatable.js`, `theme.js`, `api-keys.js`; `main.js` mengimpor berurutan; `make web` + screenshot 1280/390
- [ ] H5 — dokumen & verifikasi: `AGENTS.md` bagian Arsitektur diganti struktur nyata (domain/usecase/adapter + aturan satu topik satu file), `WALKTHROUGHS.md` §2.2 diperbarui, `make build`, `make test`, `./test.sh` 9/9, `make e2e`

```mermaid
flowchart TD
  H0["H0 domain: entity + ports"] --> H1["H1 pecah store per topik"]
  H0 --> H2["H2 pecah api per topik"]
  H1 --> H3["H3 usecase per topik"]
  H2 --> H3
  H3 --> H4["H4 wiring di cmd (composition root)"]
  H4 --> H6["H6 frontend: app.css + legacy.js per topik"]
  H6 --> H5["H5 AGENTS + WALKTHROUGHS + verifikasi penuh"]
  H5 --> F0["F0 CCTV: pisah migration.go"]
  classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
  class H0,H1,H2,H3,H4,H5,H6 todo
```

### 8.5 Risiko

1. **Diff besar tanpa perubahan perilaku**: sulit di-review. Mitigasi: H1/H2 murni pemindahan (nama fungsi & SQL identik), satu fase satu commit, `make test` setelah tiap fase.
2. **Interface terlalu gemuk**: port diambil dari pemakaian nyata, bukan cita-cita; jangan buat port yang hanya punya satu pemanggil (kecuali `FaceEngine` untuk test).
3. **Import cycle** `domain ← usecase ← api`: dijaga H0 (`TestDomainNoInternalImports`) dan urutan fase.
4. **Test churn**: test yang memanggil `store`/`api` langsung tidak diubah di H1/H2; di H3 hanya `api_test.go` yang memanggil usecase.
5. **SOLID jadi birokrasi**: tidak menambah layer untuk CRUD 1 tabel; handler boleh memanggil port langsung bila tidak ada aturan lintas-entitas.
6. **`AGENTS.md` dan kode berbeda selama H0–H4**: dicatat di commit message tiap fase; H5 menutup.
7. **Urutan CSS setelah dipecah**: cascade bergantung urutan impor `main.js`; salah urut = tampilan berubah. Mitigasi: satu file CSS per topik dengan urutan tetap (base → layout → components → pages) dan screenshot 1280/390 di H6.
8. **Pemecahan test bisa menyembunyikan test yang hilang**: jumlah `func Test` sebelum/sesudah dicatat di commit message H1/H2 (`grep -c '^func Test'`).

### 8.6 Keputusan yang mengikat (bagian ini)

1. **Layer penuh**: `domain` (entity+port), `usecase`, adapter (`api`, `store`, `face`).
2. **Satu topik = satu file** di `api`, `usecase`, `store`, `dto`, `web/src`; target ≤ ~400 baris per file (kecuali `migration.go`; test juga dipecah per topik).
3. **Dikerjakan setelah G10 dan sebelum F0 CCTV**; fase bernama **H0–H6**.
3a. **`stream.go` dipisah**: transport (pion/ffmpeg/IVF) tetap di `internal/api`, logika match/review/log di `internal/usecase/stream.go`.
3b. **Test ikut dipecah per topik**; `api_test.go` 1346 baris tidak dipertahankan.
3c. **Frontend ikut dipecah (H6)**: `app.css` → `css/*.css`, `legacy.js` → per topik; urutan impor di `main.js` menentukan cascade CSS.
4. **Tanpa mengubah** `.golangci.yml`, skema DB, route, DTO JSON, atau teks UI — murni struktur.
5. **`domain` tidak mengimpor package `internal/` lain**; dijaga test AST, bukan lint config baru.
6. **H5 wajib memperbarui `AGENTS.md`** bagian Arsitektur supaya cocok dengan struktur yang benar-benar ada.
7. **Metrics lewat port `domain.Metrics`** (`Inc(name string)`, `Observe(name string, v float64)`) diimplementasikan `internal/api/metrics.go` dan disuntikkan ke usecase; usecase tidak mengimpor `internal/api`.
8. **Usecase = struct per topik** dengan dependensi sempit (`Dataset{persons, vectors, media}`, `Training{reviews, vectors, persons}`, `Identify{faces, persons, vectors, reviews, logs, metrics}`, `CCTV{servers, cameras, callbacks, metrics}`, dst.), bukan satu `Service` global.
9. **Tanpa `domain.Settings` dan tanpa port `Clock`**: settings hanya port key/value, waktu memakai `time.Now`.
