# WALKTHROUGHS

Keadaan repo sebelum `PLAN.md` terakhir dieksekusi. Satu entri, direvisi tiap arsip.
Riwayat lengkap: `git log -p -- WALKTHROUGHS.md`.
DILARANG diedit manual. Hanya `.agents/scripts/archive_plan.sh` yang menulis file ini.

## 2026-12-08T08:40:43Z — keadaan sebelum "PLAN — WALKTHROUGHS jadi satu entri keadaan, direvisi tiap PLAN"

### Konteks sebelum eksekusi
- `WALKTHROUGHS.md` sekarang **2165 baris / 12 entri**: tiap arsip meng-append seluruh PLAN mentah (100–900 baris), jadi file tumbuh linear selamanya dan makin berat dibaca.
- Selain append, `archive_plan.sh` juga **menulis ulang entri lama** (blok python "selaraskan entri lama" + wajib mengisi `## 7. Perubahan WALKTHROUGHS`). Arsip yang diklaim permanen ternyata terus diubah, dan tiap arsip menambah pekerjaan koreksi.
- Isi arsip itu sudah ada di git (`git log -p -- WALKTHROUGHS.md`); menyalinnya utuh ke file tidak menambah informasi.
- Keputusan user: `WALKTHROUGHS.md` **satu entri saja**, berisi keadaan **sebelum** `PLAN.md` sekarang dieksekusi. Setelah PLAN dieksekusi, entri itu **direvisi memakai `PLAN.md`** (bukan ditimpa buta, bukan ditambah), baru `PLAN.md` di-reset.

### Yang dieksekusi
- [x] F1 — `archive_plan.sh`: hapus penyelaras entri lama + validasi §7 + append; tulis satu entri dari §1/§3/§4 PLAN
- [x] F2 — `AGENTS.md` (aturan satu entri + DoD), `new_plan.sh` (tanpa §7), `.agents/workflows/development.md`
- [x] F3 — Uji di direktori sementara: hasil = 1 entri, jalan dua kali tetap 1 entri, guard `- [ ]` dan template kosong menolak, reset `PLAN.md` = 3 baris
- [x] F4 — Arsip PLAN ini dengan script baru (2165 baris → 1 entri), lalu commit

### Yang berubah karena PLAN ini
- `.agents/scripts/archive_plan.sh`
- `AGENTS.md`
- `.agents/scripts/new_plan.sh`
- `.agents/workflows/development.md`
- Urutan aman
