# PLAN — htmx via Vite, banner startup, CI release satu runner, ERD jujur

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- **htmx** di-vendor ke `web/public/htmx.min.js` (di-copy `deno task vendor`) lalu dimuat `<script src="/static/htmx.min.js" defer>`. Aset di luar bundle Vite: tanpa hash/cache-busting, harus di-copy manual tiap build.
- **Startup** hanya mencetak `sawangfr listening on :PORT`. Produk yang dijual butuh branding di terminal.
- **Distribusi**: belum ada CI/CD. **Fakta penting**: `internal/face` memakai `go-face` yang **wajib cgo** (dlib). `CGO_ENABLED=0 go build` gagal (`undefined: gofface.NewRecognizer`), jadi matriks build lintas OS **tidak mungkin** hanya dengan `GOOS/GOARCH` di ubuntu — binary hasilnya akan mati di bagian face.
- **Dokumentasi skema**: ERD sebelumnya tidak jujur (tipe/constraint tidak sesuai SQL, panjang kolom dikarang).
- **Judul halaman** masih memakai slug repo: `Login · sawang-face-recognition` (juga di layout, 404, 500, dan kicker login). Untuk produk yang dijual, nama tampil harus "Sawang Face Recognition".
- **Antrean training** saat ini menerima setiap request `identify` yang MATCH (distance > 0). Satu orang yang di-identify berulang dalam hitungan detik akan membanjiri antrean dengan wajah yang sama. Perlu pembatas per person: hanya boleh masuk antrean kalau **jarak waktu sejak kandidat terakhir ≥ 1 menit**, dan waktu itu diingat di tabel `persons`.

## 2. Tujuan (sesuai jawaban)
1. htmx diimpor di `web/src/main.js` dengan **versi penuh** (`import htmx from "htmx.org"`), hapus file vendor + script tag + task `vendor`.
2. Banner startup **polos**, warna hanya kalau diaktifkan lewat env **`NO_BANNER`**… **catatan**: `NO_BANNER` untuk **mematikan** banner; warna diaktifkan lewat `BANNER_COLOR=1`. Semua env memakai prefix `SAWANGFR_`? **Tidak** — sesuai permintaan: nama env `NO_BANNER` dan `BANNER_COLOR` (tanpa prefix).
3. GitHub Actions: **satu runner (ubuntu-latest)** yang mem-build semua target. Karena cgo, target dicapai lewat **cross-compiler per target** (lihat §3.3 untuk konsekuensi jujurnya).
4. Release notes **terkelompok** per Conventional Commit + menyebut tanggal dan daftar artefak di akhir.
5. Versi produk dari **tag git** dengan **Semantic Versioning** yang divalidasi (`vMAJOR.MINOR.PATCH`, boleh `-prerelease`); tag non-semver ditolak workflow.
6. ERD wajib Mermaid dengan tipe jujur (aturan ini juga sudah ditulis di `AGENTS.md`).
7. **Judul halaman** di seluruh aplikasi memakai nama produk **"Sawang Face Recognition"** (title tab, error page, kicker login), bukan slug repo.
8. **Throttle antrean training per person**: kandidat review hanya disimpan bila `now - persons.last_review_at >= 1 menit`; waktu terakhir dicatat di kolom baru `persons.last_review_at`. Lookup `identify` tetap berjalan seperti biasa, hanya penyimpanan review yang dibatasi.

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

```
   ____    _    __        ___    _   _  ____    _____ ____
  / ___|  / \   \ \      / / \  | \ | |/ ___|  |  ___|  _ \
  \___ \ / _ \   \ \ /\ / / _ \ |  \| | |  _   | |_  | |_) |
   ___) / ___ \   \ V  V / ___ \| |\  | |_| |  |  _| |  _ <
  |____/_/   \_\   \_/\_/ /   \_\_| \_|\____|  |_|   |_| \_\
```
Wordmark **SAWANG FR** ASCII 5 baris, **lebar maksimum 60 kolom** (aman di terminal 80 kolom termasuk `cmd.exe`), hanya karakter ASCII supaya tidak jadi mojibake di code page Windows lama. Padding kiri 2 spasi agar tidak menempel tepi.

Alternatif (kalau ingin lebih "brand"): blok art logo sawangfr (bentuk bulat) 4 baris. Usul final: wordmark teks (lebih mudah dipelihara, tidak pecah di font terminal yang berbeda).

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

### 3.3 GitHub Actions — 3 runner per OS, satu release gabungan
Trigger: push tag `v[0-9]+\.[0-9]+\.[0-9]+` (validasi semver, prerelease `-rc.1` juga diterima) dan `workflow_dispatch` dengan input `tag`.

Matriks target (semua di `ubuntu-latest`):

| Target | Cara build | Catatan |
|---|---|---|
| linux/amd64 | `CGO_ENABLED=1` native | paket apt: libdlib-dev, libjpeg, openblas |
| linux/arm64 | `CGO_ENABLED=1 GOARCH=arm64` + `gcc-aarch64-linux-gnu` | butuh sysroot dlib arm64 → **kemungkinan gagal** |
| darwin/amd64 | `CGO_ENABLED=1 GOOS=darwin` + `osxcross` | butuh SDK Apple (lisensi) → **kemungkinan gagal** |
| darwin/arm64 | idem arm64 | idem |
| windows/amd64 | `CGO_ENABLED=1 GOOS=windows` + `x86_64-w64-mingw32` + dlib mingw | butuh dlib hasil build mingw |
| windows/arm64 | ~~dihapus~~ | **tidak jadi target** (sesuai keputusan: arch arm di Windows dihilangkan) |

**Keputusan arsitektur yang jujur (wajib disepakati):** klaim "Go bisa build semua OS dari satu OS" benar **hanya untuk pure Go**. Karena project ini cgo + dlib, tiap target non-linux butuh toolchain + library dlib untuk OS tersebut. Dua pilihan:
- **A. Tetap satu runner** → pakai `zig cc` / `osxcross` / mingw + build dlib untuk target tsb. Kompleks, rawan, dan untuk darwin/dlib paling rapuh.
- **B. Rilis nyata per OS** (rekomendasi tetap): linux/amd64 + linux/arm64 di ubuntu, darwin amd64+arm64 di macOS runner, windows amd64 di windows runner. Hasilnya bisa di-jalankan; jumlah runner tetap 3 (bukan 6).
- **C. Rilis tanpa cgo** (build tag `noface`): binary kecil untuk semua target, **fitur face mati**. Tidak layak untuk produk ini.

**Keputusan akhir: opsi B (3 runner per OS), tapi artefak dikumpulkan lalu diunggah dalam SATU release dari SATU job `publish`** — bukan tiga release terpisah.

Struktur workflow:
- job `build` (matriks 5 target: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64) → `actions/upload-artifact` per target ke artefak workflow (bukan Release).
- job `publish` (`needs: build`, `runs-on: ubuntu-latest`) → unduh semua artefak matriks, buat `checksums.txt` gabungan, generate release notes, lalu **satu** `gh release create <tag> --notes-file ... <semua file>`.
  - Jadi 1 tag = 1 release berisi semua file (5 binary + checksums), sesuai permintaan "file-nya barengan".
- Tag non-semver (`v[0-9]+.[0-9]+.[0-9]+` saja, tanpa prerelease sesuai keputusan #3) → gagal di langkah validasi, tidak ada release.

Artefak penamaan: `sawangfr-<os>-<arch>[.exe]`, contoh `sawangfr-linux-amd64`, `sawangfr-darwin-arm64`, `sawangfr-windows-amd64.exe`.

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

```sql
-- v3 -> v4: penanda waktu kandidat review per person
ALTER TABLE persons ADD COLUMN last_review_at DATETIME;
```

**ERD skema v4:**

```mermaid
erDiagram
    persons ||--o{ vectors : "punya referensi"
    persons ||--o{ identify_reviews : "kandidat match"
    persons ||--o{ identify_log : "hasil identify"

    persons {
        TEXT id PK
        TEXT name UK "NOT NULL, UNIQUE COLLATE NOCASE"
        TEXT photo "NULL, path di storage/photos"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
        DATETIME last_review_at "NULL = belum pernah, dipakai throttle 1 menit"
    }
    vectors {
        TEXT id PK
        TEXT person_id FK "NOT NULL, ON DELETE CASCADE"
        BLOB embedding "NOT NULL"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
    identify_reviews {
        TEXT id PK
        TEXT person_id FK "NOT NULL, ON DELETE CASCADE"
        REAL distance "NOT NULL, CHECK (distance > 0)"
        TEXT photo_path "NOT NULL"
        TEXT box_json "NOT NULL"
        BLOB embedding "NOT NULL"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
    identify_log {
        INTEGER id PK "AUTOINCREMENT"
        TEXT person_id FK "NULL, ON DELETE SET NULL"
        REAL distance "NOT NULL"
        TEXT status "NOT NULL"
        TEXT source "NOT NULL"
        TEXT request_id "NOT NULL DEFAULT ''"
        DATETIME created_at "NOT NULL DEFAULT CURRENT_TIMESTAMP"
    }
    api_keys {
        TEXT id PK
        TEXT name "NOT NULL"
        TEXT prefix "NOT NULL"
        TEXT suffix "NOT NULL DEFAULT ''"
        TEXT hash UK "NOT NULL, sha256 hex 64"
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

Catatan (ditegakkan **di kode**, bukan di skema — jangan dipalsukan sebagai `VARCHAR(n)`):
- `persons.name`: 1–64 karakter (handler `enroll`/`renamePersonDash`).
- `vectors.embedding`: 128 × float32 = 512 byte (`store.EncodeEmbedding`).
- `identify_log.status`: `MATCH` | `UNKNOWN` (kode `matchFace`); `source`: `api` | `playground`.
- `api_keys.prefix`: 8 karakter pertama key; `suffix`: 4 karakter terakhir (`auth.KeyParts`); `hash`: sha256 hex (64).
- Index: `vectors_person_id`, `identify_reviews_created`, `identify_log_created_at`.

## 4. Fase
- [ ] F1 — htmx penuh via `import "htmx.org"`; hapus vendor/public/script tag; verifikasi navigasi + E2E
- [ ] F2 — Banner ASCII art + `BANNER_COLOR`/`NO_BANNER` + ldflags versi (`dev (+N commits, dirty)`); test
- [ ] F3 — Judul "Sawang Face Recognition" lewat `AppName` + test di `TestAllPagesRenderFullLayout`
- [ ] F4 — Throttle review 1 menit: kolom `persons.last_review_at`, `TryCreateReview`, setting `review_min_gap_seconds` + test
- [ ] F5 — `.github/workflows/release.yml`: validasi tag semver, matriks 5 target, `publish` mengunggah SATU release berisi semua file
- [ ] F6 — `release_notes.py`: kelompok commit + kontributor + artefak + checksums; fixture test
- [ ] F7 — Verifikasi: `make test`, `./test.sh` 9/9, `make e2e`, `make web`, `make build`, banner TTY/non-TTY
- [ ] F8 — Arsip PLAN + commit

**Alur fase:**

```mermaid
flowchart TD
    F1["F1 — htmx via Vite"] --> F7["F7 — Verifikasi penuh"]
    F2["F2 — Banner ASCII art"] --> F7
    F3["F3 — Judul produk"] --> F7
    F4["F4 — Throttle review 1 menit"] --> F7
    F5["F5 — Workflow release"] --> F6["F6 — Release notes + kontributor"]
    F6 --> F7
    F7 --> F8["F8 — Arsip + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6,F7,F8 todo
```

## 5. Risiko
1. **cgo vs "satu runner"**: tanpa toolchain + dlib per target, binary non-linux tidak akan berfungsi (bukan sekadar gagal build). Ini alasan rekomendasi B (3 runner, 5 target). Kalau tetap A, harus menerima risiko gagal/rapuh di darwin/windows.
2. **htmx via bundle**: urutan init penting (`htmx` sebelum `legacy.js`); diuji E2E.
3. **Banner di CI**: log kotor; workflow menyetel `NO_BANNER=1`.
4. **Semver**: tag non-`vX.Y.Z` ditolak workflow → rilis tidak terbit (disengaja, mencegah tag sampah).
5. **Release notes**: commit non-konvensional masuk "Lainnya" agar tidak hilang; merge commit dilewati.
6. **Binary besar** (~60 MB karena dlib) → artefak + checksum.
7. **Throttle 1 menit** berarti identifikasi berulang dalam <1 menit tidak menambah kandidat; ini disengaja, tapi bisa menghilangkan contoh wajah yang berbeda (sudut lain). Mitigasi: jarak waktu bisa diubah lewat setting `review_min_gap_seconds`.
8. **Ganti judul** menyentuh template error yang juga dirender tanpa sesi; dicek lewat test render semua halaman (termasuk 404).

## 6. Pertanyaan terbuka
1. Banner ASCII art: pakai wordmark `SAWANG FR` (usulan di §3.2.1, lebar ≤56 kolom) atau blok art logo bulat 4 baris?
2. Throttle: gap 1 menit itu dihitung per **person** (setelah match) — apakah juga perlu berlaku untuk kasus kandidat yang sama sekali beda person? Usul: hanya per person, sesuai permintaan.
3. `last_review_at` di `persons`: apakah perlu juga ditampilkan di dashboard/tabel dataset (kolom "terakhir jadi kandidat")? Usul: tidak, cukup kolom internal.
4. Judul: apakah nama produk juga harus dipakai di `@title` swagger dan nama window/`<h1>` login, atau hanya `<title>` + kicker? Usul: `<title>`, kicker, dan swagger `@title`.
5. Rilis: aset wajib menyertakan `models/*.dat` (dlib) di release, atau cukup binary (user ambil model dari repo)? Usul: cukup binary + `checksums.txt`, karena model di-`go:embed`.
6. Tag lama: karena belum ada tag sama sekali, rilis pertama pakai `v1.0.0`? Usul: ya.

## 7. Perubahan WALKTHROUGHS
- Tidak ada perubahan.
