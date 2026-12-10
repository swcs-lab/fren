# AGENTS.md

Aturan kerja untuk siapa pun (manusia atau agen) yang mengubah repo ini. Baca `PLAN.md` untuk arah, `DESIGN.md` untuk UI.

## Fakta repo

- Go 1.25+; build memakai **`CGO_ENABLED=1`** hanya untuk `go-face`/dlib (openblas + libjpeg). Pure Go diutamakan untuk kode sendiri; jangan menambah cgo baru.
- DB: SQLite pure Go (`modernc.org/sqlite`) + `viant/sqlite-vec` (`vec_l2`).
- State runtime **hanya** di `storage/` (`storage/database/face.db`, `storage/photos/`, `storage/models/`).
- Konfigurasi runtime di tabel `settings` (key/value); **env hanya bootstrap**. `.env` opsional (dotenv), precedence: env proses > `.env` > default kode. Commit hanya `.env.example`.
- Path state **fix** di `./storage` relatif cwd (tidak bisa diubah env).
- Frontend: sumber di `web/` (Vite), hasil build `web/dist/` (di-`go:embed` lewat `web/embed.go`). `dist/` jangan diedit manual.
- Aset UI di-`go:embed` (`templates/`, `static/`), tanpa CDN dan tanpa font eksternal.
- Dataset contoh: `dataset/` (10 foto/orang), uji: `uji/` (3 foto/orang).
- API developer: prefix **`/api/v1/*`**, collection plural (`/persons`), item singular (`/person/{id}`) — termasuk `GET` detail dan `PATCH` (`name`/`key`). Verifikasi 1:1: `POST /api/v1/verify` (ambang `verify_threshold`). Health: `/api/v1/health` (+ alias `/healthz`).
- Training berbasis review: semua wajah dengan `distance > 0` (MATCH & UNKNOWN) masuk `identify_reviews` (throttle 1 menit per person via `persons.last_insert_review_at`); dashboard `/training` memutuskan approve/reject/assign/promote. Tidak ada model versioning/head.
- Env backend: `PORT` (default **5000**), `JWT_SECRET`, `MAX_CONCURRENT_IDENTIFY`, `CORS_ORIGINS`, `TRUSTED_PROXIES` (dipisah koma), plus `NO_BANNER`/`BANNER_COLOR` untuk startup. `IS_DOCKER` sudah dihapus: guard container hanya dari ldflags `main.dockerBuild`. Konfigurasi lain di tabel `settings`.
- `APP_ENV` dan `API_KEY` **tidak** disetup di `.env`; keduanya env proses saja (deploy/CI/E2E). Kosong = `APP_ENV=development`, tanpa bootstrap API key (buat key dari dashboard menu **API Keys**).

## Siklus PLAN → WALKTHROUGHS (CRITICAL)

- **Aturan gerbang (CRITICAL ISSUE): prompt biasa = ubah `PLAN.md` saja, JANGAN sentuh kode.**
  - Permintaan/revisi apa pun yang datang sebagai prompt biasa → **hanya** update `PLAN.md` (Konteks, Tujuan, Perubahan, Fase, Risiko, Pertanyaan terbuka). **Nol** perubahan pada `*.go`, template, CSS/JS, Dockerfile, workflow, Makefile, atau skema.
  - Kode **hanya** boleh diubah setelah user memberi perintah eksplisit **yang menyebut `PLAN.md`**. Yang dihitung sebagai izin:
    - `kerjakan PLAN.md`
    - `gas PLAN.md` / `lanjut PLAN.md` / `eksekusi PLAN.md` / `implementasikan PLAN.md`
    - `kerjakan F1 PLAN.md`, `kerjakan fase 3 PLAN.md` (menyebut fase **dan** `PLAN.md`)
  - **Tidak dihitung izin** (tetap hanya boleh update `PLAN.md`): `eksekusi`, `gas`, `kerjakan`, `implementasikan`, `lanjutkan`, `lanjutkan fase`, `kerjakan F1` — **tanpa** kata `PLAN.md`. Kata kerja saja, atau nama fase saja, tidak pernah cukup.
  - **Aturan identik (CRITICAL):** izin hanya berlaku jika prompt memuat token **`PLAN.md` persis, case-sensitive** (`PLAN` huruf besar, `.md` huruf kecil). Bentuk lain seperti `plan.md`, `Plan.md`, `PLAN.MD`, `PLAN.d`, `PLAN`, atau `PLANMD` **tetap ditolak** — jangan menebak maksud typo. Kalau tidak ada token persis itu, tolak.
  - Perintah yang menyebut `PLAN.md` tapi maksudnya merevisi rencana (mis. "tambahkan ke `PLAN.md`: …") juga bukan izin implementasi: itu revisi, bukan eksekusi.
  - Kalau ragu apakah prompt itu permintaan implementasi atau revisi rencana → **anggap revisi rencana**, tulis ke `PLAN.md`, lalu tanyakan sekali apakah boleh dikerjakan.
  - **Cara menjawab prompt tanpa izin (WAJIB):** tolak singkat, 1–2 kalimat, dan sebutkan bahwa perintah harus menyebut `PLAN.md` (contoh sah: `kerjakan PLAN.md`, `kerjakan F1 PLAN.md`). **Jangan** menawarkan pilihan, menu, atau `ask_user_question`; **jangan** mengulang tawaran; **jangan** mengeksekusi sebagian. Kalau user mendesak dengan kata kerja yang sama (mis. "ayo kerjakan", "gas", "lanjut"), tetap tolak dengan jawaban yang sama.
  - User bilang "kerjakan sekarang" di tengah kalimat revisi → tetap tulis rencananya dulu ke `PLAN.md`, baru kerjakan setelah ada perintah ber-flag `PLAN.md`.
  - **Jangan ngeyel**: alasan "perubahannya kecil", "cuma satu baris", "sudah jelas maksudnya", atau "sudah ada di PLAN sebelumnya" **bukan** izin untuk langsung mengedit kode.
  - Pengecualian sempit (boleh tanpa PLAN): membaca file/log, perintah read-only (`git status`/`git diff`/`git log`), memperbaiki **typo/format di `PLAN.md`**, dan mengubah **`AGENTS.md`** ketika user memintanya secara eksplisit (aturan repo, bukan kode produk).
  - `DESIGN.md`, `README.md`, dan `WALKTHROUGHS.md` **bukan** tempat menyimpan permintaan baru: permintaan masuk ke `PLAN.md`.

### Kata pemicu `check` / `scan` / `tanya` = Loop Engineering review (CRITICAL)

Kalau user menulis salah satu dari ini (atau sinonimnya: `check`, `coba check`, `cek`, `scan`,
`review`, `tanya`, `bertanya`, "ada pertanyaan lagi?", "ada rekomendasi nggak?") — perlakukan
sebagai permintaan **review berulang**, bukan permintaan implementasi:

1. **Baca `PLAN.md` dan `WALKTHROUGHS.md`** sepenuhnya (bukan potongan), lalu periksa kode/skema
   yang disinggung keduanya. Bandingkan: klaim dokumen vs kode.
2. **Produksi pertanyaan/rekomendasi** yang benar-benar memblokir atau mengubah pekerjaan:
   kontradiksi antar dokumen, klaim usang, keputusan yang belum ditetapkan, gap kode yang
   belum tercatat. Bukan pertanyaan retoris, bukan basa-basi.
3. **Tanya langsung** dengan `ask_user_question` (maksimal 4 pertanyaan per putaran), setiap
   opsi diberi konsekuensi, dan tandai opsi yang direkomendasikan.
4. **Setelah user menjawab**: pindahkan jawaban ke bagian mengikat `PLAN.md` (§2/§3/§4), kosongkan
   `## 6. Pertanyaan terbuka` bila sudah terjawab, **jangan** ubah kode.
5. **Ulangi dari langkah 1** (baca ulang kedua dokumen + kode) sampai tidak ada pertanyaan baru.
   Baru berhenti, dan laporkan ringkas: berapa putaran, apa yang berubah di `PLAN.md`, apa yang
   **tidak** dikerjakan.

Aturan:
- **Kata pemicu ini bukan izin implementasi.** Kode tetap hanya boleh disentuh setelah perintah
  yang menyebut `PLAN.md` (`kerjakan PLAN.md`).
- Kalau setelah pemeriksaan tidak ada pertanyaan: katakan **"tidak ada pertanyaan/rekomendasi"**
  + ringkas 3–5 temuan yang sudah dilakukan, lalu berhenti. **Jangan** mengarang pertanyaan
  supaya loop terlihat jalan.
- Bila temuan berupa **dokumen yang salah** (mis. `WALKTHROUGHS.md` klaim tidak cocok kode), revisi
  dokumen itu pada pekerjaan yang sama dan sebutkan di jawaban — bukan ditanyakan sebagai opsi.
- Loop maksimal 5 putaran per pemicu; kalau masih ada pertanyaan terbuka, berhenti dan laporkan
  daftarnya (jangan berputar tanpa akhir).

- `PLAN.md` = draft diskusi aktif; boleh diedit selama pekerjaan berjalan.
- **DILARANG mengganti topik `PLAN.md` selama masih ada fase `- [ ]` dari topik lama.** Kalau topik harus berganti:
  selesaikan fasenya, atau **arsipkan dulu** (`.agents/scripts/archive_plan.sh` menolak bila ada `- [ ]`), atau tulis
  daftar fase yang belum selesai di commit message + buka PLAN baru yang menyebutnya secara eksplisit.
  - Cara memeriksa sebelum menimpa: `git log -p -- PLAN.md | head -40` (lihat apakah versi sebelumnya punya `- [ ]`)
    dan `git show HEAD:PLAN.md | grep -c '^- \[ \]'`.
  - Alasan: pernah terjadi rencana WebRTC/Evaluate (commit `ad1c864`) hilang karena PLAN ditimpa topik lain lalu
    di-reset; butir `- [ ]` tidak pernah tercatat di `WALKTHROUGHS.md` (yang isinya keadaan repo, bukan backlog).
- **Pengecualian prefix API**: `GET /ws/stream` (signaling WebRTC) dan `GET /ws/dashboard` berada di grup `/ws/`,
  bukan `/api/v1`, karena berupa WebSocket. Endpoint JSON lain tetap wajib `/api/v1/*`.
- Mulai diskusi baru: `.agents/scripts/new_plan.sh "<topik>"` — script mengisi kerangka wajib (Konteks, Tujuan, Perubahan, Fase + Mermaid, Risiko, Pertanyaan terbuka). Menolak kalau PLAN masih berisi rencana aktif.
- Setelah **semua** fase dieksekusi dan verifikasi 100% (Loop Engineering):
  1. **Revisi `WALKTHROUGHS.md`** — perbarui **hanya** bagian 1–7 yang terdampak pekerjaan ini (tanpa menambah entri, tanpa menyalin PLAN mentah, tanpa tanggal).
  2. Jalankan `.agents/scripts/archive_plan.sh` — script memvalidasi lalu me-reset `PLAN.md` ke 3 baris (script **tidak** menulis snapshot).
- `WALKTHROUGHS.md` = **snapshot keadaan repo**, bukan log per tanggal:
  - Struktur tetap **point 1–7** dengan sub-bagian: (1) keadaan produk, (2) arsitektur runtime + lapisan kode, (3) data model & query, (4) alur, (5) identity + tabel API, (6) alur tiap fitur, (7) riwayat ringkas tanpa tanggal + batasan.
  - Satu file, satu dokumen keadaan. **Tidak** ada entri bertanggal dan **tidak** menyalin `PLAN.md` mentah — riwayat per tanggal ada di git (`git log -p -- WALKTHROUGHS.md`).
  - Masuknya PLAN ke file ini **hanya lewat revisi**: tambah knowledge baru, hapus/ganti yang sudah salah, biarkan sisanya. **Bukan** ditulis ulang, **bukan** diganti snapshot baru, **bukan** ditambah entri.
  - Wajib lolos rule penjaga R1–R5 (lihat "Rule penjaga `WALKTHROUGHS.md`").
  - Baca `WALKTHROUGHS.md` sebelum menyusun PLAN baru, supaya pekerjaan lama tidak terlupa/terulang.
- Script menolak arsip kalau masih ada `- [ ]` (belum selesai), PLAN masih template kosong, atau `WALKTHROUGHS.md` masih berformat entri bertanggal.

### Snapshot WALKTHROUGHS adalah sumber keadaan, bukan arsip (CRITICAL)

- `WALKTHROUGHS.md` menjawab "kondisi repo sekarang", bukan "apa yang terjadi kapan". Jangan menambahkan entri bertanggal, jangan menyimpan salinan `PLAN.md`, jangan menulis `> Diperbarui: …`.
- Struktur file: **point 1–7** dengan sub-bagian (`### 1.1`, `### 2.1`, …). Bentuk sekarang jadi acuan; jangan mengubah urutan/penomoran point tanpa alasan kuat.
- **PLAN masuk ke WALKTHROUGHS hanya sebagai REVISI, bukan tulis-ulang.** Artinya tiap selesai pekerjaan:
  1. **Tambah** knowledge baru yang memang belum tercatat (bagian/tabel/query/alur/route/konfigurasi baru, bug yang diketahui, keputusan baru).
  2. **Hapus atau ganti** knowledge yang sudah tidak benar (fitur dihapus, route diganti, default berubah, kolom skema hilang, klaim yang terbukti salah).
  3. **Biarkan** bagian yang masih akurat — tidak perlu disentuh dan tidak boleh ditulis ulang dari nol.
- Dilarang: menyalin `PLAN.md` mentah, mengganti seluruh file dengan snapshot baru yang hanya memuat PLAN terakhir, menghapus seluruh isi lalu menulis ulang, atau mengubah isi menjadi daftar task/fase.
- Kalau kode dan snapshot berbeda, **kode yang benar** — perbarui snapshot pada pekerjaan yang sama, bukan di pekerjaan terpisah.
- Setelah reset, `PLAN.md` **wajib kosong** (lihat bagian "`PLAN.md` WAJIB kosong setelah selesai" di bawah).

### Rule penjaga `WALKTHROUGHS.md` (CRITICAL)

Setiap revisi snapshot wajib lolos lima cek ini. Kalau salah satu gagal, jangan arsipkan PLAN — perbaiki dulu.

| Cek | Aturan | Cara memeriksa |
|---|---|---|
| R1 — tetap 1–7 | Hanya heading `## 1.` … `## 7.` sebagai top-level; sub-bagian `### N.M` | `grep -nE '^## ' WALKTHROUGHS.md` → tepat 7 baris |
| R2 — tanpa tanggal | Tidak ada `20XX-XX-XXT…` atau "Diperbarui:" | `grep -cE '20[0-9]{2}-[0-9]{2}-[0-9]{2}' WALKTHROUGHS.md` → `0` |
| R3 — bukan salinan PLAN | Tidak ada blok `## 4. Fase`, checklist `- [ ]`/`- [x]` fase, atau judul `# PLAN —` | `grep -nE '^- \[[ x]\]|^# PLAN' WALKTHROUGHS.md` → kosong |
| R4 — tidak ditulis ulang | Ukuran tidak menyusut drastis; bagian yang tak terdampak masih ada | `git diff --stat WALKTHROUGHS.md` — penurunan > 30% baris wajib dijelaskan di jawaban |
| R5 — faktual | Klaim baru berasal dari kode/Makefile/skema/test, bukan dari arsip lama atau ingatan | Baca sumbernya sebelum menulis; klaim yang belum diverifikasi ditandai "belum diverifikasi" |

- Revisi yang menghapus knowledge **wajib menyebut alasannya** di jawaban (mis. "route X dihapus di fase F2"). Diam-diam menghapus bagian = pelanggaran, sama beratnya dengan menambah entri bertanggal.
- `archive_plan.sh` **tidak menulis** `WALKTHROUGHS.md`; snapshot hanya direvisi oleh pelaku pekerjaan, lalu di-commit bersama kode yang berubah.

### `PLAN.md` WAJIB kosong setelah selesai (CRITICAL ISSUE)

- Begitu semua fase selesai + verifikasi hijau + arsip dijalankan, **`PLAN.md` harus benar-benar kosong** — bukan template berisi `- ...`.
- Bentuk akhir yang diwajibkan (hanya ini, tidak ada heading bagian 1–7):

  ```markdown
  # PLAN

  Tidak ada rencana aktif. Keadaan repo ada di `WALKTHROUGHS.md` (snapshot point 1-7); riwayat per tanggal di `git log`.
  ```

- Alasannya: PLAN yang masih berisi kerangka `- ...` mudah disalahartikan sebagai pekerjaan yang belum dikerjakan (sudah pernah terjadi).
- `archive_plan.sh` yang melakukan reset ini; kalau script tidak menghasilkan bentuk di atas, itu **bug script** dan wajib diperbaiki, bukan diperbaiki manual di PLAN.
- Siklus lengkap: `new_plan.sh "<topik>"` → kerja → revisi snapshot `WALKTHROUGHS.md` → `archive_plan.sh` → PLAN kosong → ulangi.
- `archive_plan.sh` **tidak menulis** `WALKTHROUGHS.md`; snapshot hanya direvisi oleh pelaku pekerjaan.

### Bagian "Pertanyaan terbuka" di PLAN

- **Satu pertanyaan hanya boleh muncul sekali.** Sebelum menambah pertanyaan baru, baca ulang bagian itu dan jangan menduplikasi yang sudah ada.
- **Sudah dijawab user = hapus dari daftar.** Jangan biarkan pertanyaan terjawab menumpuk dengan label "sudah dijawab" atau pindah ke daftar lain.
- Jawaban yang sudah final **dipindahkan ke bagian yang mengikat**: keputusan masuk ke `## 2. Tujuan` / fase di `## 4. Fase` / catatan di bagian teknisnya. Bagian `## 6. Pertanyaan terbuka` hanya berisi pertanyaan yang **belum** dijawab.
- Kalau semua pertanyaan terjawab, tulis satu baris: `Tidak ada; semua pertanyaan sudah dijawab.` — jangan kosongkan heading-nya.
- Saat revisi PLAN karena permintaan baru: **perbarui** bagian yang terdampak, jangan menumpuk catatan revisi berlapis di akhir dokumen.

### Format wajib PLAN.md

- **Skema database**: kalau PLAN menyentuh skema (tabel/kolom/index baru, migrasi, drop), tulis **query SQL-nya dulu**, lalu **di bawahnya diagram Mermaid ERD** (`erDiagram`) yang mencerminkan kondisi setelah perubahan. Jangan hanya salah satu.
  urutan: query SQL → ` ```mermaid erDiagram ... ``` ` → catatan migrasi (versi schema, fallback).
  - **Query SQL fokus**: hanya menampilkan `CREATE TABLE`/`ALTER`/`DROP`/`CREATE INDEX` yang berubah di PLAN ini. Jangan menyalin semua query tabel lama.
  - **ERD wajib lengkap**: diagram menampilkan **semua tabel yang ada di skema setelah perubahan**, bukan hanya tabel yang baru/berubah — tabel lama tetap digambar (dengan kolom pentingnya) supaya relasi dan konteks terlihat utuh. Contoh: menambah tabel `cameras` tetap menggambar `persons`, `vectors`, `api_keys`, `identify_reviews`, `identify_logs`, `settings`, dan tabel baru beserta relasinya.
  - ERD memuat relasi antar tabel (`persons ||--o{ vectors`, dst), primary key, foreign key dengan aksi `ON DELETE`, dan kolom penting hasil perubahan.
- **Mermaid wajib, bukan opsional.** ERD dan flowchart fase ditulis sebagai blok ` ```mermaid ` (bukan gambar, bukan tabel ASCII, bukan tautan). PLAN/entri WALKTHROUGHS yang menyentuh skema **wajib** memuat `erDiagram` **lengkap (semua tabel skema saat ini + perubahan)**; semua PLAN **wajib** memuat `flowchart` fase. Kalau salah satu tidak ada, PLAN dianggap belum lengkap.
- **Tipe data jujur**: di ERD tulis tipe/constraint sesuai SQL (`TEXT NOT NULL`, `CHECK (distance > 0)`, `ON DELETE CASCADE`, `UNIQUE`). Panjang/format yang hanya ditegakkan di kode (mis. nama maks 64, prefix 8 karakter, embedding 128 float32) ditulis di catatan **bawah** diagram, jangan dipalsukan sebagai `VARCHAR(n)`.
- **Fase**: daftar fase (`## 4. Fase`) diikuti **diagram Mermaid** (`flowchart`) yang menggambarkan urutan/ketergantungan fase, supaya alur kerja terlihat jelas. Node = fase (F1, F2, …), edge = urutan atau ketergantungan. Fase yang belum selesai boleh ditandai berbeda (mis. `classDef todo`).

## Aturan wajib

1. **PLAN dulu, kode belakangan.** Prompt biasa → hanya `PLAN.md`. Implementasi **hanya** setelah perintah eksplisit **yang menyebut `PLAN.md`** (mis. "kerjakan PLAN.md", "gas PLAN.md", "eksekusi PLAN.md"). Kata kerja tanpa `PLAN.md` ("gas", "eksekusi", "lanjutkan") **bukan** izin. Tidak ada pengecualian "kecil" — lihat aturan gerbang di bagian siklus PLAN. Kata pemicu `check`/`scan`/`tanya` **bukan** izin implementasi (lihat "Kata pemicu").
2. **Pure Go diutamakan.** `CGO_ENABLED=1` hanya untuk adapter dlib (`go-face`); dependency cgo baru dilarang. Migrasi pure Go opsional.
3. **Vektor immutable.** Model/training tidak pernah menulis, mengubah, menghapus, atau memfilter baris `vectors`; training hanya membaca snapshot.
4. **Tanpa CDN.** htmx (vendored), Chart.js, Tailwind, font dari `package.json`/`public` (Deno/Vite), hasil build `web/dist` di-`embed` lewat `web/embed.go`.
5. **Jangan commit** `storage/`, `.env`, file model besar, atau data pribadi. `dist/` dan `.env.example` **harus** di-commit.
6. **Jangan ubah** `dataset/` atau `uji/` untuk membuat test lulus. Model `v0` immutable; hapus model = soft delete.
7. **API key/password/JWT** tidak pernah masuk log, response error, atau dokumen.
8. **Loop Engineering wajib**: selesai hanya kalau checklist `PLAN.md` + `DESIGN.md` 100%. Ada deviasi → perbaiki dan ulangi.
9. **Konfigurasi tooling**: `.golangci.yml` jangan diubah; `.air.toml` hanya diubah kalau struktur folder berubah.
10. **Lint wajib hijau**: `golangci-lint run ./...` bagian dari `make test`.
11. **Security dulu, baru fitur**: default aman (cookie HttpOnly, CSP ketat, rate limit, pagination wajib); longgar harus opt-in.
12. **Jangan hardcode secret produksi**: `JWT_SECRET` wajib env proses saat `APP_ENV=production` (production juga menolak password default `12345678`).
13. **Commit setiap selesai**: perubahan yang sudah memenuhi Definition of done langsung di-commit (satu commit utuh per pekerjaan, pesan jelas). Ikuti alur di `.agents/workflows/development.md`.
14. **JANGAN jalankan backend di background** (`&`, `nohup`, `setsid`). Dev memakai `air` (`make dev`); paksa restart dengan `make trigger` (lihat `.agents/rules/backend-runtime.md`).
15. **DTO wajib** di handler; jangan mengembalikan struct DB atau path filesystem (pakai `photo_url`).
16. **Judul produk**: tampilkan `Sawang Face Recognition` (`api.AppName`), slug repo hanya untuk path/module.
17. **Training berbasis review**: foto kandidat review disimpan ke `storage/photos/tmp`, keputusan approve/reject/assign/promote di dashboard; tidak ada training head/CNN dari folder foto.

## Mode aplikasi

| Perintah | Mode |
|---|---|
| `./sawangfr` atau `./sawangfr serve` | App (HTTP) |
| `./sawangfr vector <img>` / `learn <dir>` / `test <dir>` | Test (CLI) |
| build flag `dockerBuild` + argumen `vector`/`learn`/`test` | Ditolak (exit 1); `healthcheck` tetap diizinkan |

- Dockerfile: `-ldflags "-X main.dockerBuild=true"`, entrypoint tanpa argumen, healthcheck `sawangfr healthcheck`. `docker-compose.yml` menyetel `TZ=Asia/Jakarta` untuk scheduler retensi 04:00.
- `docker-compose.yml` memakai volume `./storage:/app/storage`.
- Test mode memakai pipeline pure Go yang sama dengan app; jangan bikin jalur kedua.

## Arsitektur (SOLID)

- `cmd/sawangfr` = composition root; satu-satunya tempat konstruksi implementasi.
- `internal/domain` = entity + port (interface). Tidak mengimpor package lain di `internal/`.
- `internal/usecase` = orkestrasi inti (match/review/audit/keputusan) lewat port; handler CRUD sederhana boleh memanggil port langsung.
- `internal/api` = adapter HTTP per topik (satu file per topik); `internal/store` juga dipecah per topik.
- `internal/store`, `internal/face/*`, `internal/auth`, `internal/media`, `internal/config` = adapter.
- Dilarang: use-case memanggil `net/http`, domain mengimpor adapter.

## Git & commit

- **Commit setiap pekerjaan selesai** — begitu Definition of done terpenuhi, jangan tunda. Jangan biarkan perubahan menggantung di working tree.
- Satu commit = satu pekerjaan utuh (kode + test + dokumen yang berubah karenanya). Pisahkan kalau memang tidak berhubungan.
- Stage eksplisit per grup file; **jangan** `git add .` buta. Cek dulu: `git add -A -n` lalu pastikan tidak ada `storage/`, `.env`, `node_modules/`, `bin/`, `tmp/`, secret.
- Pesan commit: `type(scope): ringkasan` (feat/fix/refactor/test/docs/chore) + body poin-poin alasan, bukan daftar file.
- Commit hanya setelah verifikasi yang relevan hijau; kalau ada yang merah, laporkan di jawaban, jangan commit diam-diam.
- **Jangan** push, force-push, amend commit lama, atau tag tanpa diminta user.
- Detail alur: `.agents/workflows/development.md`.

## Perintah

```
make build        # CGO_ENABLED=1 go build -o bin/sawangfr ./cmd/sawangfr
make dev          # air (foreground; jangan jalankan backend di background)
make lint         # golangci-lint run ./... (pakai .golangci.yml yang ada)
make check        # make lint + make test
make test         # golangci-lint + gofmt + vet + go test
make trigger      # sentuh file pemicu agar air restart backend
make web          # deno install && deno task build -> web/dist (di-embed)
make e2e          # Playwright (reset storage, port 5051)
make swagger      # swag init -> docs/ (/swagger/)
make verify       # make test && make e2e
make backup       # VACUUM INTO face.db + photos/ ke storage/backup/<waktu>/
make restore      # pulihkan dari DIR=... (FORCE=1 untuk menimpa)
.agents/scripts/archive_plan.sh   # validasi PLAN selesai + reset PLAN (snapshot direvisi manual)
docker compose up --build   # app di :5000, volume ./storage
./learn.sh        # rebuild storage/ dari dataset/ (mode test)
./test.sh         # regresi uji/ (target 9/9)
```

## Testing

- Perubahan logika (branch, loop, parser, threshold, auth, settings) wajib punya test kecil.
- Urutan wajib: unit backend → unit frontend (Vitest) → E2E. E2E merah = perbaiki, ulangi sampai hijau.
- E2E Playwright mereset `./storage` dan memakai port 5051 (AirPlay macOS memakai 5000); jangan arahkan ke volume produksi.
- Swagger punya switch di tabel `settings` (`swagger_enabled`, default nyala); jangan hardcode mati/nyala.
- Handler diuji dengan `httptest`: 401 tanpa key, 409 nama duplikat, 422 wajah ≠ 1, MATCH/UNKNOWN, JWT kedaluwarsa.
- Regresi wajib: `learn.sh` + `test.sh` → minimal hasil terakhir (9/9) atau penurunan dilaporkan + dianalisis.
- Jangan pakai `time.Sleep` untuk menunggu; jangan menambah test yang bergantung pada jaringan.

## UI

- Wajib baca `DESIGN.md` + `.agents/skills/anti-ai-slop-design/SKILL.md` sebelum menulis template/CSS.
- Token warna/radius/blur dari `DESIGN.md`; jangan hardcode warna baru tanpa alasan.
- Tidak ada emoji sebagai ikon, tidak ada gradient text, tidak ada hero/marketing copy di dashboard internal.
- Semua angka di chart/tabel berasal dari query, bukan placeholder.
- Aksesibilitas: label nyata, `:focus-visible`, kontras ≥ 4.5:1, target ≥ 40px.
- Sebelum selesai: screenshot 1280px & 390px, cek Network (tidak ada request eksternal).

## Swagger

- Setiap endpoint `/v1` dianotasi swaggo: ringkasan, konsumsi multipart, respons 200/401/403/409/422.
- Security `apiKey` header `X-API-Key`; jangan mendokumentasikan endpoint dashboard di swagger.

## Definition of done

- [ ] `make build` sukses (`CGO_ENABLED=1`, dlib tersedia)
- [ ] `make test` hijau (golangci-lint + gofmt/vet + unit/integration backend + unit frontend)
- [ ] `./test.sh` memenuhi target regresi
- [ ] `make e2e` hijau dari `storage/` kosong (Playwright, port 5051)
- [ ] `make swagger` jalan dan `/swagger/index.html` terbuka (switch di Setting berfungsi)
- [ ] Setting tersimpan di tabel `settings`, bukan `.env`
- [ ] UI sesuai `DESIGN.md`, tanpa pelanggaran daftar anti-slop
- [ ] Loop Engineering: checklist `PLAN.md` + `DESIGN.md` 100%, tanpa deviasi
- [ ] Snapshot `WALKTHROUGHS.md` direvisi (tambah/hapus/ganti sesuai fakta) dan lolos rule penjaga R1–R5
- [ ] PLAN yang sudah selesai diarsipkan via `archive_plan.sh` (PLAN ter-reset, snapshot sudah direvisi)
- [ ] Semua perubahan sudah di-commit dengan pesan jelas (working tree bersih), sesuai `.agents/workflows/development.md`
- [ ] Tidak ada secret/data baru yang ter-commit (`storage/` tidak ikut)
