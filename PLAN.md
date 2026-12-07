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
ALTER TABLE identify_log DROP COLUMN model_id;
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
- [ ] F1 — Skema v3 (`identify_reviews`, drop `models`, drop `identify_log.model_id`) + store review + test
- [ ] F2 — Simpan kandidat review dari `identifyFaces` & `playgroundSubmit` (MATCH, distance>0, 1/request) + test
- [ ] F3 — Halaman `/training` baru: kartu 2 sisi, Ya/Tidak, overlay kotak, empty state, CSR refresh + test handler
- [ ] F4 — Playground baru: 2 sisi + overlay, hapus datatable, cleanup TTL foto tmp
- [ ] F5 — Komponen tab File/Kamera di `/dataset/new`, `/new-vector`, `/playground` + unit test
- [ ] F6 — Hapus train head + tabel `models` + API/DTO/store/UI/dashboard yang bergantung padanya + test 404
- [ ] F7 — Dokumentasi (`AGENTS.md`, `README.md`, `DESIGN.md` bila perlu)
- [ ] F8 — Rapikan UI global: hapus chip model, tombol ikon simetris, hapus label grup sidebar, hover animasi semua tombol sidebar, logout merah saat hover (+ test)
- [ ] F9 — Loop Engineering: `make test`, `./test.sh` 9/9, `make e2e`, screenshot 1280 & 390 light+dark
- [ ] F10 — Arsip PLAN + commit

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

## 7. Perubahan WALKTHROUGHS
- [API key: switch dan delete berdampingan] ganti "- Kolom Action memuat keduanya: switch dan tombol delete." → "- Kolom Action memuat switch **dan** tombol delete: delete = hapus baris (`DELETE`), switch = `revoked_at` (bisa dinyalakan lagi)."
- [toast reusable untuk pesan form] ganti "- Toast fixed di kanan atas bisa menutupi chip model;" → "- Toast fixed di kanan atas bisa menutupi kontrol topbar (chip model sudah dihapus);"
- [sawang-face-recognition] tandai "CREATE TABLE models (" sebagai dihapus
- [sawang-face-recognition] tandai "CREATE UNIQUE INDEX models_one_active" sebagai dihapus
- [sawang-face-recognition] ganti "| Embed model `models/` + ekstraksi `storage/models/_embedded` | selesai |" → "| Embed model `models/` + ekstraksi `storage/models/_embedded` (file dlib, bukan tabel `models`) | selesai |"
