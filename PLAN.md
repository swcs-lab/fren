# PLAN — htmx via Vite, banner startup, CI release multi-OS, ERD jujur

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- **htmx** saat ini di-vendor ke `web/public/htmx.min.js` (di-copy oleh `deno task vendor`) dan dimuat lewat `<script src="/static/htmx.min.js" defer>` di `layouts/app.html`. Artinya aset ini di luar bundle Vite: tidak ikut minify/hash/cache-busting dan harus disalin manual tiap build.
- **Startup** hanya mencetak satu baris `2026/12/08 09:02:09 sawangfr listening on :5050`. Untuk produk yang dijual, terminal pertama adalah kesan pertama — perlu banner branding (produk, versi, build, OS/arch, port, path storage).
- **Distribusi**: belum ada CI/CD maupun artefak rilis. Build saat ini hanya lokal/Docker, dan Dockerfile memakai cgo (dlib) sehingga tidak bisa langsung dipakai untuk rilis lintas OS tanpa dlib terpasang.
- **Dokumentasi skema**: PLAN sebelumnya menampilkan ERD, tetapi tipe data di diagram sempat tidak jujur (mis. `confidence REAL NOT NULL` tidak ada, `dim INTEGER NOT NULL` padahal nullable) dan tidak mencantumkan panjang/constraint yang sebenarnya.
- Tidak ada `.github/` dan belum ada tag rilis.

## 2. Tujuan
1. htmx diimpor dari `web/src/main.js` (`import "htmx.org"`) sehingga ikut bundle Vite; hapus `public/htmx.min.js`, script tag, dan task `vendor`.
2. Banner startup profesional (ASCII branding + info build) yang tampil sekali saat app berjalan, tidak berisik di log selanjutnya, dan aman untuk CI/`healthcheck`/Docker (bisa dimatikan).
3. GitHub Actions: build 3 OS × 2 arsitektur (linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64, windows/arm64) → release baru bertag, dengan **release notes terkelompok** dari commit (bukan daftar mentah).
4. ERD jujur: tipe data sesuai SQL, `NOT NULL`/`UNIQUE`/`CHECK`/`DEFAULT`/`REFERENCES` ditulis apa adanya, dan panjang kolom (`VARCHAR(n)`) ditulis hanya kalau memang dibatasi di kode.

## 3. Perubahan (rencana teknis)

### 3.1 htmx masuk bundle Vite
- `web/src/main.js`: `import "htmx.org";` **sebelum** `./legacy.js` (legacy memakai `window.htmx` untuk `htmx.ajax`/`htmx.process`).
- `web/public/templates/layouts/app.html`: hapus `<script src="/static/htmx.min.js" defer></script>`.
- `web/public/htmx.min.js` dihapus (file generated, tidak lagi dipakai).
- `web/package.json`: hapus script `vendor`; `Makefile` target `web` jadi `deno install && deno task build`.
- Catatan urutan eksekusi: bundle Vite di-load dengan `type="module"` (defer implisit), sehingga htmx siap sebelum elemen di-scan? **Perlu uji**: htmx memproses DOM saat load; kalau atribut `hx-*` sudah ada di HTML server-side, htmx tetap memprosesnya setelah init (`htmx.process(document.body)` otomatis). Bundel tetap di akhir body seperti sekarang.
- Verifikasi: `grep -r "htmx.min.js"` = 0; Network tab tidak ada request `/static/htmx.min.js`; navigasi sidebar & form htmx tetap jalan; E2E lama tetap hijau.

### 3.2 Banner startup
- File baru `cmd/sawangfr/banner.go` (+ `banner_test.go`):
  - `printBanner(w io.Writer, info BannerInfo)` — ASCII logo sederhana (tanpa warna ANSI agar aman di Windows `cmd`), berisi: nama produk, versi, commit, tanggal build, Go version, OS/arch, port, path storage, dan URL dashboard + health.
  - Warna **opt-in** hanya kalau `w` adalah TTY dan `NO_COLOR` tidak diset; default polos.
- Info build lewat `-ldflags` (variabel `var version`, `commit`, `buildDate` di `main`), dengan fallback `debug.ReadBuildInfo()` bila kosong.
- Dimatikan saat: argumen CLI selain `serve` (mis. `healthcheck`, `vector`, `learn`, `test`), `SAWANGFR_NO_BANNER=1`, atau `IS_DOCKER` (opsional; di Docker log lebih baik ringkas). Usul: tetap tampil di Docker sekali (branding), tapi bisa dimatikan env.
- Log `listening on :port` tetap ada (untuk smoke test/healthcheck), dicetak setelah banner.

### 3.3 GitHub Actions release multi-OS
- `.github/workflows/release.yml`, trigger: push tag `v*` (dan `workflow_dispatch` dengan input tag untuk uji).
- **Masalah utama**: `internal/face` memakai `go-face` (cgo + dlib). Cross-compile ke 6 target tanpa dlib tidak mungkin.
  - **Opsi A (disarankan)**: build matrix di runner asli per OS/arch: `ubuntu-latest` (amd64), `ubuntu-24.04-arm` (arm64), `macos-13` (amd64), `macos-14` (arm64), `windows-latest` (amd64), `windows-11-arm` (arm64). Pasang dlib/libjpeg/openblas lewat package manager per OS (apt / brew / vcpkg-choco). Ini menghasilkan binary **asli** per platform.
  - **Opsi B (fallback)**: rilis tanpa cgo (build tag `noface`) → binary tanpa fitur face; tidak berguna untuk produk ini.
  - Risiko yang harus disepakati: **windows-arm64** butuh `dlib` yang tidak tersedia via vcpkg untuk arm64; kalau gagal, target itu ditandai `continue-on-error` dan dilaporkan di release notes (tidak menggagalkan rilis).
- Artefak: `sawangfr-<os>-<arch>[.exe]` + `checksums.txt` (sha256), diunggah ke GitHub Release.
- Tag otomatis: workflow membuat tag `v<YYYY.MM.DD>-<short-sha>` bila dipicu manual, atau memakai tag yang sudah di-push.
- **Release notes terkelompok**: `.github/scripts/release_notes.sh` (atau langkah `actions/github-script`) yang mengambil commit sejak tag sebelumnya, lalu mengelompokkan berdasarkan prefix Conventional Commit:
  ```markdown
  ## ✨ Features
  - feat(ui): ... (`abc1234`)
  ## 🐛 Fixes
  ## ♻️ Refactor
  ## 🧪 Tests
  ## 📝 Docs
  ## 🔧 Chores
  ## 💥 Breaking changes   (commit dengan `!:` atau footer BREAKING CHANGE)
  ## 📦 Builds / CI
  ```
  - Commit yang tidak cocok prefix → grup "Lainnya", tidak ada yang hilang.
  - Commit merge `Merge pull request` dilewati.
  - Grup kosong tidak ditampilkan.
- File pendukung: `.github/scripts/release_notes.py` (Python stdlib, mudah diuji) + test lokal dengan fixture log git.

### 3.4 ERD jujur (dokumentasi)
- Tulis ulang ERD di PLAN/WALKTHROUGHS dengan tipe nyata dari `internal/store/store.go` (SQLite):
  - `persons`: `id TEXT PK`, `name TEXT NOT NULL UNIQUE COLLATE NOCASE` (batas 64 karakter ditegakkan di handler, **bukan** di skema), `photo TEXT NULL`, `created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP`.
  - `vectors`: `id TEXT PK`, `person_id TEXT NOT NULL FK → persons(id) ON DELETE CASCADE`, `embedding BLOB NOT NULL` (128 × float32 = 512 byte, ditegakkan kode), `created_at`.
  - `identify_reviews`: `id TEXT PK`, `person_id TEXT NOT NULL FK ON DELETE CASCADE`, `distance REAL NOT NULL CHECK (distance > 0)`, `photo_path TEXT NOT NULL`, `box_json TEXT NOT NULL`, `embedding BLOB NOT NULL`, `created_at`.
  - `identify_log`: `id INTEGER PK AUTOINCREMENT`, `person_id TEXT NULL FK ON DELETE SET NULL`, `distance REAL NOT NULL`, `status TEXT NOT NULL` (MATCH/UNKNOWN di kode), `source TEXT NOT NULL` (api/playground), `request_id TEXT NOT NULL DEFAULT ''`, `created_at`.
  - `api_keys`: `id TEXT PK`, `name TEXT NOT NULL`, `prefix TEXT(8) NOT NULL` (panjang ditegakkan `auth.KeyParts`), `suffix TEXT NOT NULL DEFAULT ''` (4 karakter di kode), `hash TEXT NOT NULL UNIQUE` (sha256 hex 64), `created_at`, `last_used_at DATETIME NULL`, `revoked_at DATETIME NULL`.
  - `settings`: `key TEXT PK`, `value TEXT NOT NULL`, `updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP`.
- Aturan baru: kalau panjang/format ditegakkan **di kode**, tulis di catatan ERD ("ditegakkan handler/auth"), jangan pura-pura jadi `VARCHAR(n)`.

## 4. Fase
- [ ] F1 — htmx dipindah ke `import "htmx.org"` di main.js; hapus vendor/public file; verifikasi navigasi + E2E
- [ ] F2 — Banner startup (`banner.go` + test) + ldflags versi/commit/tanggal; hormati `NO_COLOR`, non-TTY, dan mode CLI
- [ ] F3 — `.github/workflows/release.yml`: 6 target, checksums, artefak → Release
- [ ] F4 — Release notes terkelompok (script + fixture test), dipakai workflow
- [ ] F5 — ERD jujur ditulis ulang di dokumentasi (tipe, constraint, catatan penegakan di kode)
- [ ] F6 — Verifikasi: `make test`, `./test.sh` 9/9, `make e2e`, `make web`, `make build`; banner dicek di TTY dan non-TTY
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
1. **htmx via bundle**: htmx memproses DOM saat init. Karena bundle `type="module"` dimuat setelah body, elemen sudah ada — tapi `hx-boost`/`hx-trigger` pada elemen yang di-render server harus tetap terproses. Diuji lewat E2E (navigasi sidebar, search datatable, submit form).
2. **Banner di CI**: banyak output mengotori log runner. Mitigasi: env `SAWANGFR_NO_BANNER=1` dipakai di workflow/test.
3. **cgo lintas OS**: build Windows/macOS butuh dlib di runner. macOS via brew mudah, Windows via vcpkg (amd64 OK, arm64 belum tentu). Kegagalan target arm64 Windows tidak memblok rilis, tapi diberi tanda jelas di release notes.
4. **Ukuran binary**: dlib statis membuat binary besar (~60 MB). Artefak rilis tetap di-upload apa adanya + checksum.
5. **ERD jujur**: beberapa constraint tidak ada di skema (panjang nama, status enum). Ditulis sebagai catatan, bukan kolom bohongan.
6. **Release notes**: pengelompokan berbasis prefix commit; commit non-konvensional masuk "Lainnya" agar tidak hilang.

## 6. Pertanyaan terbuka
1. Banner: perlu **warna ANSI** (hanya TTY) atau polos saja supaya aman di Windows `cmd`? Usul: polos + opsi warna via `SAWANGFR_BANNER_COLOR=1`.
2. Target rilis: 6 target (linux/darwin/windows × amd64/arm64) atau cukup 4 (tanpa windows-arm64) karena dlib arm64 Windows belum tersedia? Usul: 6 target, windows-arm64 `continue-on-error`.
3. htmx: impor penuh (`import "htmx.org"`) atau versi kecil (`htmx.org/dist/htmx.esm.js`)? Usul: penuh (ukuran kecil, ~50 KB).
4. Release notes: perlu menyebutkan tanggal & daftar artefak di badan release? Usul: ya, ringkas di akhir.
5. Versi produk untuk banner: ambil dari tag git (`v1.2.3`) atau `@version` swagger? Usul: tag git, fallback `dev`.

## 7. Perubahan WALKTHROUGHS
- Tidak ada perubahan.
