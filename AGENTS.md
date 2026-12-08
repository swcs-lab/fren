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
- API developer: prefix **`/api/v1/*`**, collection plural (`/persons`), item singular (`/person/{id}`). Health: `/api/v1/health` (+ alias `/healthz`).
- Training berbasis review: semua wajah dengan `distance > 0` (MATCH & UNKNOWN) masuk `identify_reviews` (throttle 1 menit per person via `persons.last_insert_review_at`); dashboard `/training` memutuskan approve/reject/assign/promote. Tidak ada model versioning/head.
- Env backend: `PORT` (default **5000**), `JWT_SECRET`, `MAX_CONCURRENT_IDENTIFY` (batas concurrency identify, **bukan** batas wajah per frame), `CORS_ORIGINS`, `TRUSTED_PROXIES` (dipisah koma), plus `NO_BANNER`/`BANNER_COLOR` untuk startup. Batas wajah per frame stream diatur di tabel `settings` (`stream_max_faces`, default 3). `IS_DOCKER` sudah dihapus: guard container hanya dari ldflags `main.dockerBuild`. Konfigurasi lain di tabel `settings`.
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
- `PLAN.md` = draft diskusi aktif; boleh diedit selama pekerjaan berjalan.
- Mulai diskusi baru: `.agents/scripts/new_plan.sh "<topik>"` — script mengisi kerangka wajib (Konteks, Tujuan, Perubahan, Fase + Mermaid, Risiko, Pertanyaan terbuka). Menolak kalau PLAN masih berisi rencana aktif.
- Setelah **semua** fase dieksekusi dan verifikasi 100% (Loop Engineering), arsipkan dengan:
  `.agents/scripts/archive_plan.sh`
  Script membaca `WALKTHROUGHS.md`, **merevisi** satu entri keadaannya memakai `PLAN.md` (§1 Konteks, §3 Perubahan, §4 Fase), lalu me-reset `PLAN.md` ke 3 baris.
- `WALKTHROUGHS.md` = **satu entri keadaan**, bukan log per tanggal dan bukan append:
  - Isinya: keadaan repo **sebelum** `PLAN.md` terakhir dieksekusi + apa yang dieksekusi.
  - Setiap arsip **merevisi** entri itu; tidak menambah entri baru.
  - **DILARANG** diedit manual; hanya `archive_plan.sh` yang menulis file itu. Ini CRITICAL.
  - Riwayat lengkap = git (`git log -p -- WALKTHROUGHS.md`), **bukan** isi file.
  - Baca `WALKTHROUGHS.md` sebelum menyusun PLAN baru, supaya pekerjaan lama tidak terlupa/terulang.
- Script menolak arsip kalau masih ada `- [ ]` (belum selesai), PLAN masih template kosong, atau `## 1. Konteks` tidak ada.

### Revisi entri WALKTHROUGHS (CRITICAL)

- Saat arsip, **`PLAN.md` adalah sumber kebenaran** untuk isi entri. Script mengekstrak `## 1. Konteks`, `## 3. Perubahan`, dan `## 4. Fase` dari PLAN ke entri tunggal, lalu me-reset `PLAN.md`.
- **Jangan** menambah entri baru, menyelaraskan entri lama, atau menulis `WALKTHROUGHS.md` manual — semuanya melanggar aturan ini.
- Kalau dokumen lain menyebut keadaan yang sudah berubah, perbarui dokumen itu saat pekerjaan yang sama; jangan menumpuk riwayat di `WALKTHROUGHS.md`.
- Setelah reset, `PLAN.md` **wajib kosong** (lihat bagian "`PLAN.md` WAJIB kosong setelah selesai" di bawah).

### `PLAN.md` WAJIB kosong setelah selesai (CRITICAL ISSUE)

- Begitu semua fase selesai + verifikasi hijau + arsip dijalankan, **`PLAN.md` harus benar-benar kosong** — bukan template berisi `- ...`.
- Bentuk akhir yang diwajibkan (hanya ini, tidak ada heading bagian 1–7):

  ```markdown
  # PLAN

  Tidak ada rencana aktif. Riwayat pekerjaan ada di `WALKTHROUGHS.md` (satu entri keadaan) dan `git log`.
  ```

- Alasannya: PLAN yang masih berisi kerangka `- ...` mudah disalahartikan sebagai pekerjaan yang belum dikerjakan (sudah pernah terjadi).
- `archive_plan.sh` yang melakukan reset ini; kalau script tidak menghasilkan bentuk di atas, itu **bug script** dan wajib diperbaiki, bukan diperbaiki manual di PLAN.
- Siklus lengkap: `new_plan.sh "<topik>"` → kerja → `archive_plan.sh` → PLAN kosong → ulangi.
- `WALKTHROUGHS.md` tetap tidak boleh disentuh manual — hanya script (`archive_plan.sh`).

### Bagian "Pertanyaan terbuka" di PLAN

- **Format wajib: daftar bernomor** (`1.`, `2.`, …). Jangan pakai `- ` atau `- ...`; nomor dipakai sebagai pointer konteks saat merujuk pertanyaan (mis. "jawaban untuk 2"). Kalau tidak ada pertanyaan, tulis tepat: `Tidak ada; semua pertanyaan sudah dijawab.`
- **Wajib menyertakan usul + alasan.** Setiap pertanyaan diakhiri dengan `Usul: **<pilihan>** — <alasan singkat>; alasan: <alasan teknis/produk>`. Jangan hanya bertanya tanpa usul: reviewer butuh rekomendasi, bukan daftar kosong. Saat pertanyaan dijawab, keputusan pindah ke §2/§3/§4 dan usul yang tidak dipakai tetap dicatat singkat bila relevan.
- **Satu pertanyaan hanya boleh muncul sekali.** Sebelum menambah pertanyaan baru, baca ulang bagian itu dan jangan menduplikasi yang sudah ada.
- **Sudah dijawab user = hapus dari daftar.** Jangan biarkan pertanyaan terjawab menumpuk dengan label "sudah dijawab" atau pindah ke daftar lain.
- Jawaban yang sudah final **dipindahkan ke bagian yang mengikat**: keputusan masuk ke `## 2. Tujuan` / fase di `## 4. Fase` / catatan di bagian teknisnya. Bagian `## 6. Pertanyaan terbuka` hanya berisi pertanyaan yang **belum** dijawab.
- Kalau semua pertanyaan terjawab, tulis satu baris: `Tidak ada; semua pertanyaan sudah dijawab.` — jangan kosongkan heading-nya.
- Saat revisi PLAN karena permintaan baru: **perbarui** bagian yang terdampak, jangan menumpuk catatan revisi berlapis di akhir dokumen.

### Format wajib PLAN.md

- **Skema database**: kalau PLAN menyentuh skema (tabel/kolom/index baru, migrasi, drop), tulis **query SQL-nya dulu**, lalu **di bawahnya diagram Mermaid ERD** (`erDiagram`) yang mencerminkan kondisi setelah perubahan. Jangan hanya salah satu.
  urutan: query SQL → ` ```mermaid erDiagram ... ``` ` → catatan migrasi (versi schema, fallback).
  ERD wajib memuat relasi antar tabel yang berubah (mis. `persons ||--o{ vectors`), primary key, dan kolom penting hasil perubahan.
- **Mermaid wajib, bukan opsional.** ERD dan flowchart fase ditulis sebagai blok ` ```mermaid ` (bukan gambar, bukan tabel ASCII, bukan tautan). PLAN/entri WALKTHROUGHS yang menyentuh skema **wajib** memuat `erDiagram`; semua PLAN **wajib** memuat `flowchart` fase. Kalau salah satu tidak ada, PLAN dianggap belum lengkap.
- **Tipe data jujur**: di ERD tulis tipe/constraint sesuai SQL (`TEXT NOT NULL`, `CHECK (distance > 0)`, `ON DELETE CASCADE`, `UNIQUE`). Panjang/format yang hanya ditegakkan di kode (mis. nama maks 64, prefix 8 karakter, embedding 128 float32) ditulis di catatan **bawah** diagram, jangan dipalsukan sebagai `VARCHAR(n)`.
- **Fase**: daftar fase (`## 4. Fase`) diikuti **diagram Mermaid** (`flowchart`) yang menggambarkan urutan/ketergantungan fase, supaya alur kerja terlihat jelas. Node = fase (F1, F2, …), edge = urutan atau ketergantungan. Fase yang belum selesai boleh ditandai berbeda (mis. `classDef todo`).

## Aturan wajib

1. **PLAN dulu, kode belakangan.** Prompt biasa → hanya `PLAN.md`. Implementasi **hanya** setelah perintah eksplisit **yang menyebut `PLAN.md`** (mis. "kerjakan PLAN.md", "gas PLAN.md", "eksekusi PLAN.md"). Kata kerja tanpa `PLAN.md` ("gas", "eksekusi", "lanjutkan") **bukan** izin. Tidak ada pengecualian "kecil" — lihat aturan gerbang di bagian siklus PLAN.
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
- `internal/usecase` = orkestrasi; hanya bergantung pada port.
- `internal/api`, `internal/dashboard` = adapter HTTP tipis (parse, validasi bentuk, panggil use-case).
- `internal/store`, `internal/face/*`, `internal/auth`, `internal/media`, `internal/config` = adapter.
- Dilarang: handler memanggil `store` langsung, use-case memanggil `net/http`, adapter mengimpor handler.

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
.agents/scripts/archive_plan.sh   # arsip PLAN yang sudah 100% ke WALKTHROUGHS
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
- [ ] PLAN yang sudah selesai diarsipkan via `archive_plan.sh` (`WALKTHROUGHS.md` tidak diedit manual)
- [ ] Semua perubahan sudah di-commit dengan pesan jelas (working tree bersih), sesuai `.agents/workflows/development.md`
- [ ] Tidak ada secret/data baru yang ter-commit (`storage/` tidak ikut)
