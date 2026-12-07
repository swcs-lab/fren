# Rule: alur kerja & commit

Alur yang dipakai setiap kali mengubah repo ini. Ringkasnya: pahami → rencanakan → ubah
minimum → verifikasi → arsipkan → commit. Jangan lompat langkah.

## 0. Sebelum menyentuh kode

1. Baca `AGENTS.md` (aturan), `DESIGN.md` (kalau menyentuh UI).
2. Baca `WALKTHROUGHS.md` — jangan mengulang pekerjaan yang sudah pernah selesai.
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

- Angka regresi dibandingkan dengan hasil terakhir di `WALKTHROUGHS.md`, bukan ditebak.
- Yang tidak bisa dijalankan (mis. dlib tidak terpasang) dilaporkan apa adanya di jawaban;
  jangan mengaku hijau.
- Checklist `PLAN.md` dan `DESIGN.md` harus 100% sebelum lanjut ke langkah 3.

## 3. Arsipkan rencana

```bash
.agents/scripts/archive_plan.sh
```

Hanya kalau semua fase selesai. Script menolak kalau masih ada `- [ ]`.
**`WALKTHROUGHS.md` tidak pernah diedit manual** — hanya script ini yang menulisnya.

## 4. Commit (wajib, setiap pekerjaan selesai)

Commit adalah bagian Definition of done, bukan langkah opsional. Jangan biarkan perubahan
menggantung di working tree.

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

## Perintah cepat

| Situasi | Perintah |
|---|---|
| Cek cepat sebelum commit | `make test` |
| Verifikasi penuh | `make verify` |
| Restart backend dev | `make trigger` |
| Lihat riwayat | `git log --oneline -10`, `WALKTHROUGHS.md` |
| Arsip rencana selesai | `.agents/scripts/archive_plan.sh` |
