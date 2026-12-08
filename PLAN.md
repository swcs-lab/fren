# PLAN — htmx via Vite, banner startup, CI release satu runner, ERD jujur

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- **htmx** di-vendor ke `web/public/htmx.min.js` (di-copy `deno task vendor`) lalu dimuat `<script src="/static/htmx.min.js" defer>`. Aset di luar bundle Vite: tanpa hash/cache-busting, harus di-copy manual tiap build.
- **Startup** hanya mencetak `sawangfr listening on :PORT`. Produk yang dijual butuh branding di terminal.
- **Distribusi**: belum ada CI/CD. **Fakta penting**: `internal/face` memakai `go-face` yang **wajib cgo** (dlib). `CGO_ENABLED=0 go build` gagal (`undefined: gofface.NewRecognizer`), jadi matriks build lintas OS **tidak mungkin** hanya dengan `GOOS/GOARCH` di ubuntu — binary hasilnya akan mati di bagian face.
- **Dokumentasi skema**: ERD sebelumnya tidak jujur (tipe/constraint tidak sesuai SQL, panjang kolom dikarang).
- **Judul halaman** masih memakai slug repo: `Login · sawang-face-recognition` (juga di layout, 404, 500, dan kicker login). Untuk produk yang dijual, nama tampil harus "Sawang Face Recognition".
- **Tipe kolom** di skema masih `TEXT` semua, padahal isinya UUID/string berukuran tertentu. Untuk kejelasan kontrak, kolom `id` dan semua foreign key jadi `VARCHAR(36)` (UUIDv7), dan kolom teks pendek jadi `VARCHAR` sesuai isinya.
- **Audit API**: `identify_log` hanya menyimpan distance/status/source. Tidak ada jejak request/response JSON, tidak tahu review mana yang lahir dari request itu, dan tidak tahu API key mana yang dipakai.
- **Antrean training** saat ini menerima setiap request `identify` yang MATCH (distance > 0). Satu orang yang di-identify berulang dalam hitungan detik akan membanjiri antrean dengan wajah yang sama. Perlu pembatas per person: hanya boleh masuk antrean kalau **jarak waktu sejak kandidat terakhir ≥ 1 menit**, dan waktu itu diingat di tabel `persons`.

## 2. Tujuan (sesuai jawaban)
1. htmx diimpor **versi penuh** di `web/src/main.js` (`import "htmx.org"`); hapus `public/htmx.min.js`, script tag, dan task `vendor`.
2. Banner startup: **ASCII art frame foto berisi wajah** (lihat §3.2.1), polos; warna opt-in `BANNER_COLOR=1`; matikan lewat `NO_BANNER=1`.
3. GitHub Actions: **2 target** (linux/amd64, windows/amd64) di runner masing-masing, dan **semua file diunggah ke SATU release** pada tag yang sama.
4. Release notes **terkelompok** per Conventional Commit + tanggal + daftar artefak + **kontributor**.
5. Versi dari **tag git `vX.Y.Z`** (semver ketat, tanpa prerelease).
6. ERD wajib Mermaid dengan tipe jujur (aturan juga ada di `AGENTS.md`).
7. **Judul halaman** memakai nama produk **"Sawang Face Recognition"** di seluruh app (title, kicker, error page), bukan slug repo.
8. **Throttle antrean training per person**: kandidat review hanya disimpan bila `now - persons.last_review_at >= 1 menit`; lookup identify tetap jalan.
9. **Skema: tipe kolom jujur** — `id` & semua FK → `VARCHAR(36)`; `persons.name`, `api_keys.name/prefix/suffix/hash`, `identify_reviews.photo_path/box_json`, `identify_log.status/source/request_id` → `VARCHAR`.
10. **Audit request API** — `identify_log` + kolom `request`/`response` (`TEXT` JSON), `review_id` (FK `identify_reviews`) dan `api_key_id` (FK `api_keys`).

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

#### 3.2.1 Desain ASCII art (usulan, ditampilkan di PLAN)

Bukan wordmark teks, tapi **frame foto berisi wajah** (kiri) + informasi produk (kanan):

```
+----------------------------------------------------------+
|                                                          |
|   .--------------.   SAWANG FACE RECOGNITION             |
|  /  .-.    .-.    \                                      |
| |  (   )  (   )    | face recognition, self-hosted       |
| |   `-'    `-'     |                                     |
| |        .-.       | enroll | identify | review          |
| |       ( o )      |                                     |
| |        `-'       | sawang.id                           |
| |    \________/    |                                     |
|  \                /                                      |
|   '--------------'                                       |
|                                                          |
+----------------------------------------------------------+
```

Lebar maksimum **60 kolom** (aman di `cmd.exe` 80 kolom), hanya ASCII (anti-mojibake di code page Windows lama), padding 2 spasi dari tepi. Hanya tampil bila `w` adalah terminal.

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

### 3.3 GitHub Actions — 2 target (linux/amd64, windows/amd64), satu release gabungan

Trigger: push tag `v[0-9]+\.[0-9]+\.[0-9]+` (semver ketat, tanpa prerelease) dan `workflow_dispatch` dengan input `tag`.

Target final (**hanya 2**, sesuai keputusan):

| Target | Runner | Cara build |
|---|---|---|
| linux/amd64 | `ubuntu-latest` | `CGO_ENABLED=1` native; apt: libdlib-dev, libjpeg62-turbo-dev, libopenblas-dev |
| windows/amd64 | `windows-latest` | native `CGO_ENABLED=1`; dlib + libjpeg lewat vcpkg (`vcpkg install dlib:x64-windows`), `CGO_CFLAGS/CXXFLAGS/LDFLAGS` diarahkan ke vcpkg |

Struktur:
- job `build` (matriks 2 target) → `actions/upload-artifact`.
- job `publish` (`needs: build`, `ubuntu-latest`) → unduh semua artefak, buat `checksums.txt` gabungan, generate release notes, lalu **satu** `gh release create <tag> --notes-file ... <semua file>`.
- Jadi **1 tag = 1 release** berisi: `sawangfr-linux-amd64`, `sawangfr-windows-amd64.exe`, `checksums.txt`. Bukan tiga release terpisah.
- Tag non-semver → gagal di langkah validasi, tidak ada release.

Catatan jujur: darwin dan linux/arm64 **tidak** dirilis (keputusan), karena membutuhkan toolchain/dlib tambahan. Bisa ditambah nanti tanpa mengubah struktur workflow.

### 3.4 Release notes terkelompok
`.github/scripts/release_notes.py` (stdlib) + fixture test lokal:
- Ambil commit sejak tag sebelumnya (`git log <prev>..<tag>`), lewati commit merge.
- Kelompokkan per prefix Conventional Commit:
  - `feat` → **✨ Features**, `fix` → **🐛 Fixes**, `refactor` → **♻️ Refactor**, `perf` → **⚡ Performance**, `test` → **🧪 Tests**, `docs` → **📝 Docs**, `style` → **🎨 Style**, `chore` → **🔧 Chores**, `build`/`ci` → **📦 Build & CI**
  - `type(scope)!:` atau footer `BREAKING CHANGE` → **💥 Breaking changes** (menggantikan grup aslinya)
  - Selain itu → **🗂 Lainnya** (tidak ada yang hilang)
- Ekor release notes: ✅ daftar artefak + `checksums.txt` (satu file gabungan), tanggal rilis, perbandingan `prev...tag`, dan **daftar kontributor** (`@username` dari `Co-authored-by` trailer + author commit, dedup, tanpa bot) — repo akan dibuka untuk kontributor luar, jadi kredit wajib.
- Grup kosong tidak ditampilkan. Output dipakai `gh release create --notes-file`.

### 3.5 Judul halaman: "Sawang Face Recognition"
- Ganti semua kemunculan slug di **template**: `layouts/app.html` (`{{.Title}} · Sawang Face Recognition`), `views/auth/login.html` (title + `login-kicker`), `error/404.html`, `error/500.html` (title + kicker).
- Sumber tunggal: konstanta `AppName = "Sawang Face Recognition"` di `internal/api` dipakai untuk variabel template `{{.AppName}}`, supaya tidak ada string tersebar lagi.
- Test: `TestAllPagesRenderFullLayout` ditambah assertion bahwa setiap halaman memuat `<title>... · Sawang Face Recognition</title>` dan **tidak** memuat `sawang-face-recognition` di `<title>`/kicker. Slug repo di `go.mod`, path import, dan nama image Docker **tidak** diubah (itu bukan nama produk tampil).

### 3.6 Throttle antrean training per person (1 menit)
- Kolom baru di `persons`: `last_review_at DATETIME` (NULL = belum pernah).
- Alur `captureReview()`: sebelum menyimpan, baca `persons.last_review_at`; kalau tidak NULL dan `now - last_review_at < 60 detik`, **jangan simpan** (tetap `identify_log` seperti biasa). Kalau disimpan, `UPDATE persons SET last_review_at=CURRENT_TIMESTAMP WHERE id=?` dalam transaksi yang sama dengan insert review.
- Tambah method store `TryCreateReview(personID, distance, photoPath, boxJSON, embedding, minGap) (created bool, err error)` agar cek+insert atomik (konkurensi aman).
- Konstanta jarak waktu bisa diubah lewat setting `review_min_gap_seconds` (default 60) supaya tidak hardcode; tetap default 1 menit.
- Skenario: orang di-identify 10× dalam 5 detik → hanya **1** kandidat review; setelah lewat 1 menit, kandidat berikutnya boleh masuk.

### 3.7 Skema setelah perubahan (schemaVersion 4)

SQLite longgar soal tipe, tapi deklarasi `VARCHAR(n)`/`TEXT` tetap ditulis jujur sesuai isi kolom. Migrasi v3→v4 membangun ulang tabel yang berubah (SQLite tidak bisa `ALTER COLUMN`), menyalin data lama, lalu menaikkan `user_version`.

```sql
-- v3 -> v4: tipe kolom + audit request

-- persons
CREATE TABLE persons_new (
  id             VARCHAR(36) PRIMARY KEY,                    -- UUIDv7
  name           VARCHAR(64) NOT NULL UNIQUE COLLATE NOCASE,
  photo          VARCHAR(255),                                -- NULL, path storage/photos
  created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_review_at DATETIME                                     -- NULL = belum pernah
);
INSERT INTO persons_new (id, name, photo, created_at, last_review_at)
  SELECT id, name, photo, created_at, NULL FROM persons;

-- vectors
CREATE TABLE vectors_new (
  id         VARCHAR(36) PRIMARY KEY,
  person_id  VARCHAR(36) NOT NULL REFERENCES persons(id) ON DELETE CASCADE,
  embedding  BLOB NOT NULL,                                   -- 128 x float32 = 512 byte
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO vectors_new SELECT id, person_id, embedding, created_at FROM vectors;

-- api_keys
CREATE TABLE api_keys_new (
  id           VARCHAR(36) PRIMARY KEY,
  name         VARCHAR(64) NOT NULL,
  prefix       VARCHAR(8)  NOT NULL,
  suffix       VARCHAR(4)  NOT NULL DEFAULT '',
  hash         VARCHAR(64) NOT NULL UNIQUE,                   -- sha256 hex
  created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_used_at DATETIME,
  revoked_at   DATETIME                                       -- NULL = aktif
);
INSERT INTO api_keys_new SELECT id, name, prefix, suffix, hash, created_at, last_used_at, revoked_at FROM api_keys;

-- identify_reviews
CREATE TABLE identify_reviews_new (
  id         VARCHAR(36) PRIMARY KEY,
  person_id  VARCHAR(36) NOT NULL REFERENCES persons(id) ON DELETE CASCADE,
  distance   REAL NOT NULL CHECK (distance > 0),
  photo_path VARCHAR(255) NOT NULL,
  box_json   VARCHAR(255) NOT NULL,
  embedding  BLOB NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO identify_reviews_new SELECT id, person_id, distance, photo_path, box_json, embedding, created_at FROM identify_reviews;

-- identify_log: tambah request/response JSON, review_id, api_key_id
CREATE TABLE identify_log_new (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  person_id  VARCHAR(36) REFERENCES persons(id) ON DELETE SET NULL,
  api_key_id VARCHAR(36) REFERENCES api_keys(id) ON DELETE SET NULL,
  review_id  VARCHAR(36) REFERENCES identify_reviews(id) ON DELETE SET NULL,
  distance   REAL NOT NULL,
  status     VARCHAR(16) NOT NULL,                            -- MATCH | UNKNOWN
  source     VARCHAR(16) NOT NULL,                            -- api | playground | dashboard
  request_id VARCHAR(64) NOT NULL DEFAULT '',
  request    TEXT,                                            -- JSON body/params apa adanya
  response   TEXT,                                            -- JSON response apa adanya
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO identify_log_new (id, person_id, api_key_id, review_id, distance, status, source, request_id)
  SELECT id, person_id, NULL, NULL, distance, status, source, request_id FROM identify_log;

DROP TABLE identify_log;
ALTER TABLE identify_log_new RENAME TO identify_log;
DROP TABLE identify_reviews; ALTER TABLE identify_reviews_new RENAME TO identify_reviews;
DROP TABLE api_keys;         ALTER TABLE api_keys_new         RENAME TO api_keys;
DROP TABLE vectors;          ALTER TABLE vectors_new          RENAME TO vectors;
DROP TABLE persons;          ALTER TABLE persons_new          RENAME TO persons;

CREATE INDEX vectors_person_id         ON vectors(person_id);
CREATE INDEX identify_reviews_created  ON identify_reviews(created_at);
CREATE INDEX identify_log_created_at   ON identify_log(created_at);
CREATE INDEX identify_log_api_key      ON identify_log(api_key_id);
CREATE INDEX identify_log_review       ON identify_log(review_id);

-- settings tidak berubah
```

**ERD skema v4:**

```mermaid
erDiagram
    persons ||--o{ vectors : "punya referensi"
    persons ||--o{ identify_reviews : "kandidat match"
    persons ||--o{ identify_log : "hasil identify"
    api_keys ||--o{ identify_log : "dipakai request"
    identify_reviews ||--o{ identify_log : "lahir dari request"

    persons {
        VARCHAR36 id PK
        VARCHAR64 name UK "NOT NULL, UNIQUE COLLATE NOCASE"
        VARCHAR255 photo "NULL, path storage/photos"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
        DATETIME last_review_at "NULL = belum pernah, throttle 1 menit"
    }
    vectors {
        VARCHAR36 id PK
        VARCHAR36 person_id FK "NOT NULL, ON DELETE CASCADE"
        BLOB embedding "NOT NULL, 128 x float32"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
    identify_reviews {
        VARCHAR36 id PK
        VARCHAR36 person_id FK "NOT NULL, ON DELETE CASCADE"
        REAL distance "NOT NULL, CHECK (distance > 0)"
        VARCHAR255 photo_path "NOT NULL"
        VARCHAR255 box_json "NOT NULL, JSON {x,y,w,h}"
        BLOB embedding "NOT NULL"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
    identify_log {
        INTEGER id PK "AUTOINCREMENT"
        VARCHAR36 person_id FK "NULL, ON DELETE SET NULL"
        VARCHAR36 api_key_id FK "NULL = dashboard/playground"
        VARCHAR36 review_id FK "NULL = tidak menghasilkan review"
        REAL distance "NOT NULL"
        VARCHAR16 status "NOT NULL, MATCH|UNKNOWN"
        VARCHAR16 source "NOT NULL, api|playground|dashboard"
        VARCHAR64 request_id "NOT NULL DEFAULT ''"
        TEXT request "NULL, JSON request"
        TEXT response "NULL, JSON response"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
    api_keys {
        VARCHAR36 id PK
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
- `vectors.embedding`: 128 × float32 = 512 byte (`store.EncodeEmbedding`).
- `identify_log.request`/`response`: JSON mentah; dipangkas 8 KB bila lebih (penanda `"truncated":true`), supaya log tidak meledak.
- `api_keys.prefix`: 8 karakter pertama key; `suffix`: 4 karakter terakhir (`auth.KeyParts`).
- `identify_reviews.box_json`: JSON `{"x","y","w","h"}` piksel gambar asli.
- `api_key_id` diisi dari API key yang lolos middleware; `review_id` diisi saat `captureReview` berhasil membuat review untuk request tersebut (dalam transaksi yang sama dengan insert `identify_log`, atau `UPDATE ... SET review_id=?` setelah review dibuat).

## 4. Fase
- [ ] F1 — htmx penuh via `import "htmx.org"`; hapus vendor/public/script tag; E2E navigasi
- [ ] F2 — Banner ASCII art frame foto + `NO_BANNER`/`BANNER_COLOR` + ldflags versi (`dev (+N commits, dirty)`) + test
- [ ] F3 — Judul "Sawang Face Recognition" lewat `AppName` + assertion di `TestAllPagesRenderFullLayout`
- [ ] F4 — Skema v4: migrasi rebuild tabel (VARCHAR, `last_review_at`, `identify_log.request/response/review_id/api_key_id`) + index baru + test migrasi dari DB v3
- [ ] F5 — Audit request: isi `request`/`response` JSON, `api_key_id` dari middleware, `review_id` saat review dibuat (transaksi) + test
- [ ] F6 — Throttle review 1 menit (`TryCreateReview`, setting `review_min_gap_seconds`) + test
- [ ] F7 — `.github/workflows/release.yml`: validasi tag semver, 2 target (linux/windows amd64), `publish` unggah SATU release + checksums
- [ ] F8 — `release_notes.py`: kelompok commit + kontributor + artefak + checksums; fixture test
- [ ] F9 — Verifikasi: `make test`, `./test.sh` 9/9, `make e2e`, `make web`, `make build`, banner TTY/non-TTY
- [ ] F10 — Arsip PLAN + commit

**Alur fase:**

```mermaid
flowchart TD
    F1["F1 — htmx via Vite"] --> F9["F9 — Verifikasi penuh"]
    F2["F2 — Banner ASCII frame"] --> F9
    F3["F3 — Judul produk"] --> F9
    F4["F4 — Skema v4 (VARCHAR + kolom audit)"] --> F5["F5 — Audit request/response"]
    F4 --> F6["F6 — Throttle review 1 menit"]
    F5 --> F9
    F6 --> F9
    F7["F7 — Workflow release (2 target)"] --> F8["F8 — Release notes + kontributor"]
    F8 --> F9
    F9 --> F10["F10 — Arsip + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6,F7,F8,F9,F10 todo
```

## 5. Risiko
1. **cgo**: hanya linux/amd64 dan windows/amd64 yang dirilis. macOS/arm64 sengaja tidak, karena butuh SDK Apple/toolchain tambahan; pengguna macOS harus build sendiri (`make build`) dan itu didokumentasikan di README.
2. **htmx via bundle**: urutan init penting (`htmx` sebelum `legacy.js`); diuji E2E.
3. **Banner di CI**: log kotor; workflow menyetel `NO_BANNER=1`.
4. **Semver**: tag non-`vX.Y.Z` ditolak workflow → rilis tidak terbit (disengaja, mencegah tag sampah).
5. **Release notes**: commit non-konvensional masuk "Lainnya" agar tidak hilang; merge commit dilewati.
6. **Binary besar** (~60 MB karena dlib) → artefak + checksum.
7. **Throttle 1 menit** berarti identifikasi berulang dalam <1 menit tidak menambah kandidat; ini disengaja, tapi bisa menghilangkan contoh wajah yang berbeda (sudut lain). Mitigasi: jarak waktu bisa diubah lewat setting `review_min_gap_seconds`.
8. **Migrasi v4 membangun ulang 5 tabel** — data lama disalin; wajib diuji dari DB v3 berisi data nyata (persons/vectors/reviews/api_keys/log), dan file foto di disk tidak disentuh. Backup `storage/database/face.db` disarankan sebelum upgrade.
9. **`request`/`response` JSON** bisa memuat data pribadi (nama, jarak, base64 bila ada) dan memperbesar DB. Mitigasi: pangkas 8 KB, jangan simpan body biner, dan `PurgeOldLogs` tetap berlaku.
10. **`review_id`** hanya terisi bila review benar-benar dibuat (throttle MATCH distance>0); kalau gagal simpan review, `review_id` NULL — dicatat eksplisit, bukan galat.
11. **Ganti judul** menyentuh template error yang juga dirender tanpa sesi; dicek lewat test render semua halaman (termasuk 404).

## 6. Pertanyaan terbuka
1. `identify_log.request` & `response` menyimpan JSON penuh: perlu dipangkas (mis. maks 8 KB) atau apa adanya? Usul: pangkas 8 KB dengan penanda `"truncated":true`.
2. `api_key_id` di `identify_log`: untuk request dashboard/playground (tanpa API key) diisi NULL — setuju?
3. `review_id` di `identify_log`: kalau satu request menghasilkan review, isi id review; kalau tidak, NULL. Setuju?
4. Konversi kolom `id`/FK ke `VARCHAR`: cukup tipe deklaratif SQLite (tetap `VARCHAR(36)`), bukan validasi panjang UUID? Usul: deklaratif + catatan.
5. Karena skema berubah total (v4), perlu backfill data lama (`identify_log` tanpa request/response) atau biarkan NULL? Usul: biarkan NULL.

## 7. Perubahan WALKTHROUGHS
- Tidak ada perubahan.
