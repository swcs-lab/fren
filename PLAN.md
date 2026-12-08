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

## 2. Tujuan (sesuai jawaban)
1. htmx diimpor **versi penuh** di `web/src/main.js` (`import "htmx.org"`); hapus `public/htmx.min.js`, script tag, dan task `vendor`.
2. Banner startup: **ASCII art frame foto berisi wajah** (lihat §3.2.1), polos; warna opt-in `BANNER_COLOR=1`; matikan lewat `NO_BANNER=1`.
3. GitHub Actions: **2 target** (linux/amd64, windows/amd64) di runner masing-masing, dan **semua file diunggah ke SATU release** pada tag yang sama.
4. Release notes **terkelompok** per Conventional Commit + tanggal + daftar artefak + **kontributor**.
5. Versi dari **tag git `vX.Y.Z`** (semver ketat, tanpa prerelease).
6. ERD wajib Mermaid dengan tipe jujur (aturan juga ada di `AGENTS.md`).
7. **Judul halaman** memakai nama produk **"Sawang Face Recognition"** di seluruh app (title, kicker, error page), bukan slug repo.
8. **Antrean training menerima semua foto berpenghasilan wajah** (MATCH maupun UNKNOWN), tetapi **throttle per person**: hanya disimpan bila `now - persons.last_insert_review_at >= 1 menit`. Foto tanpa wajah tidak pernah disimpan.
9. **Skema: tipe kolom jujur** — `id` & semua FK → `VARCHAR(36)`; `persons.name`, `api_keys.name/prefix/suffix/hash`, `identify_reviews.photo_path/box_json`, `identify_log.status/source/request_id` → `VARCHAR`.
10. **Audit request API** — tabel `identify_logs` (di-rename dari `identify_log`) + kolom `request`/`response` (`TEXT` JSON apa adanya, **tanpa** pemangkasan), `review_id` (FK `identify_reviews`), `api_key_id` (FK `api_keys`, NULL untuk sesi dashboard).
11. **ID selalu UUIDv7** di semua tabel yang memakai `id` bertipe `VARCHAR(36)`; `identify_logs.id` tetap `INTEGER AUTOINCREMENT` (bukan UUID) karena itu log sekuensial.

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

### 3.6 Antrean training: semua foto berwajah + throttle per person
- **Semua foto dengan ≥1 wajah masuk kandidat review**, MATCH maupun UNKNOWN. Foto tanpa wajah **tidak pernah** masuk (`len(dets) == 0` → return).
- Untuk UNKNOWN, `person_id` di review = person hasil pilihan reviewer? Tidak: kandidat UNKNOWN disimpan dengan `person_id` = person terdekat **hanya bila** ada kandidat; kalau tidak ada sama sekali, review disimpan dengan `person_id` NULL (artinya "belum ditentukan") dan baru diisi saat review diputuskan.
  - Konsekuensi: `identify_reviews.person_id` jadi **NULLABLE** (sebelumnya NOT NULL).
- Throttle per person memakai kolom **`persons.last_insert_review_at`** (ganti nama dari usulan `last_review_at`).
  - Review dengan `person_id` NULL tidak bisa di-throttle per person → dibatasi lewat setting global `review_min_gap_seconds` terhadap review NULL terakhir (mencegah spam dari foto orang tak dikenal).
- `TryCreateReview(...)` atomik: cek gap → insert review → `UPDATE persons SET last_insert_review_at=CURRENT_TIMESTAMP` (bila person_id ada). Default gap 60 detik, bisa diubah lewat setting.
- Skenario 1: wajah yang sama di-identify 10× dalam 5 detik → hanya **1** kandidat.
- Skenario 2: Playground upload foto **tanpa** wajah → tidak ada review, hanya redirect "no face detected".
- Skenario 3: Playground upload foto berisi wajah orang tak dikenal → **masuk** review (UNKNOWN, `person_id` NULL) → muncul di Training untuk diputuskan.

### 3.7 Skema setelah perubahan (schemaVersion 4)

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
  person_id  VARCHAR(36) REFERENCES persons(id) ON DELETE CASCADE, -- NULL = UNKNOWN
  distance   REAL NOT NULL CHECK (distance >= 0),                  -- UNKNOWN bisa 0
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
        REAL distance "NOT NULL, CHECK (distance >= 0)"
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
- `identify_reviews.distance` kini `>= 0` karena kandidat UNKNOWN ikut masuk (dulu `> 0`).
- `identify_logs.request`/`response` disimpan **apa adanya** (tanpa pemangkasan) sesuai keputusan #1; tetap dibatasi ukuran upload 10 MB di handler.
- `api_key_id` NULL untuk request dashboard/playground (sesi cookie), `review_id` NULL bila request tidak menghasilkan review.

### 3.7.1 Cara migrasi (v3 → v4)
SQLite tidak mendukung `ALTER COLUMN`, jadi implementasi memakai tabel bayangan sementara. **Nama bayangan itu tidak pernah muncul di dokumentasi/skema akhir** — di dokumen ini hanya ada skema final (§3.7) dan urutan langkah:

1. `PRAGMA foreign_keys=OFF`, mulai transaksi.
2. Buat tabel final dengan nama sementara berakhiran `__v4` (mis. `persons__v4`), salin data lama dengan `INSERT ... SELECT`.
3. `DROP TABLE <nama_lama>`, lalu `ALTER TABLE <nama__v4> RENAME TO <nama_final>`.
4. Buat ulang index, `PRAGMA foreign_keys=ON`, `PRAGMA user_version=4`, commit.
5. Gagal di tengah → rollback; `face.db` tidak berubah.

## 4. Fase
- [ ] F1 — htmx penuh via `import "htmx.org"`; hapus vendor/public/script tag; E2E navigasi
- [ ] F2 — Banner: `go:embed banner.txt`, art persis file itu, `NO_BANNER`/`BANNER_COLOR`, skip bila non-TTY/terminal < 90 kolom, ldflags versi (`dev (+N commits, dirty)`) + test
- [ ] F3 — Judul "Sawang Face Recognition" lewat `AppName` + assertion di `TestAllPagesRenderFullLayout`
- [ ] F4 — Skema v4: rename `identify_log`→`identify_logs`, VARCHAR(36) + UUIDv7, `last_insert_review_at`, `person_id` review NULLABLE, `distance >= 0`, kolom `request/response/review_id/api_key_id`, index baru; migrasi rebuild + test dari DB v3 berisi data
- [ ] F5 — Audit request: isi `request`/`response` JSON apa adanya, `api_key_id` dari middleware (NULL untuk sesi), `review_id` saat review dibuat
- [ ] F6 — Antrean review menerima semua foto berwajah (MATCH & UNKNOWN), tolak foto tanpa wajah; throttle `last_insert_review_at` ≥ 1 menit (`review_min_gap_seconds`)
- [ ] F7 — `.github/workflows/release.yml`: satu runner ubuntu, build linux/amd64 native + windows/amd64 via mingw+dlib, `publish` unggah SATU release + checksums
- [ ] F8 — `release_notes.py`: kelompok Conventional Commit + kontributor + artefak + checksums; fixture test
- [ ] F9 — Verifikasi: `make test`, `./test.sh` 9/9, `make e2e`, `make web`, `make build`, banner TTY/non-TTY
- [ ] F10 — Arsip PLAN + commit

**Alur fase:**

```mermaid
flowchart TD
    F1["F1 — htmx via Vite"] --> F9["F9 — Verifikasi penuh"]
    F2["F2 — Banner banner.txt"] --> F9
    F3["F3 — Judul produk"] --> F9
    F4["F4 — Skema v4 + rename identify_logs"] --> F5["F5 — Audit request/response"]
    F4 --> F6["F6 — Review semua wajah + throttle"]
    F5 --> F9
    F6 --> F9
    F7["F7 — Workflow satu runner"] --> F8["F8 — Release notes + kontributor"]
    F8 --> F9
    F9 --> F10["F10 — Arsip + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6,F7,F8,F9,F10 todo
```

## 5. Risiko
1. **cgo cross-compile Windows**: butuh mingw + dlib mingw. Waktu build pertama lebih lama (kompilasi dlib) dan cache bisa basi saat versi dlib berubah. Kalau ini dirasa terlalu rapuh, alternatifnya tetap 1 release dengan 2 job (ubuntu + windows) — struktur release tidak berubah.
2. **htmx via bundle**: urutan init penting (`htmx` sebelum `legacy.js`); diuji E2E.
3. **Banner di CI**: log kotor; workflow menyetel `NO_BANNER=1`.
4. **Semver**: tag non-`vX.Y.Z` ditolak workflow → rilis tidak terbit (disengaja, mencegah tag sampah).
5. **Release notes**: commit non-konvensional masuk "Lainnya" agar tidak hilang; merge commit dilewati.
6. **Binary besar** (~60 MB karena dlib) → artefak + checksum.
7. **Throttle 1 menit** berarti identifikasi berulang dalam <1 menit tidak menambah kandidat; ini disengaja, tapi bisa menghilangkan contoh wajah yang berbeda (sudut lain). Mitigasi: jarak waktu bisa diubah lewat setting `review_min_gap_seconds`.
8. **Review UNKNOWN** memakai `person_id` NULL sampai diputuskan; kalau reviewer tidak pernah memutuskan, review menggantung dan dipangkas `PruneReviews(14 hari)`. Antrean juga bisa didominasi wajah tak dikenal; throttle global `review_min_gap_seconds` untuk review NULL membatasinya.
9. **Banner 90 kolom** tidak tampil di terminal sempit (<100 kolom) dan di CI — sengaja, supaya tidak berantakan. Dicek dengan terminal sempit di test.
10. **Migrasi v4 membangun ulang 5 tabel** — data lama disalin; wajib diuji dari DB v3 berisi data nyata (persons/vectors/reviews/api_keys/log), dan file foto di disk tidak disentuh. Backup `storage/database/face.db` disarankan sebelum upgrade.
9. **`request`/`response` JSON** bisa memuat data pribadi (nama, jarak, base64 bila ada) dan memperbesar DB. Mitigasi: pangkas 8 KB, jangan simpan body biner, dan `PurgeOldLogs` tetap berlaku.
10. **`review_id`** hanya terisi bila review benar-benar dibuat (throttle MATCH distance>0); kalau gagal simpan review, `review_id` NULL — dicatat eksplisit, bukan galat.
11. **Ganti judul** menyentuh template error yang juga dirender tanpa sesi; dicek lewat test render semua halaman (termasuk 404).

## 6. Pertanyaan terbuka
1. Kandidat UNKNOWN dengan `person_id` NULL: saat reviewer menekan **Ya** tanpa memilih person, tombol harus disabled (sudah ada di halaman Training) — perlu tombol "Buat person baru dari sini"? Usul: ya, di fase terpisah setelah F6.
2. `identify_reviews.distance >= 0` sekarang mengizinkan 0. Untuk MATCH distance 0 (foto identik) tetap masuk antrean? Usul: **ya** masuk, karena foto asli tetap bisa dipakai menambah referensi.
3. `identify_logs` menyimpan JSON `response` termasuk embedding? Usul: **tidak**, response API memang tidak memuat embedding.
4. Kolom `request`/`response` tanpa pemangkasan: batas atas praktis = 10 MB upload. Perlu index/kompresi nanti? Usul: tidak untuk sekarang, catat sebagai `shortcut:` di kode.
5. Ada data `identify_log` lama (v3) → setelah rename jadi `identify_logs`, `request`/`response` NULL. Setuju tanpa backfill?

## 7. Perubahan WALKTHROUGHS
- Tidak ada perubahan.
