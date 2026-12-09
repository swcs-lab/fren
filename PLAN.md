# PLAN — Menu CCTV (registry kamera + tes koneksi) dan rapikan jarak sidebar

Dokumen kerja (draft diskusi). Keadaan repo sekarang ada di `WALKTHROUGHS.md` (snapshot point 1-7).

## 1. Konteks

- **CCTV**: belum ada tempat menyimpan sumber kamera. Stream Playground saat ini hanya dari `getUserMedia` browser; sumber eksternal (RTSP/RTMP/HLS) belum punya registry. Dummy RTSP sudah tersedia dan **terverifikasi hidup**: `rtsp://127.0.0.1:8554/cctv1` → `ffprobe` melaporkan `h264 1280x720`.
- **Sidebar**: ada jarak ekstra sebelum `API Keys` dan sebelum `Settings` karena keduanya memakai kelas `.nav-group-start` (`web/src/app.css:45` → `margin-top:12px`). Setelah menu **Evaluate** dan **Origins** terlihat celah yang tidak konsisten dibanding jarak antar-menu lain (`gap:4px` di `.nav`).
- Pola CRUD yang sudah ada (Origins) memakai datatable + `buildDT` + `confirmForm`, jadi halaman CCTV mengikuti pola yang sama, bukan pola baru.
- `schemaVersion` saat ini **4** (`internal/store/store.go:18`); tabel baru butuh migrasi aditif v4 → v5 tanpa rebuild.

## 2. Tujuan

1. Menu **CCTV** di sidebar, tepat **di bawah Dataset**.
2. Halaman `/cctv`: form tambah (nama, format dropdown, URL) + **datatable** (Nama, Format, URL, Ditambahkan, Aksi).
3. Format berupa dropdown: `RTSP`, `RTMP`, `HTTP`, `HLS`. URL divalidasi sesuai skema (`rtsp://`, `rtmp://`, `http(s)://`).
4. Aksi per baris: **Test** (ffprobe, tampil toast kodec/resolusi atau pesan error) dan **Delete** (dialog konfirmasi reusable).
5. Nama unik (case-insensitive) → duplikat ditolak dengan pesan jelas.
6. Sidebar: **hapus semua jarak grup** — `nav-group-start` dihapus dari template dan CSS; semua item memakai `gap:4px` yang sama.
7. Semua teks UI berbahasa Inggris (aturan repo).
8. Tidak mengubah Stream Playground pada pekerjaan ini (CCTV hanya registry + tes koneksi). Integrasi CCTV → Stream direncanakan terpisah.

## 3. Perubahan (rencana teknis)

### 3.1 Skema database (v4 → v5, aditif)

```sql
CREATE TABLE IF NOT EXISTS cameras (
  id         VARCHAR(36) PRIMARY KEY,             -- UUIDv7
  name       VARCHAR(64) NOT NULL UNIQUE COLLATE NOCASE,
  format     VARCHAR(16) NOT NULL,                -- rtsp | rtmp | http | hls
  url        VARCHAR(512) NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS cameras_created ON cameras(created_at);
```

```mermaid
erDiagram
    cameras {
        VARCHAR(36) id PK
        VARCHAR(64) name UK "unik, case-insensitive, 1-64 char"
        VARCHAR(16) format "rtsp | rtmp | http | hls"
        VARCHAR(512) url "skema harus cocok dengan format"
        DATETIME created_at
    }
```

Catatan migrasi:
- `schemaVersion` 4 → **5**.
- DB baru: `createSchema()` memuat definisi di atas.
- DB v4 yang sudah ada: di `migrate()`, bila `v < 5` → jalankan `CREATE TABLE IF NOT EXISTS cameras` + index, lalu `PRAGMA user_version = 5`. **Tidak ada rebuild tabel** dan tidak menyentuh data lama.
- Batas yang ditegakkan di kode (bukan SQL): `name` 1–64 char, `format` salah satu dari empat nilai, `url` ≤ 512 char dan skemanya cocok.

### 3.2 Store (`internal/store/store.go`)
- `type Camera struct{ ID, Name, Format, URL string; CreatedAt time.Time }`
- `CreateCamera(name, format, url string) (string, error)` — UUIDv7, error `ErrNotFound`/duplikat diteruskan sebagai error SQLite (dipetakan di handler jadi 409).
- `ListCameras(page, size int, q string) ([]Camera, int, error)` — filter nama/URL.
- `DeleteCamera(id string) error`.
- `CameraByID(id string) (Camera, error)`.
- Test: create + list + delete + duplikat nama.

### 3.3 Handler + route (`internal/api`)
| Method | Path | Auth | Isi |
|---|---|---|---|
| GET | `/cctv` | sesi | halaman + datatable (`?format=json` untuk refresh) |
| POST | `/cctv` | sesi + origin | form `name`, `format`, `url` → 303 `/cctv` |
| POST | `/cctv/{id}/delete` | sesi + origin | hapus baris |
| POST | `/cctv/{id}/test` | sesi + origin | jalankan `ffprobe`, balas toast |

- Validasi di handler: nama kosong/>64 → `?error=name`; format di luar daftar → `?error=format`; URL tidak cocok skema → `?error=url`; nama duplikat → `?error=duplicate`.
- `menuDescriptions["cctv"]` = `"Manage camera sources (RTSP/RTMP/HLS) for streaming."`
- Datatable: kolom `Name`, `Format`, `URL`, `Added`, aksi `Test` + `Delete`; `EmptyText` = "No cameras yet. Add one with the + button above."

### 3.4 Tes koneksi (ffprobe)
- Jalankan `ffprobe -v error -rtsp_transport tcp -select_streams v:0 -show_entries stream=codec_name,width,height -of default=nw=1 -timeout 5000000 <url>` dengan `exec.CommandContext` dan timeout **5 detik**.
- Sukses → toast `Camera OK: h264 1280x720`; gagal → toast `Camera unreachable: <stderr ringkas>`.
- `ffprobe` berasal dari paket `ffmpeg` yang sudah ada di Dockerfile (Stream memakainya). Bila biner tidak ada → toast `ffprobe not installed on server`.
- Tanpa menyimpan frame; hanya probe.

### 3.5 Sidebar
- `web/public/templates/layouts/app.html`: hapus kelas `nav-group-start` dari item `API Keys` dan `Settings`; tambahkan item **CCTV** tepat setelah `Dataset`.
- `web/src/app.css`: hapus aturan `.nav-group-start{margin-top:12px}`.
- Hasil: semua item berjarak sama (`gap:4px`).

### 3.6 Test
- **Go**: `TestCameraCRUD` (store), `TestCCTVValidation` (nama/format/url/duplikat), `TestCCTVPageRenders` (datatable + tombol Test/Delete).
- **E2E**: buka `/cctv`, tambah kamera `cctv1` dengan `rtsp://127.0.0.1:8554/cctv1`, pastikan muncul di tabel, klik `Test` (bila server RTSP tersedia → toast OK; bila tidak → toast unreachable, keduanya diterima sebagai bukti jalur jalan), lalu `Delete` lewat dialog.
- **E2E sidebar**: assert tidak ada `nav-group-start` dan jarak antar item seragam (computed `marginTop` semua item = 0).

```mermaid
flowchart TD
    F1["F1 — Skema v5 + store cameras + test"] --> F2["F2 — Handler/route /cctv + validasi + menuDescriptions"]
    F2 --> F3["F3 — Template cctv.html + datatable + Test(ffprobe)/Delete"]
    F2 --> F4["F4 — Sidebar: hapus nav-group-start + item CCTV"]
    F3 --> F5["F5 — E2E: CRUD, test koneksi, jarak sidebar seragam"]
    F4 --> F5
    F5 --> F6["F6 — Verifikasi penuh, snapshot, arsip, commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6 todo
```

## 4. Fase
- [ ] F1 — `store.go`: `cameras` + `schemaVersion = 5` + migrasi aditif v4→v5 + CRUD + test
- [ ] F2 — `api.go`/`handlers.go`: route `/cctv` (list/add/delete/test), validasi, pesan error, `menuDescriptions["cctv"]`
- [ ] F3 — `views/app/cctv.html` + datatable + aksi Test (ffprobe, timeout 5 dtk) & Delete (confirm dialog)
- [ ] F4 — `layouts/app.html` + `app.css`: item CCTV setelah Dataset, hapus `nav-group-start` (template + CSS)
- [ ] F5 — Test Go + E2E (CRUD, validasi, test koneksi, jarak sidebar)
- [ ] F6 — `make web`, `make build`, `make test`, `./test.sh` 9/9, `make e2e`, screenshot `/cctv` 1280px (light+dark), revisi `WALKTHROUGHS.md`, arsip PLAN, commit

## 5. Risiko
1. **SSRF**: URL kamera diisi admin dan server melakukan request keluar. Mitigasi: hanya skema `rtsp|rtmp|http|hls`, bukan `file:`/`gopher:`; dashboard sudah sesi tunggal. Dummy `127.0.0.1` sengaja diizinkan.
2. **Test memblokir handler**: probe bisa menggantung. Mitigasi: `exec.CommandContext` + timeout 5 detik, proses di-`Kill` saat timeout.
3. **`ffprobe` tidak ada** di host tertentu → toast jelas, bukan 500.
4. **Migrasi**: `migrate()` saat ini hanya punya dua jalur (buat baru / rebuild legacy). Menambah jalur aditif harus **tidak** memicu `migrateLegacy()` untuk DB v4 (kalau salah, data ter-rebuild). Mitigasi: test `TestMigrateV4ToV5` yang memastikan tabel lama utuh dan `user_version = 5`.
5. **Sidebar**: menghapus `nav-group-start` mengubah tinggi navigasi; pastikan collapse/mobile tetap rapi (`.nav` gap 4px, tidak ada aturan lain yang bergantung kelas itu).
6. **Nama tabel `cameras`** belum dipakai; tidak perlu soft delete (kamera bisa ditambah lagi dengan URL sama).

## 6. Pertanyaan terbuka
1. Format dropdown: cukup `RTSP`, `RTMP`, `HTTP`, `HLS`, atau tambah `FILE` untuk uji lokal? Usul: **empat itu saja** — alasan: sumber nyata CCTV memakai RTSP/RTMP/HLS; `file:` membuka jalur lokal yang tidak dibutuhkan registry.
2. Tombol Test: per baris (ffprobe sinkron, ≤5 detik) atau simpan hasil terakhir di kolom `Status`? Usul: **per baris, tanpa kolom tambahan** — alasan: paling sedikit kode; hasilnya cukup toast, tidak perlu skema tambahan.
3. Kapan CCTV dipakai Stream? Usul: **pekerjaan terpisah** — alasan: PLAN ini sudah menyentuh skema + halaman baru; integrasi ke `/ws/stream` butuh perubahan pipeline ffmpeg dan sebaiknya diuji sendiri.
