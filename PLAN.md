# PLAN — Samakan tampilan field di halaman Setting (fps & max wajah)

Dokumen kerja (draft diskusi). Keadaan repo sekarang ada di `WALKTHROUGHS.md` (snapshot point 1-7).

## 1. Konteks

- Di `/setting`, dua field baru tampil **berbeda** dari field lain: `Stream FPS (1–30)` dan `Max wajah per frame stream (1–20)` muncul sebagai kotak **putih terang** di tengah halaman bertema gelap.
- Penyebab terverifikasi di kode, bukan dugaan: kedua field memakai `input type="number"` (`web/public/templates/views/app/setting.html`), sedangkan aturan tema hanya mendaftar beberapa tipe:
  - base (baris ~152): `input[type=text]`, `[type=password]`, `[type=file]`, `[type=search]`, `input:not([type])` — **tanpa** `[type=number]`, **tanpa** `select`, **tanpa** `textarea`.
  - dark (baris ~368): daftar yang sama, juga tanpa `[type=number]`/`select`/`textarea`.
  - Selektor `:hover` dan `:focus-visible` juga hanya mencakup daftar lama.
- Akibat lain dari akar yang sama: `select` di halaman Setting (Resolusi stream) dan `select` di Training/Evaluate juga tidak mengikuti tema; perilakunya bergantung pada default browser.
- Sebelumnya (sesi Stream) sudah ditambahkan beberapa aturan tambahan untuk `select`/`textarea`/`input[type=number]` di bagian bawah `app.css`, tetapi **tidak lengkap**: tidak ada versi `:hover`, tidak ada `:focus-visible`, dan urutan/keberadaan aturan bergantung pada bagian file yang berbeda sehingga mudah tertimpa.

## 2. Tujuan

1. **Semua kontrol form memakai satu set aturan yang sama**: `input`s (text, password, search, number, file, tanpa type), `select`, `textarea` — tinggi, radius, background, border, warna teks, font, transisi identik, di **light dan dark**.
2. State `:hover` dan `:focus-visible` juga identik untuk semua kontrol di atas (border `--accent` + ring fokus).
3. Hapus aturan tambahan yang parsial/duplikat (blok `select`/`textarea`/`number` di bagian bawah `app.css`) dan ganti dengan satu blok kanonik.
4. Tidak mengubah perilaku fungsional: `type="number"` tetap membatasi `min`/`max`, `select` tetap bisa diklik, `textarea` tetap resizable.
5. Tidak menyentuh halaman lain selain efek samping positif (field di Training/Evaluate/ApiKeys otomatis ikut rapi).
6. Semua teks tetap Inggris (aturan repo); label `Stream FPS (1–30)` dan `Max wajah per frame stream (1–20)` diganti menjadi `Stream FPS (1–30)` → tetap, tetapi `Max wajah per frame stream (1–20)` → **`Max faces per stream frame (1–20)`**.

## 3. Perubahan (rencana teknis)

### 3.1 `web/src/app.css`
Ganti daftar selektor lama dengan satu grup kanonik (aturannya *digabung*, bukan ditambah blok baru di akhir file):

```css
/* base (light) */
input[type=text], input[type=password], input[type=search], input[type=number],
input[type=file], input:not([type]), select, textarea { ...aturan sekarang... }

/* hover */
input[type=text]:not(:focus-visible):hover, input[type=password]:not(:focus-visible):hover,
input[type=search]:not(:focus-visible):hover, input[type=number]:not(:focus-visible):hover,
select:not(:focus-visible):hover, textarea:not(:focus-visible):hover,
input:not([type]):not(:focus-visible):hover { border-color:#c3dcf1 }

/* focus */
input:focus-visible, select:focus-visible, textarea:focus-visible { ...ring... }

/* dark */
html.dark input[type=text], html.dark input[type=password], html.dark input[type=search],
html.dark input[type=number], html.dark input[type=file], html.dark input:not([type]),
html.dark select, html.dark textarea { background:#0d1a26; border-color:#22384a; color:var(--text) }

/* dark focus */
html.dark input[type=text]:focus-visible, ... html.dark select:focus-visible,
html.dark textarea:focus-visible { border-color:var(--accent); box-shadow:0 0 0 3px rgba(91,140,255,.28) }

/* opsi dropdown ikut tema */
select option { color: var(--text); background:#fff }
html.dark select option { background:#0d1a26; color:var(--text) }
```

Lalu **hapus** blok parsial di bawah (yang sekarang menambahkan `select`, `textarea`, `input[type=number]` tanpa hover/focus dan tanpa versi dark yang lengkap):
```css
select { cursor:pointer; appearance:auto; padding-right:8px; color:var(--text) }
select option { ... }
html.dark select option { ... }
textarea { min-height:88px; ... }
html.dark select, html.dark textarea { ... }
```

Efek yang diharapkan: field fps & max wajah tampil **sama** dengan "Match threshold", "Login rate limit", "Log retention" di light maupun dark; `select` Resolusi stream sama tinggi dan warnanya.

### 3.2 `web/public/templates/views/app/setting.html`
- `Max wajah per frame stream (1–20)` → `Max faces per stream frame (1–20)`.
- `Resolusi stream (kamera)` → `Stream resolution (camera)`.
- Urutan field tidak berubah.

### 3.3 Verifikasi visual (wajib)
- Screenshot `/setting` 1280px dalam **light** dan **dark**: enam field pertama harus identik tinggi/lebar/warna border; tiga field stream juga identik.
- Screenshot `/training` (dark) untuk memastikan `select` di tab Assign ikut rapi.

### 3.4 Test
- Tidak ada test unit CSS di repo; verifikasi lewat E2E:
  - assert ketiga field stream ada dan `type`/`tag` benar (`input[type=number]`, `select`).
  - assert computed style di dark: `backgroundColor` field number **sama** dengan field `threshold` (text). Ini menangkap regresi "field putih di dark".
- Test Go tidak berubah (tidak ada perubahan backend).

```mermaid
flowchart TD
    F1["F1 — app.css: satu grup selektor kanonik (base/hover/focus/dark)"] --> F2["F2 — hapus blok select/textarea/number yang parsial"]
    F2 --> F3["F3 — setting.html: label Inggris"]
    F3 --> F4["F4 — E2E: computed style dark sama antar field"]
    F4 --> F5["F5 — Screenshot light+dark 1280px, snapshot, commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5 todo
```

## 4. Fase
- [ ] F1 — `app.css`: gabungkan `input[type=number]`, `select`, `textarea` ke grup base + hover + focus + dark + dark-focus
- [ ] F2 — hapus blok parsial `select`/`textarea`/`input[type=number]` di bagian bawah `app.css`
- [ ] F3 — `setting.html`: `Stream resolution (camera)`, `Max faces per stream frame (1–20)`
- [ ] F4 — E2E: field stream ada + computed `backgroundColor` sama dengan field threshold di dark mode
- [ ] F5 — Screenshot `/setting` light+dark 1280px, `make web`/`make build`, revisi snapshot `WALKTHROUGHS.md`, arsip PLAN, commit

## 5. Risiko
1. **Urutan cascade**: kalau blok baru ditaruh lebih awal daripada blok lama, hasilnya tetap putih. Mitigasi: hapus blok lama (F2), jangan hanya menambah.
2. **`appearance:auto` pada select** bisa menghilangkan gaya kustom di sebagian browser; mitigasi: pertahankan `appearance:auto` (sesuai kondisi sekarang yang sudah berfungsi) dan hanya menyamakan warna/border/tinggi.
3. **`input[type=file]`** punya pseudo-element `::file-selector-button` yang tidak ikut berubah; tidak termasuk cakupan (tetap seperti sekarang) kecuali tampak mencolok di screenshot.
4. **Dark mode spesifisitas**: `html.dark input[type=number]` (0,2,1) mengalahkan `input[type=number]` (0,1,1) — aman, tapi harus ditulis lengkap per tipe, bukan `html.dark input` saja, karena aturan `input` bisa bertabrakan dengan `.dt-search input`.
5. **E2E computed style** bergantung pada `prefers-color-scheme`/kelas tema; pastikan tema di-set eksplisit lewat localStorage/`html.dark` sebelum assert.

## 6. Pertanyaan terbuka
1. Cakupan: hanya field di `/setting`, atau semua kontrol form di seluruh app? Usul: **semua kontrol** — alasan: akar masalahnya satu (daftar selektor tidak lengkap), memperbaiki sebagian akan menyisakan ketidakkonsistenan yang sama di Training/Evaluate.
2. `input[type=file]` (komponen foto) ikut disamakan? Usul: **ya, samakan tinggi/warna**, kecuali tombol `Choose file` bawaan browser yang tetap — alasan: komponen foto sudah punya gaya sendiri, cukup wrapper-nya seragam.
3. Dark mode: pakai `--panel`/token yang ada atau nilai `#0d1a26` seperti sekarang? Usul: **tetap `#0d1a26`** — alasan: nilai itu sudah dipakai semua field lain; mengganti token berarti menyentuh `DESIGN.md` dan seluruh halaman.
