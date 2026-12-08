# PLAN — Perbaikan UI: panah datatable, field Setting, tab review Training

Dokumen kerja (draft diskusi). Keadaan repo sekarang ada di `WALKTHROUGHS.md` (snapshot point 1-7).
Dokumen ini menggabungkan tiga pekerjaan UI yang masih terbuka; dikerjakan berurutan (P1 → P2 → P3).

## 1. Konteks

### 1.1 Panah datatable berulang (bug, prioritas tertinggi)
- Pemilih jumlah baris di footer datatable (`select.dt-size`) menampilkan **panah ke bawah berulang** memenuhi lebar elemen (terlihat di `/dataset`, `/api-keys`, `/origins`).
- Bukti dari computed style di browser (`/dataset`, tema dark):
  `appearance: none`, `backgroundImage: <svg>`, **`backgroundRepeat: repeat`**, **`backgroundSize: auto`**.
- Sebabnya: `web/src/app.css` punya aturan global
  `html.dark select, html.dark textarea { background: #0d1a26; border-color: #22384a; color: var(--text) }`.
  Shorthand `background` **mereset** `background-repeat/size/position`, sedangkan `.dt-size` hanya menetapkan `background-image` (panah SVG) tanpa `no-repeat`/`size`. Hasilnya gambar panah diulang.
- Di tema terang bug ini belum terlihat karena tidak ada aturan yang mereset, tetapi tetap rapuh: begitu ada aturan `background` lain yang lebih spesifik, masalahnya muncul lagi.
- Bug ini bukan sekadar kosmetik: elemen jadi tidak terbaca sebagai dropdown (panah menutupi angka), dan lebar 180px berasal dari `min-width` input global, bukan dari `.dt-size`.

### 1.2 Field stream di Setting tampil berbeda
- `Stream FPS` dan `Max faces per stream frame` tampil sebagai kotak **putih terang** di tema gelap, berbeda dari field lain.
- Sebabnya sama-sama CSS: daftar selektor tema tidak konsisten antar blok.
  - base (`~152`): `input[type=text|password|file|search]`, `input:not([type])` — **tanpa** `[type=number]`, `select`, `textarea`.
  - dark (`~368`): daftar yang sama, juga tanpa `[type=number]`/`select`/`textarea`.
  - Blok parsial yang ditambahkan belakangan (`select`, `textarea`, `input[type=number]`, `html.dark select, html.dark textarea`) **tidak lengkap**: tanpa `:hover`, tanpa `:focus-visible`, dan memakai shorthand `background` (itulah yang memicu bug 1.1).
- Akibat lain: `select` di tab review Training dan di Evaluate juga tidak mengikuti tema.

### 1.3 Kartu review Training (sudah disetujui, belum dieksekusi)
- Panel UNKNOWN menampilkan **dropdown person dan input nama sekaligus** dengan dua tombol submit besar; tidak ada Decline.
- Rencana yang disetujui: tab **Assign | New** di bawah baris `distance …`, lalu satu baris tombol **Save** dan **Decline**; panel MATCH tetap dua tombol (`Yes, add vector` / `Decline`).
- Catatan teknis yang harus dipatuhi (dari pembahasan sebelumnya):
  - `decision` **tidak boleh** ditulis dua kali (hidden input + tombol): `r.FormValue()` mengambil nilai pertama. Pakai tombol bernama `decision` sebagai satu-satunya sumber.
  - `hidden` pada panel dipasang **oleh JS**, bukan markup, agar tanpa JS kedua field tetap bisa dipakai.
  - Tombol Decline memakai `formnovalidate` agar `required` tidak memblokir.
  - `enhanceReviewTabs()` harus idempoten dan dipanggil pada `htmx:afterSwap`.

### 1.4 Catatan proses
- PLAN tab Training sebelumnya (`bb2dfca`) sempat tertimpa PLAN Setting. Dokumen ini menggabungkannya agar tidak ada pekerjaan yang hilang.

## 2. Tujuan

1. **Panah `select` hanya satu** di semua tema dan semua halaman: `background-repeat: no-repeat`, `background-position: right 10px center`, `background-size: 12px 12px`, dengan `appearance: none` dan padding kanan yang cukup.
2. **Satu set aturan kontrol form** untuk `input[type=text|password|search|number|file]`, `input:not([type])`, `select`, `textarea` — tinggi, radius, border, warna, font, transisi identik, di light **dan** dark, termasuk `:hover` dan `:focus-visible`.
3. Larangan shorthand: aturan tema hanya boleh memakai **longhand** (`background-color`, `border-color`, `color`) agar tidak mereset properti latar lain.
4. `select.dt-size` memakai `width: auto` (bukan mewarisi `min-width: 180px` dari input global) supaya lebarnya sesuai isi.
5. Field stream di Setting tampil **sama persis** dengan field lain (light & dark); labelnya berbahasa Inggris.
6. Kartu review Training: tab Assign/New + Save/Decline sesuai §1.3.
7. Semua teks baru berbahasa Inggris; tidak ada regresi fungsional (min/max number, dropdown tetap bisa diklik, Decline tidak terblokir validasi).

## 3. Perubahan (rencana teknis)

### 3.1 CSS: satu blok kanonik (`web/src/app.css`)
Ganti daftar selektor lama + hapus blok parsial, menjadi:

```css
/* base */
input[type=text], input[type=password], input[type=search], input[type=number],
input[type=file], input:not([type]), select, textarea {
  /* properti yang sekarang sudah ada (height 40, radius, border, bg, color, font, transition) */
}
/* hover */
input[type=text]:not(:focus-visible):hover, input[type=password]:not(:focus-visible):hover,
input[type=search]:not(:focus-visible):hover, input[type=number]:not(:focus-visible):hover,
select:not(:focus-visible):hover, textarea:not(:focus-visible):hover,
input:not([type]):not(:focus-visible):hover { border-color: #c3dcf1 }
/* focus */
input:focus-visible, select:focus-visible, textarea:focus-visible { /* ring yang sudah ada */ }

/* dark — LONGHAND saja */
html.dark input[type=text], html.dark input[type=password], html.dark input[type=search],
html.dark input[type=number], html.dark input[type=file], html.dark input:not([type]),
html.dark select, html.dark textarea {
  background-color: #0d1a26; border-color: #22384a; color: var(--text)
}
/* dark focus */
html.dark input:focus-visible, html.dark select:focus-visible, html.dark textarea:focus-visible {
  border-color: var(--accent); box-shadow: 0 0 0 3px rgba(91,140,255,.28)
}
/* opsi dropdown */
select option { color: var(--text); background-color: #fff }
html.dark select option { color: var(--text); background-color: #0d1a26 }
```

Dan perbaikan langsung pada `.dt-size` (+ versi dark):
```css
.dt-size {
  width: auto; min-width: 0;              /* jangan mewarisi min-width input global */
  background-repeat: no-repeat;            /* panah tidak diulang */
  background-position: right 10px center;
  background-size: 12px 12px;
}
html.dark .dt-size {
  background-color: #0e1c29; border-color: #22384a; color: var(--text);
  background-repeat: no-repeat; background-position: right 10px center; background-size: 12px 12px;
}
```
Wajib: properti `background-*` longhand ditulis ulang di aturan dark agar reset tidak mengulang bug.

### 3.2 Template Setting
- `Resolusi stream (kamera)` → `Stream resolution (camera)`.
- `Max wajah per frame stream (1–20)` → `Max faces per stream frame (1–20)`.

### 3.3 Kartu review Training (`views/app/training.html` + `web/src/training.js` + CSS)
Struktur: tab Assign/New di bawah baris `distance …`; satu form per panel; tombol `Save` (value `assign`/`promote`) dan `Decline` (value `reject`, `formnovalidate`); tanpa hidden `decision`.
Teks: `{{.Pending}} pending`, `added {{.Review.Created}}`, `Identified photo`, `Open person`, `Decline` (panel MATCH, menggantikan `No`).

### 3.4 Test
- **E2E (wajib, menangkap bug 1.1):** di `/dataset`:
  - `select.dt-size` → computed `backgroundRepeat === "no-repeat"`, `backgroundSize` mengandung `12px`, dan `getBoundingClientRect().width < 120`.
  - lakukan di **dark** dan **light**.
- **E2E (bug 1.2):** di `/setting` dark: `backgroundColor` field `input[name=stream_fps]` **sama** dengan `input[name=threshold]`.
- **E2E (1.3):** tab `New` menyembunyikan dropdown, tab `Assign` menyembunyikannya; Decline mengurangi jumlah pending.
- **Go:** assertion halaman training diperbarui (`data-review-tab="assign|new"`, `value="reject"`, tanpa `Assign to person`/`+ New person`).

```mermaid
flowchart TD
    P1["P1 — CSS: satu blok kanonik + longhand + fix .dt-size"] --> P2["P2 — Setting: label Inggris + verifikasi field seragam"]
    P2 --> P3["P3 — Training: tab Assign/New + Save/Decline"]
    P3 --> P4["P4 — E2E: panah tunggal, warna field sama, tab & decline"]
    P4 --> P5["P5 — Screenshot light+dark 1280px, snapshot, commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class P1,P2,P3,P4,P5 todo
```

## 4. Fase
- [ ] F1 — CSS: gabungkan `input[type=number]`, `select`, `textarea` ke grup base/hover/focus/dark; ganti semua shorthand `background` di aturan tema menjadi longhand; hapus blok parsial
- [ ] F2 — CSS `.dt-size`: `width:auto`, `min-width:0`, tambahkan `background-repeat/position/size` di base **dan** dark
- [ ] F3 — Setting: label `Stream resolution (camera)`, `Max faces per stream frame (1–20)`
- [ ] F4 — Training: tab Assign/New + Save/Decline, teks Inggris, `web/src/training.js` (idempoten, htmx-safe) + CSS tab/tombol
- [ ] F5 — Test: E2E panah tunggal (light+dark), warna field Setting seragam, tab & decline; perbarui assertion Go
- [ ] F6 — Verifikasi (`make test`, `./test.sh` 9/9, `make e2e`, `make build`), screenshot `/dataset` + `/setting` + `/training` (1280px, light & dark), revisi `WALKTHROUGHS.md`, arsip PLAN, commit

## 5. Risiko
1. **Shorthand `background` di tempat lain** (mis. `.dt-search`, tema) bisa mengulang bug yang sama. Mitigasi: grep `background:` di `app.css` dan ubah ke longhand bila menargetkan kontrol form.
2. **Spesifisitas dark**: `html.dark select` (0,2,1) mengalahkan `select` (0,1,1). Mitigasi: tulis properti `background-*` di kedua aturan agar tidak saling mereset.
3. **`width:auto` pada `.dt-size`** bisa menyempit berlebihan di Firefox (panah bawaan vs `appearance:none`). Mitigasi: `padding-right: 30px` dipertahankan + `min-width: 64px`.
4. **Tab tanpa JS**: kalau `hidden` dipasang di markup, tab New tak bisa dibuka. Mitigasi: `hidden` hanya oleh JS.
5. **`decision` ganda**: hidden + tombol bernama sama → `FormValue` mengambil yang pertama. Mitigasi: satu sumber (tombol), diuji.
6. **Regresi test lama**: assertion `Assign to person`, `+ New person`, `No` harus diperbarui bersamaan dengan template.
7. **Tiga pekerjaan dalam satu PLAN**: risiko perubahan saling menimpa di `app.css`. Mitigasi: F1–F2 selesai lebih dulu (CSS), baru F4 (training) yang menambah blok CSS baru di bagian bawah.

## 6. Pertanyaan terbuka
Tidak ada; keputusan sebelumnya tetap berlaku, ditambah dua keputusan baru.

### 6.1 Keputusan yang mengikat
1. **Tab review default = Assign**; panel MATCH memakai `Decline` (bukan `No`).
2. **Tab Assign tetap tampil walau belum ada person**, dengan pesan kosong; field dinonaktifkan.
3. **Semua kontrol form** (bukan hanya `/setting`) memakai satu set aturan; `input[type=file]` ikut disamakan tinggi/warna, tombol `Choose file` bawaan browser dibiarkan.
4. **Dark mode tetap memakai `#0d1a26`** (nilai yang sudah dipakai field lain), tanpa mengubah token `DESIGN.md`.
5. **Larangan shorthand `background`** pada aturan yang menyentuh kontrol form: wajib longhand (`background-color`, `background-image`, `background-repeat`, `background-position`, `background-size`).
6. **`select.dt-size` bukan 180px**: lebar mengikuti isi (`width:auto`, `min-width` kecil).
