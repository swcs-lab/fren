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

- **Docker guard ganda**: `Dockerfile` menyetel `ENV IS_DOCKER=true` **dan** `-X main.dockerBuild=true`. Dua sumber kebenaran ini membuat seseorang bisa menimpa env (`docker run -e IS_DOCKER=false`) dan meloloskan mode CLI di container. Cukup `dockerBuild` dari ldflags.
- **Log request** mencetak `req=108.4 KB res=10.1 KB` (ada spasi antara angka dan unit). Lebih rapat dibaca tanpa spasi.

## 2. Tujuan (sesuai jawaban)
1. htmx diimpor **versi penuh** di `web/src/main.js` (`import "htmx.org"`); hapus `public/htmx.min.js`, script tag, dan task `vendor`.
2. Banner startup: **ASCII art `banner.txt` apa adanya**, polos; warna opt-in `BANNER_COLOR=1`; matikan `NO_BANNER=1`; dilewati bila non-TTY atau terminal < 100 kolom.
3. GitHub Actions: **satu runner linux/amd64** menghasilkan **dua** binary (linux + windows) via mingw+dlib, lalu **satu release** berisi semua file.
4. Release notes terkelompok per Conventional Commit + tanggal + artefak + **kontributor**.
5. Versi dari **tag git `vX.Y.Z`** (semver ketat, tanpa prerelease).
6. ERD wajib Mermaid dengan tipe jujur.
7. **Judul halaman** memakai nama produk **"Sawang Face Recognition"** di seluruh app.
8. **Antrean training menerima semua foto berwajah** (MATCH & UNKNOWN) **kecuali distance 0**, throttle per person ≥ 1 menit (`last_insert_review_at`).
9. **Skema: tipe kolom jujur** — `id` & semua FK → `VARCHAR(36)`; kolom teks pendek → `VARCHAR`.
10. **Audit request API** — `identify_logs` + `request`/`response` (TEXT JSON apa adanya), `review_id`, `api_key_id` (NULL untuk sesi dashboard).
11. **ID selalu UUIDv7** untuk kolom `VARCHAR(36)`; `identify_logs.id` tetap `INTEGER AUTOINCREMENT`.
12. **Hapus `IS_DOCKER`** — guard container hanya dari build flag `main.dockerBuild` (ldflags); **`healthcheck` tetap diizinkan** di container, hanya `vector`/`learn`/`test` yang ditolak.
13. **Format log tanpa spasi**: `req=108.4KB res=10.1KB` (basis 1024).
14. **Retensi otomatis cronjob harian 04:00 (TZ `Asia/Jakarta` di compose)**: `identify_logs` > 30 hari (`log_retention_days`) dan foto review menggantung > 14 hari (`PruneReviews`).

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

### 3.4 Docker guard: hanya `main.dockerBuild`
- Hapus `ENV IS_DOCKER=true` dari `Dockerfile`; pertahankan `-ldflags "-X main.dockerBuild=true"`.
- Hapus `IsDocker` dari `internal/config/config.go` (field + `envBool("IS_DOCKER", ...)`).
- `cmd/sawangfr/main.go`: guard jadi

  ```go
  // healthcheck WAJIB tetap boleh: Docker HEALTHCHECK memanggilnya.
  if dockerBuild == "true" && len(args) > 0 && args[0] != "healthcheck" {
      switch args[0] {
      case "vector", "learn", "test":
          return errors.New("test mode disabled in container")
      }
  }
  ```

  Artinya di image Docker: `serve`, `healthcheck`, dan tanpa argumen **selalu** jalan; `vector`/`learn`/`test` **selalu** ditolak — tidak ada env yang bisa menimpanya.
- Hapus `IS_DOCKER` dari `docker-compose.yml`; tambahkan `TZ: "Asia/Jakarta"` di compose (**bukan** di Dockerfile, supaya fleksibel per deployment), `.env.example`, `README.md`, `AGENTS.md` (termasuk "Env hanya IS_DOCKER dan JWT_SECRET" → "Env hanya `JWT_SECRET`").
- Test: `dockerBuild=true` + `vector/learn/test` → exit 1; `dockerBuild=true` + `healthcheck` → **tidak** ditolak guard (dicoba, hasil boleh gagal konek); tanpa flag → CLI boleh (perkuat `cli_test.go`).

### 3.5 Log request tanpa spasi
- `formatBytes(n)` → untuk log pakai `formatBytesCompact(n)` yang mengembalikan `108.4KB`, `16B`, `1.2MB` (tanpa spasi), **basis 1024** (sama dengan UI, nilai faktual). `formatBytes` lama tetap dipakai di tempat lain yang butuh spasi (bila ada).
- Ubah satu pemanggil di middleware `logging`: `req=%s res=%s` → nilai compact.
- Test: `TestFormatBytesCompact` (`16B`, `108.4KB`, `1.2MB`, `0B`).

### 3.6 Release notes terkelompok
`.github/scripts/release_notes.py` (stdlib) + fixture test lokal:
- Ambil commit sejak tag sebelumnya (`git log <prev>..<tag>`), lewati commit merge.
- Kelompokkan per prefix Conventional Commit:
  - `feat` → **✨ Features**, `fix` → **🐛 Fixes**, `refactor` → **♻️ Refactor**, `perf` → **⚡ Performance**, `test` → **🧪 Tests**, `docs` → **📝 Docs**, `style` → **🎨 Style**, `chore` → **🔧 Chores**, `build`/`ci` → **📦 Build & CI**
  - `type(scope)!:` atau footer `BREAKING CHANGE` → **💥 Breaking changes** (menggantikan grup aslinya)
  - Selain itu → **🗂 Lainnya** (tidak ada yang hilang)
- Ekor release notes: ✅ daftar artefak + `checksums.txt` (satu file gabungan), tanggal rilis, perbandingan `prev...tag`, dan **daftar kontributor** (`@username` dari `Co-authored-by` trailer + author commit, dedup, tanpa bot) — repo akan dibuka untuk kontributor luar, jadi kredit wajib.
- Grup kosong tidak ditampilkan. Output dipakai `gh release create --notes-file`.

### 3.7 Judul halaman: "Sawang Face Recognition"
- Ganti semua kemunculan slug di **template**: `layouts/app.html` (`{{.Title}} · Sawang Face Recognition`), `views/auth/login.html` (title + `login-kicker`), `error/404.html`, `error/500.html` (title + kicker).
- Sumber tunggal: konstanta `AppName = "Sawang Face Recognition"` di `internal/api` dipakai untuk variabel template `{{.AppName}}`, supaya tidak ada string tersebar lagi.
- Test: `TestAllPagesRenderFullLayout` ditambah assertion bahwa setiap halaman memuat `<title>... · Sawang Face Recognition</title>` dan **tidak** memuat `sawang-face-recognition` di `<title>`/kicker. Slug repo di `go.mod`, path import, dan nama image Docker **tidak** diubah (itu bukan nama produk tampil).

### 3.8 Antrean training: semua foto berwajah, tanpa distance 0, throttle per person

**Aturan masuk antrean (final):**
1. Foto **harus** mengandung ≥1 wajah. Tanpa wajah → tidak pernah masuk.
2. **Distance 0 tidak pernah masuk** (foto identik dengan data training) — dicek untuk MATCH maupun UNKNOWN, sesuai keputusan #2.
3. MATCH dengan `distance > 0` → review dengan `person_id` terisi.
4. UNKNOWN dengan `distance > 0` → review dengan `person_id` **NULL** (belum diputuskan).
5. Throttle per person: `now - persons.last_insert_review_at >= 1 menit` (setting `review_min_gap_seconds`, default 60). Untuk review `person_id` NULL dipakai throttle global terhadap review NULL terakhir.

**UI halaman Training untuk kandidat UNKNOWN (keputusan #1):**
- Tombol **Ya** dan **Tidak** **disembunyikan**.
- Sisi kanan menampilkan pilihan: **dropdown person** *atau* tombol **+ Person baru**.
- **Satu endpoint** `POST /training/review/{id}` dengan field `decision` + parameter opsional; validasi di handler:
  | `decision` | parameter | efek |
  |---|---|---|
  | `approve` | — | vektor ditambah ke `person_id` review, file + baris dihapus |
  | `reject` | — | tidak menambah vektor, file + baris dihapus |
  | `assign` | `person_id` (wajib, harus ada) | vektor ditambah ke person pilihan, file + baris dihapus |
  | `promote` | `name` (wajib, 1–64 char, unik) | person baru dibuat, foto review **dipindah** jadi foto person, vektor pertama dari embedding |
  - `assign`/`promote` hanya valid untuk review `person_id` NULL (UNKNOWN); `approve` hanya valid untuk review MATCH. Kombinasi salah → 422 dengan pesan jelas.
- Kalau reviewer tidak ingin menyimpan: tombol **Lewati** (kecil, ghost) → `decision=reject` (file + baris dibuang).

**Konsekuensi skema:**
- `identify_reviews.person_id` **NULLABLE**; `CHECK (distance > 0)` tetap (bukan `>= 0`).
- `TryCreateReview` atomik: cek gap → insert review → update `last_insert_review_at` (bila person ada).

**Contoh skenario:**
- 10× identify wajah sama dalam 5 detik → **1** kandidat.
- Playground foto tanpa wajah → tidak ada review, redirect "no face detected".
- Playground foto wajah tak dikenal, distance 0.42 → masuk review (UNKNOWN, `person_id` NULL) → muncul di Training dengan dropdown/+Person baru.
- Foto identik dengan data training (distance 0.000) → **tidak** masuk review, hanya `identify_logs`.

### 3.9 Retensi `identify_logs`: hapus otomatis > 30 hari
- Saat ini `PurgeOldLogs(90)` dipanggil sekali saat boot. Ganti jadi **retensi 30 hari** + **penjadwal harian**.
- Implementasi tanpa dependency baru: satu goroutine di `cmd/sawangfr` (`go scheduler(logsCleanup)`) dengan `time.Ticker` 24 jam, menjalankan `PurgeOldLogs(30 days)` pada **04:00 waktu lokal server** (dihitung sekali, lalu ticker 24 jam). Berhenti saat ctx dibatalkan (shutdown yang sudah ada).
- Setting `log_retention_days` (default **30**) supaya bisa diubah tanpa rebuild; juga dipakai saat boot.
- Job yang sama juga menjalankan **`PruneReviews(14 hari)`** (foto review menggantung): file dihapus dari disk, baris dari DB. Retensi log 30 hari dan retensi review 14 hari, keduanya di cronjob harian 04:00 (bukan hanya saat boot).
- Test: `nextRunAt(now, hour)` (04:00 berikutnya, termasuk pergantian hari) + `PurgeOldLogs` (31 hari terhapus, 29 tetap) + `PruneReviews` (15 hari terhapus, 13 tetap).
- Catatan: upload body tidak disimpan di `identify_logs` (hanya JSON), jadi ukuran tetap terkendali.

### 3.10 Skema setelah perubahan (schemaVersion 4)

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
  person_id  VARCHAR(36) REFERENCES persons(id) ON DELETE CASCADE, -- NULL = kandidat UNKNOWN
  distance   REAL NOT NULL CHECK (distance > 0),                   -- distance 0 tidak masuk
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
        REAL distance "NOT NULL, CHECK (distance > 0)"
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
- `identify_reviews.distance` tetap `> 0`: kandidat UNKNOWN hanya masuk bila distance > 0 (distance 0 = foto identik, tidak pernah masuk).
- `identify_logs.request`/`response` disimpan **apa adanya** (tanpa pemangkasan) sesuai keputusan #1; tetap dibatasi ukuran upload 10 MB di handler.
- `api_key_id` NULL untuk request dashboard/playground (sesi cookie), `review_id` NULL bila request tidak menghasilkan review.

### 3.10.1 Cara migrasi (v3 → v4)
SQLite tidak mendukung `ALTER COLUMN`, jadi implementasi memakai tabel bayangan sementara. **Nama bayangan itu tidak pernah muncul di dokumentasi/skema akhir** — di dokumen ini hanya ada skema final (§3.7) dan urutan langkah:

1. `PRAGMA foreign_keys=OFF`, mulai transaksi.
2. Buat tabel final dengan nama sementara berakhiran `__v4` (mis. `persons__v4`), salin data lama dengan `INSERT ... SELECT`.
3. `DROP TABLE <nama_lama>`, lalu `ALTER TABLE <nama__v4> RENAME TO <nama_final>`.
4. Buat ulang index, `PRAGMA foreign_keys=ON`, `PRAGMA user_version=4`, commit.
5. Gagal di tengah → rollback; `face.db` tidak berubah.

## 4. Fase
- [ ] F1 — htmx penuh via `import "htmx.org"`; hapus vendor/public/script tag; E2E navigasi
- [ ] F2 — Banner: `go:embed banner.txt`, art persis file itu, `NO_BANNER`/`BANNER_COLOR`, skip non-TTY / < 100 kolom, ldflags versi + test
- [ ] F3 — Judul "Sawang Face Recognition" lewat `AppName` + assertion di `TestAllPagesRenderFullLayout`
- [ ] F4 — Hapus `IS_DOCKER` (config, Dockerfile, compose→`TZ`), guard hanya `dockerBuild` tetapi `healthcheck` tetap boleh + test
- [ ] F5 — Log request compact (`108.4KB`) + `TestFormatBytesCompact`
- [ ] F6 — Skema v4 (rename `identify_logs`, VARCHAR(36)+UUIDv7, `last_insert_review_at`, review `person_id` NULLABLE, `distance > 0`, kolom audit, index) + migrasi rebuild + test dari DB v3
- [ ] F7 — Audit request: `request`/`response` JSON apa adanya, `api_key_id` (NULL untuk sesi), `review_id`
- [ ] F8 — Antrean review: semua foto berwajah kecuali distance 0; UNKNOWN → `person_id` NULL + UI dropdown/+Person baru (Ya/Tidak disembunyikan); satu endpoint `decision=approve|reject|assign|promote`; throttle `last_insert_review_at`
- [ ] F9 — Cronjob harian 04:00: `identify_logs` > 30 hari (`log_retention_days`) + `PruneReviews(14 hari)`; setting + `nextRunAt` + test, juga dipakai saat boot
- [ ] F10 — `.github/workflows/release.yml` (satu runner ubuntu: linux native + windows via mingw/dlib) + `release_notes.py` (kelompok + kontributor + artefak + checksums)
- [ ] F11 — Verifikasi: `make test`, `./test.sh` 9/9, `make e2e`, `make web`, `make build`, banner TTY/non-TTY
- [ ] F12 — Arsip PLAN + commit

**Alur fase:**

```mermaid
flowchart TD
    F1["F1 — htmx via Vite"] --> F11["F11 — Verifikasi penuh"]
    F2["F2 — Banner banner.txt"] --> F11
    F3["F3 — Judul produk"] --> F11
    F4["F4 — Hapus IS_DOCKER"] --> F11
    F5["F5 — Log compact"] --> F11
    F6["F6 — Skema v4"] --> F7["F7 — Audit request"]
    F6 --> F8["F8 — Review semua wajah"]
    F8 --> F9["F9 — Retensi log 30 hari"]
    F7 --> F11
    F9 --> F11
    F10["F10 — Workflow + release notes"] --> F11
    F11 --> F12["F12 — Arsip + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6,F7,F8,F9,F10,F11,F12 todo
```

## 5. Risiko
1. **cgo cross-compile Windows**: butuh mingw + dlib mingw. Build pertama lama (kompilasi dlib), cache bisa basi saat versi dlib berubah. Alternatif: 2 job (ubuntu + windows) dengan struktur release sama.
2. **htmx via bundle**: urutan init penting (`htmx` sebelum `legacy.js`); diuji E2E.
3. **Banner** 90 kolom tidak tampil di terminal sempit/CI (sengaja) — dicek di test dengan terminal sempit; workflow menyetel `NO_BANNER=1`.
4. **Semver**: tag non-`vX.Y.Z` ditolak workflow → tidak ada release (disengaja).
5. **Release notes**: commit non-konvensional masuk "Lainnya" agar tidak hilang; merge commit dilewati.
6. **Binary besar** (~60 MB karena dlib) → artefak + checksum.
7. **Hapus `IS_DOCKER`**: tidak ada lagi jalan menimpa guard container lewat env; kalau butuh mode CLI di container, build tanpa ldflags. Didokumentasikan di README.
8. **Migrasi v4 membangun ulang 5 tabel**: data disalin; wajib diuji dari DB v3 berisi data nyata, file foto di disk tidak disentuh. Backup `face.db` sebelum upgrade.
9. **`request`/`response` JSON apa adanya** (tanpa pemangkasan): bisa memuat data pribadi dan memperbesar DB. Dibatasi retensi 30 hari (F9), bukan pemangkasan.
10. **Retensi 30 hari** menghapus audit > 30 hari; setting `log_retention_days` bisa dinaikkan.
11. **Scheduler 04:00** memakai waktu lokal server; container UTC membuatnya bergeser → disarankan `TZ=Asia/Jakarta` di compose.
12. **Throttle 1 menit** bisa melewatkan contoh wajah berbeda (sudut lain) dari orang yang sama; gap bisa diubah lewat `review_min_gap_seconds`.
13. **Review UNKNOWN** (`person_id` NULL) menggantung bila tidak diputuskan → dipangkas `PruneReviews(14 hari)`; throttle global `review_min_gap_seconds` membatasi spam.
14. **`review_id`** NULL bila request tidak menghasilkan review (distance 0 / kena throttle) — dicatat eksplisit, bukan galat.

## 6. Pertanyaan terbuka
Tidak ada; semua pertanyaan sudah dijawab dan keputusannya tercatat di Tujuan (§2) serta bagian teknis.

## 7. Perubahan WALKTHROUGHS
- Tidak ada perubahan.
