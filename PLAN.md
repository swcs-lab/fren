# PLAN — htmx via Vite, banner startup, CI release satu runner, ERD jujur

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- **htmx** di-vendor ke `web/public/htmx.min.js` (di-copy `deno task vendor`) lalu dimuat `<script src="/static/htmx.min.js" defer>`. Aset di luar bundle Vite: tanpa hash/cache-busting, harus di-copy manual tiap build.
- **Startup** hanya mencetak `sawangfr listening on :PORT`. Produk yang dijual butuh branding di terminal.
- **Distribusi**: belum ada CI/CD. **Fakta penting**: `internal/face` memakai `go-face` yang **wajib cgo** (dlib). `CGO_ENABLED=0 go build` gagal (`undefined: gofface.NewRecognizer`), jadi matriks build lintas OS **tidak mungkin** hanya dengan `GOOS/GOARCH` di ubuntu — binary hasilnya akan mati di bagian face.
- **Dokumentasi skema**: ERD sebelumnya tidak jujur (tipe/constraint tidak sesuai SQL, panjang kolom dikarang).

## 2. Tujuan (sesuai jawaban)
1. htmx diimpor di `web/src/main.js` dengan **versi penuh** (`import htmx from "htmx.org"`), hapus file vendor + script tag + task `vendor`.
2. Banner startup **polos**, warna hanya kalau diaktifkan lewat env **`NO_BANNER`**… **catatan**: `NO_BANNER` untuk **mematikan** banner; warna diaktifkan lewat `BANNER_COLOR=1`. Semua env memakai prefix `SAWANGFR_`? **Tidak** — sesuai permintaan: nama env `NO_BANNER` dan `BANNER_COLOR` (tanpa prefix).
3. GitHub Actions: **satu runner (ubuntu-latest)** yang mem-build semua target. Karena cgo, target dicapai lewat **cross-compiler per target** (lihat §3.3 untuk konsekuensi jujurnya).
4. Release notes **terkelompok** per Conventional Commit + menyebut tanggal dan daftar artefak di akhir.
5. Versi produk dari **tag git** dengan **Semantic Versioning** yang divalidasi (`vMAJOR.MINOR.PATCH`, boleh `-prerelease`); tag non-semver ditolak workflow.
6. ERD wajib Mermaid dengan tipe jujur (aturan ini juga sudah ditulis di `AGENTS.md`).

## 3. Perubahan (rencana teknis)

### 3.1 htmx versi penuh via Vite
- `web/src/main.js`: `import "htmx.org";` (versi penuh, bukan ESM minimal) **sebelum** `./legacy.js`.
- `web/public/templates/layouts/app.html`: hapus `<script src="/static/htmx.min.js" defer></script>`.
- Hapus `web/public/htmx.min.js`; hapus script `vendor` di `web/package.json`; `Makefile` `web:` → `cd web && deno install && deno task build`.
- Uji: `grep -r "htmx.min.js"` = 0; tidak ada request `/static/htmx.min.js` di Network; navigasi sidebar, search datatable, submit form tetap jalan; E2E hijau.

### 3.2 Banner startup
- `cmd/sawangfr/banner.go` + `banner_test.go`:
  - `printBanner(w io.Writer, info BannerInfo)`; ASCII polos default.
  - Isi: nama produk, versi semver, commit pendek, tanggal build, Go version, OS/arch, port, path storage, URL dashboard, URL health.
  - Warna: default **mati**. Aktif hanya bila `BANNER_COLOR=1` **dan** `w` adalah TTY **dan** `NO_COLOR` tidak diset.
  - Mati total bila `NO_BANNER=1`, atau argumen CLI bukan `serve` (mis. `healthcheck`, `vector`, `learn`, `test`).
- ldflags: `-X main.version=... -X main.commit=... -X main.buildDate=...`, fallback `debug.ReadBuildInfo()` → `dev`.
- Log `listening on :PORT` tetap dicetak (setelah banner) untuk smoke test.

### 3.3 GitHub Actions — satu runner, target multi-OS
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

Workflow ditulis **fleksibel**: satu job `build` dengan matriks `os × arch`, default konfigurasi B; A bisa dicoba dengan mengganti `runs-on: ubuntu-latest` + langkah toolchain. Fase F3 menguji B; bila kamu tetap mau A, dicatat sebagai eksperimen terpisah.

Artefak: `sawangfr-<os>-<arch>[.exe]` + `checksums.txt` (sha256) → GitHub Release pada tag tersebut.

### 3.4 Release notes terkelompok
`.github/scripts/release_notes.py` (stdlib) + fixture test lokal:
- Ambil commit sejak tag sebelumnya (`git log <prev>..<tag>`), lewati commit merge.
- Kelompokkan per prefix Conventional Commit:
  - `feat` → **✨ Features**, `fix` → **🐛 Fixes**, `refactor` → **♻️ Refactor**, `perf` → **⚡ Performance**, `test` → **🧪 Tests**, `docs` → **📝 Docs**, `style` → **🎨 Style**, `chore` → **🔧 Chores**, `build`/`ci` → **📦 Build & CI**
  - `type(scope)!:` atau footer `BREAKING CHANGE` → **💥 Breaking changes** (menggantikan grup aslinya)
  - Selain itu → **🗂 Lainnya** (tidak ada yang hilang)
- Ekor release notes: ✅ daftar artefak + sha256, tanggal rilis, perbandingan `prev...tag`.
- Grup kosong tidak ditampilkan. Output dipakai `gh release create --notes-file`.

### 3.5 ERD jujur
- Ditulis ulang dengan tipe sesuai `internal/store/store.go`, plus catatan penegakan di kode. (Lihat §3.6 diagram.)

### 3.6 Skema saat ini (tidak ada perubahan skema di PLAN ini)
PLAN ini **tidak** mengubah skema; ERD di bawah adalah kondisi **sekarang** setelah schemaVersion 3 (untuk dokumentasi).

**ERD skema v3:**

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
- [ ] F2 — Banner startup polos + `BANNER_COLOR`/`NO_BANNER` + ldflags versi; test
- [ ] F3 — `.github/workflows/release.yml`: validasi tag semver, matriks target, checksums, upload release
- [ ] F4 — `release_notes.py` terkelompok + fixture test; dipakai workflow
- [ ] F5 — ERD jujur didokumentasikan (sudah di §3.6; salin ke README bila perlu)
- [ ] F6 — Verifikasi: `make test`, `./test.sh` 9/9, `make e2e`, `make web`, `make build`, banner TTY/non-TTY
- [ ] F7 — Arsip PLAN + commit

**Alur fase:**

```mermaid
flowchart TD
    F1["F1 — htmx via Vite"] --> F6["F6 — Verifikasi penuh"]
    F2["F2 — Banner startup"] --> F6
    F3["F3 — Workflow release"] --> F4["F4 — Release notes terkelompok"]
    F4 --> F6
    F5["F5 — ERD jujur"] --> F6
    F6 --> F7["F7 — Arsip + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6,F7 todo
```

## 5. Risiko
1. **cgo vs "satu runner"**: tanpa toolchain + dlib per target, binary non-linux tidak akan berfungsi (bukan sekadar gagal build). Ini alasan rekomendasi B (3 runner, 5 target). Kalau tetap A, harus menerima risiko gagal/rapuh di darwin/windows.
2. **htmx via bundle**: urutan init penting (`htmx` sebelum `legacy.js`); diuji E2E.
3. **Banner di CI**: log kotor; workflow menyetel `NO_BANNER=1`.
4. **Semver**: tag non-`vX.Y.Z` ditolak workflow → rilis tidak terbit (disengaja, mencegah tag sampah).
5. **Release notes**: commit non-konvensional masuk "Lainnya" agar tidak hilang; merge commit dilewati.
6. **Binary besar** (~60 MB karena dlib) → artefak + checksum.

## 6. Pertanyaan terbuka
1. Untuk §3.3: tetap **satu runner ubuntu** (opsi A, risiko tinggi di darwin/windows) atau **3 runner per OS** (opsi B, hasil dijamin jalan)? Usul: B.
2. Banner: ascii art logo (2–4 baris) atau wordmark teks saja? Usul: wordmark + garis, tanpa art besar.
3. Format tag: `v1.2.3` saja, atau perlu `v1.2.3-rc.1`? Usul: dukung prerelease.
4. Release notes: sertakan daftar kontributor/authors? Usul: tidak (repo internal).
5. Checksums: satu file `checksums.txt` gabungan atau per-artefak `.sha256`? Usul: satu file gabungan.
6. Versi di banner saat build lokal (tanpa ldflags): tampilkan `dev (+5 commit, dirty)`? Usul: `dev`, plus commit pendek bila ada.

## 7. Perubahan WALKTHROUGHS
- Tidak ada perubahan.
