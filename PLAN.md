# PLAN — Tata letak kartu review Training (tab & tombol di kolom kanan)

Dokumen kerja (draft diskusi). Keadaan repo sekarang ada di `WALKTHROUGHS.md` (snapshot point 1-7).

## 1. Konteks

- PLAN sebelumnya (tab **Assign | New** + Save/Decline) sudah dieksekusi, tetapi **posisinya salah**.
- Bukti dari tampilan: tab Assign/New, dropdown `Person`, dan tombol Save/Decline dirender di `.review-actions` — sebuah baris flex **di luar** `.review-grid`, selebar kartu. Akibatnya kontrol menumpuk di kiri di bawah foto, sementara kolom kanan (UNKNOWN candidate / Not determined / distance) kosong.
- Permintaan yang berlaku sejak awal: tab dan field berada **di bawah tulisan `distance …`** (kolom kanan), tombol Save/Decline di bawahnya — bukan baris terpisah selebar kartu.
- `web/src/app.css`: `.review-actions{display:flex;gap:12px;margin-top:18px;flex-wrap:wrap}` membuat tab, field, dan tombol berjejer horizontal sehingga sempit dan tidak sejajar dengan teks di atasnya.
- Panel MATCH juga memakai `.review-actions`, jadi tombol `Yes, add vector` / `Decline` ikut melayang di bawah grid.

## 2. Tujuan

1. Semua kontrol review berada **di dalam `.review-side`** (kolom kanan), tepat di bawah baris `distance … · added …`.
2. Urutan vertikal di kolom kanan: label status → nama/kandidat → `distance …` → (MATCH: tombol `Yes, add vector` + `Decline`) / (UNKNOWN: tab `Assign | New` → field sesuai tab → `Save` + `Decline`).
3. `.review-actions` tidak lagi baris selebar kartu: menjadi wadah vertikal (stack) di dalam kolom kanan.
4. Pada layar < 640px (grid satu kolom), kontrol tetap tampil setelah foto dan informasi — urutan sama, hanya menumpuk.
5. Tidak mengubah perilaku: tab tetap hanya menampilkan satu panel, `decision` tetap hanya dari tombol, Decline tetap `formnovalidate`.
6. Tidak ada teks baru berbahasa Indonesia.

## 3. Perubahan (rencana teknis)

### 3.1 Template (`web/public/templates/views/app/training.html`)
- Pindahkan seluruh blok `.review-actions` (tab, form Assign, form New, dan dua form MATCH) **ke dalam `<aside class="review-side">`**, setelah `<p class="muted">distance …</p>` dan tautan `Open person`.
- Di panel MATCH, bungkus dua tombol dalam `.review-buttons` agar sejajar rapi.
- Hapus `div.review-actions` pembungkus luar (atau pertahankan sebagai kelas di dalam aside bila diperlukan CSS).

Struktur hasil:

```html
<aside class="review-side">
  <p class="muted">UNKNOWN candidate</p>
  <h3>Not determined</h3>
  <p class="muted">distance 0.613 · added 08 Dec 2026 19:12</p>

  <div class="review-actions">
    <!-- UNKNOWN: tab + dua panel; MATCH: dua tombol -->
  </div>
</aside>
```

### 3.2 CSS (`web/src/app.css`)
- `.review-actions{display:flex;flex-direction:column;gap:12px;margin-top:4px}` (dari baris horizontal menjadi stack).
- `.review-buttons{display:flex;flex-wrap:wrap;gap:10px}` dan tombol tidak `flex:1` kecuali < 640px (sudah ada).
- `.review-side` diberi `align-items:stretch` agar field/select melebar penuh kolom kanan.
- `.review-grid` tetap `1.15fr 1fr`; pada `< 640px` tetap satu kolom.
- Hapus `margin-top:18px` dari `.review-actions` (tidak lagi berada di bawah grid).

### 3.3 Verifikasi
- Screenshot `/training` 1280px (dark) dengan kandidat UNKNOWN: tab, field, dan tombol berada di kolom kanan, sejajar di bawah `distance …`; tidak ada baris kosong lebar di bawah grid.
- Screenshot tab `New`: hanya input nama.
- `make test`, `./test.sh` 9/9, `make e2e`.

```mermaid
flowchart TD
    F1["F1 — Pindahkan kontrol review ke aside kolom kanan"] --> F2["F2 — CSS stack vertikal + lebar penuh"]
    F2 --> F3["F3 — Screenshot 1280px + verifikasi penuh + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3 todo
```

## 4. Fase
- [ ] F1 — `training.html`: tab/field/tombol pindah ke dalam `.review-side`; MATCH memakai `.review-buttons`
- [ ] F2 — `app.css`: `.review-actions` jadi stack vertikal, hapus margin bawah-grid, kolom kanan stretch
- [ ] F3 — `make web` + `make build`, screenshot 1280px (Assign & New), `make test`, `./test.sh` 9/9, `make e2e`, revisi `WALKTHROUGHS.md`, arsip PLAN, commit

## 5. Risiko
1. **Tinggi kolom kanan** bertambah karena kontrol pindah ke sana; pada kartu dengan foto 4:3 tinggi foto mendominasi sehingga tetap seimbang. Bila kolom kanan lebih tinggi dari foto, `.review-grid` tetap `align-items:start` sehingga tidak merusak.
2. **Mobile**: pada < 640px semua menumpuk; urutan informasi → tab → field → tombol harus tetap logis.
3. **Regresi test E2E** yang memakai `[data-review-panel]`, `#review-assign`, `#review-new`: selektor tidak berubah, hanya posisi DOM; pastikan tetap lolos.
4. **`hidden` pada panel** tetap dipasang JS; tanpa JS kedua panel tampil (tetap dapat dipakai).

## 6. Pertanyaan terbuka
Tidak ada; posisi kontrol sudah ditentukan sejak PLAN sebelumnya (di bawah baris `distance`).
