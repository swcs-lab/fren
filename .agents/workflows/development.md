# Workflow: development

Alur yang dipakai setiap kali mengubah repo ini. Ringkasnya: pahami → rencanakan → ubah
minimum → verifikasi → arsipkan → commit. Jangan lompat langkah.

Workflow lain ada di folder ini (satu file per topik, mis. `datatable.md`).

```mermaid
flowchart TD
    A([Mulai]) --> B[Baca AGENTS.md<br/>+ DESIGN.md kalau UI]
    B --> C[Baca WALKTHROUGHS.md<br/>jangan ulangi kerja lama]
    C --> D{Pekerjaan lebih<br/>dari satu baris?}
    D -- ya --> E[Tulis PLAN.md<br/>konteks · tujuan · fase checklist]
    D -- tidak --> F[Langsung ubah]
    E --> G[Petakan dampak:<br/>rg pemanggil + test + fixture]
    G --> H[Ubah minimum<br/>+ test kecil]
    F --> H
    H --> I{make build<br/>hijau?}
    I -- tidak --> H
    I -- ya --> J{make test<br/>hijau?}
    J -- tidak --> H
    J -- ya --> K{./test.sh<br/>9/9?}
    K -- tidak --> H
    K -- ya --> L{UI / template<br/>berubah?}
    L -- ya --> M[make web + screenshot<br/>1280 & 390]
    L -- tidak --> N{API berubah?}
    M --> N
    N -- ya --> O[make swagger]
    N -- tidak --> P{PLAN.md<br/>100%?}
    O --> P
    P -- tidak --> H
    P -- ya --> Q[Revisi WALKTHROUGHS.md<br/>bagian 1-7 yang terdampak]
    Q --> Q2[archive_plan.sh<br/>reset PLAN.md]
    Q2 --> R[Commit eksplisit:<br/>stage grup file + pesan]
    Q -.-> Q3{Revisi atau<br/>tulis ulang?}
    Q3 -- revisi --> Q
    Q3 -- tulis ulang --> Q4[STOP<br/>AGENTS.md: rule penjaga]
    R --> S([Selesai<br/>working tree bersih])
```

```mermaid
flowchart LR
    subgraph Gerbang verifikasi
        V1[make build] --> V2[make test]
        V2 --> V3[test.sh 9/9]
        V3 --> V4[make e2e]
        V4 --> V5[make swagger]
    end
    V1 -.gagal.-> X[Perbaiki lalu ulang dari awal]
    X --> V1
```

## 0. Sebelum menyentuh kode

0. **Gerbang PLAN (CRITICAL).** Prompt biasa dari user = **revisi `PLAN.md` saja**, nol perubahan kode.
   Kode baru boleh disentuh **hanya** setelah perintah eksplisit **yang menyebut `PLAN.md`**:
   "kerjakan PLAN.md", "gas PLAN.md", "eksekusi PLAN.md", "implementasikan PLAN.md", "kerjakan F1 PLAN.md".
   Kata kerja tanpa `PLAN.md` ("gas", "eksekusi", "lanjutkan", "gas kerjakan") **bukan** izin.
   Kalau ragu → anggap revisi rencana, lalu tanya sekali. Tidak ada pengecualian "perubahannya kecil".
   Detail: `AGENTS.md` bagian "Aturan gerbang".
1. Baca `AGENTS.md` (aturan), `DESIGN.md` (kalau menyentuh UI).
2. Baca `WALKTHROUGHS.md` (snapshot keadaan repo) — jangan mengulang kerja yang sudah ada dan jangan menyimpang dari keputusan di bagian 7.
3. Kalau pekerjaannya lebih dari satu baris: tulis `PLAN.md` (konteks, tujuan, perubahan,
   fase berupa checklist `- [ ]`, risiko, pertanyaan terbuka).
4. Petakan dampak: `rg` semua pemanggil fungsi/tipe yang akan diubah, termasuk test,
   fixture, template, dan dokumentasi. Itu isi perubahannya; fitur tambahan bukan.

## 1. Saat mengubah

- Ambil perubahan terkecil yang menyelesaikan seluruh masalah, bukan yang paling canggih.
- Ikuti struktur yang sudah ada (domain → usecase → adapter, DTO di handler).
- Perubahan logika wajib disertai test kecil. Perubahan trivial tidak perlu.
- UI: token dari `DESIGN.md`, tanpa CDN, tanpa emoji ikon.
- Jangan jalankan backend di background; pakai `make dev` / `make trigger`
  (`backend-runtime.md`).
- Shortcut yang punya batas diketahui ditandai komentar: `shortcut: <batas>, <kapan upgrade>`.

## 2. Verifikasi (Loop Engineering)

Urut dari murah ke mahal; berhenti di langkah pertama yang merah, perbaiki, ulangi dari awal.

```bash
make build        # wajib sukses (CGO_ENABLED=1, dlib tersedia)
make test         # gofmt + golangci-lint + go vet + go test + Vitest
./test.sh         # regresi uji/ — target minimal 9/9 (penurunan harus dilaporkan)
make web          # kalau template/CSS/JS berubah -> web/dist ikut di-embed
make e2e          # Playwright, storage kosong, port 5051
make swagger      # kalau endpoint /api/v1 berubah
```

- Angka regresi dibandingkan dengan angka di `WALKTHROUGHS.md` bagian 4, bukan ditebak.
- Yang tidak bisa dijalankan (mis. dlib tidak terpasang) dilaporkan apa adanya di jawaban;
  jangan mengaku hijau.
- Checklist `PLAN.md` dan `DESIGN.md` harus 100% sebelum lanjut ke langkah 3.

## 3. Arsipkan rencana

```bash
.agents/scripts/archive_plan.sh
```

Hanya kalau semua fase selesai. Script menolak kalau masih ada `- [ ]` atau `WALKTHROUGHS.md`
masih berformat entri bertanggal.

**Sebelum/sesudah arsip:** revisi `WALKTHROUGHS.md` — **revisi, bukan tulis ulang**: tambah knowledge baru yang belum
tercatat, hapus/ganti yang sudah salah, biarkan bagian yang masih akurat. Jangan menambah entri bertanggal; riwayat
per tanggal ada di git (`git log -p -- WALKTHROUGHS.md`). Script hanya memvalidasi + me-reset `PLAN.md`.

Rule penjaga (wajib lolos semua sebelum commit):

```bash
grep -cE '^## [1-7]\.' WALKTHROUGHS.md          # R1 tetap point 1-7
grep -cE '20[0-9]{2}-[0-9]{2}-[0-9]{2}' WALKTHROUGHS.md   # R2 harus 0 (tanpa tanggal)
grep -nE '^- \[[ x]\]|^# PLAN' WALKTHROUGHS.md  # R3 harus kosong (bukan salinan PLAN)
git diff --stat WALKTHROUGHS.md                 # R4 penurunan >30% baris wajib dijelaskan
```

R5 — setiap klaim baru dibaca dari kode/Makefile/skema/test, bukan dari arsip lama. Klaim yang belum dicek ditandai
"belum diverifikasi". Rincian: `AGENTS.md` bagian "Rule penjaga `WALKTHROUGHS.md`".

## 4. Commit (wajib, setiap pekerjaan selesai)

Commit adalah bagian Definition of done, bukan langkah opsional. Jangan biarkan perubahan
menggantung di working tree.

```mermaid
flowchart TD
    A[git status --short] --> B[git add -A -n<br/>DRY RUN cek file terlarang]
    B --> C{Ada storage/ .env<br/>bin/ node_modules?}
    C -- ya --> D[Jangan stage<br/>perbaiki .gitignore / buang file]
    D --> B
    C -- tidak --> E[git add grup-file<br/>eksplisit, bukan git add .]
    E --> F[git diff --cached --stat<br/>cek ukuran]
    F --> G[git commit<br/>type(scope): ringkasan + body]
    G --> H([git status bersih<br/>laporkan hash di jawaban])
```

```bash
git status --short           # lihat apa yang berubah
git add -A -n                # DRY RUN: pastikan tidak ada yang terlarang
git add <grup-file>          # stage eksplisit (jangan `git add .` buta)
git diff --cached --stat     # cek ukuran & file yang masuk
git commit                   # pesan: type(scope): ringkasan + body alasan
```

Aturan:

- **Satu commit = satu pekerjaan utuh**: kode + test + dokumen yang berubah karenanya.
  Perubahan tak berhubungan dipisah jadi commit lain.
- Yang **tidak boleh** ikut: `storage/`, `.env`, `bin/`, `tmp/`, `node_modules/`, `web/dist/`
  (gitignored — biarkan), file >10 MB baru, secret, data pribadi.
- Yang **harus** ikut kalau berubah: kode, test, `AGENTS.md`/`DESIGN.md`/`PLAN.md`,
  `.env.example`, `go.mod`/`go.sum`, `web/package.json`/`deno.lock`, `Makefile`.
- Format pesan:

  ```
  type(scope): ringkasan singkat (<= 72 karakter)

  - alasan/isi perubahan, bukan daftar nama file
  - hal yang diverifikasi (mis. "make test hijau, test.sh 9/9")
  ```

  `type` = feat | fix | refactor | test | docs | chore | perf.
- Commit hanya setelah verifikasi relevan hijau. Kalau ada yang merah: jangan commit,
  atau commit dengan pesan yang jelas menyebut bagian mana yang belum hijau — dan katakan
  di jawaban.
- **Tanpa diminta**: jangan push, force-push, amend commit lama, rebase, atau tag.
- Jangan pernah `--no-verify`.

## 5. Setelah commit

- `git status` bersih; laporkan hash commit + apa yang berubah di jawaban.
- Kalau pekerjaan besar: perbarui `README.md` bagian yang terdampak.
- Kalau ada utang teknis yang sengaja ditunda: catat di jawaban, bukan di `WALKTHROUGHS.md`.
- Kalau keadaan repo berubah (menu, skema, config, keputusan): revisi bagian snapshot yang terdampak di
  `WALKTHROUGHS.md` pada commit yang sama — tambah yang baru, hapus/ganti yang sudah salah, jangan tulis ulang.
  Sebutkan di jawaban bagian mana yang dihapus dan alasannya.

## Perintah cepat

| Situasi | Perintah |
|---|---|
| Cek cepat sebelum commit | `make test` |
| Verifikasi penuh | `make verify` |
| Restart backend dev | `make trigger` |
| Lihat riwayat | `git log --oneline -10`, `git log -p -- WALKTHROUGHS.md` |
| Keadaan repo sekarang | `WALKTHROUGHS.md` (snapshot point 1–7) |
| Arsip rencana selesai | `.agents/scripts/archive_plan.sh` (revisi snapshot dulu) |
