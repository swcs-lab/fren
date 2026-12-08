# PLAN — Kartu review Training: tab Assign / New + Save & Decline

Dokumen kerja (draft diskusi). Keadaan repo sekarang ada di `WALKTHROUGHS.md` (snapshot point 1-7).

## 1. Konteks

- Kartu review di `/training` sekarang menaruh **dua form berdampingan** di baris bawah (`web/public/templates/views/app/training.html:24-36`): form `assign` (dropdown + "Assign to person") dan form `promote` (input nama + "+ New person").
- Masalahnya: keduanya tampil sekaligus untuk kandidat UNKNOWN, sehingga pengguna melihat dropdown **dan** input nama **dan** dua tombol submit berukuran besar — membingungkan, dan mudah salah klik.
- Tombol juga tidak konsisten: tidak ada **Decline** di panel UNKNOWN; hanya di panel MATCH ("No"). Padahal backend sudah mendukung `decision=reject` untuk semua review.
- Teks status masih campur: `{{.Pending}} menunggu`, `masuk {{.Created}}`, `Photo yang diidentifikasi`, `Buka person`, `Not determined` — dua yang terakhir sudah Inggris, sisanya belum.
- Panel MATCH (nama sudah cocok) sudah benar: dua tombol Ya/Tidak. Yang diubah hanya panel UNKNOWN.

## 2. Tujuan

1. **Panel UNKNOWN** memakai **tab** `Assign` | `New` di bawah baris `distance …`:
   - tab **Assign** aktif (default) → hanya **dropdown person** tampil.
   - tab **New** → hanya **input nama** tampil (dropdown disembunyikan).
2. Di bawah tab + field: satu baris tombol **Save** (primary) dan **Decline** (danger).
   - Tab Assign + Save → `decision=assign` dengan `person_id` terpilih (wajib dipilih, kalau kosong → error inline).
   - Tab New + Save → `decision=promote` dengan `name` (1–64 karakter, wajib; duplikat/tidak valid → error jelas).
   - **Decline** (kedua tab) → `decision=reject` tanpa field tambahan.
3. Panel MATCH tetap seperti sekarang (Yes, add vector / Decline) — hanya label "No" diganti **Decline** agar konsisten.
4. Tab tidak boleh bergantung JS berat: harus tetap berfungsi tanpa JS (progressive enhancement). Tanpa JS: kedua field tampil (fallback), dengan kedua tombol memakai form masing-masing. Dengan JS: tab menyembunyikan field non-aktif.
5. Semua teks baru berbahasa Inggris (aturan repo). Teks Indonesia yang masih ada di kartu ini diganti: `{{.Pending}} menunggu` → `{{.Pending}} pending`, `masuk {{.Created}}` → `added {{.Created}}`, `Photo yang diidentifikasi` → `Identified photo`, `Buka person` → `Open person`.
6. Tidak mengubah handler `decideReview`/`store.DecideReview` (kontrak `decision=approve|reject|assign|promote` sudah ada). Hanya validasi bentuk di sisi UI + pesan error yang lebih jelas bila field kosong.
7. Tombol submit tidak lagi melebar penuh (mengikuti lebar field), kecuali di layar < 640px.

## 3. Perubahan (rencana teknis)

### 3.1 Template (`web/public/templates/views/app/training.html`)
Struktur panel UNKNOWN yang baru:

```html
<aside class="review-side">
  <p class="muted">UNKNOWN candidate</p>
  <h3>Not determined</h3>
  <p class="muted">distance 0.452 · added 08 Dec 2026 15:07</p>

  <div class="review-tabs" role="tablist" aria-label="Assign method">
    <button class="review-tab is-active" type="button" role="tab" aria-selected="true"
            aria-controls="review-assign" data-review-tab="assign">Assign</button>
    <button class="review-tab" type="button" role="tab" aria-selected="false"
            aria-controls="review-new" data-review-tab="new">New</button>
  </div>

  <!-- Assign -->
  <form method="post" action="/training/review/{{.Review.ID}}" id="review-assign"
        class="review-panel" data-review-panel="assign" role="tabpanel">
    <input type="hidden" name="decision" value="assign">
    <label class="stack">
      <span class="muted">Person</span>
      <select name="person_id" required>
        <option value="">Choose person…</option>
        {{range .Persons}}<option value="{{.ID}}">{{.Name}}</option>{{end}}
      </select>
    </label>
    <div class="review-buttons">
      <button class="primary review-btn" type="submit">Save</button>
      <button class="danger review-btn" type="submit" name="decision" value="reject">Decline</button>
    </div>
  </form>

  <!-- New -->
  <form method="post" action="/training/review/{{.Review.ID}}" id="review-new"
        class="review-panel" data-review-panel="new" role="tabpanel" hidden>
    <input type="hidden" name="decision" value="promote">
    <label class="stack">
      <span class="muted">New person name</span>
      <input name="name" maxlength="64" required placeholder="New person name">
    </label>
    <div class="review-buttons">
      <button class="primary review-btn" type="submit">Save</button>
      <button class="danger review-btn" type="submit" name="decision" value="reject">Decline</button>
    </div>
  </form>
</aside>
```

Catatan implementasi:
- Decline memakai `name="decision" value="reject"` pada tombol **di dalam form** yang sama. Browser mengirim `decision` dua kali (hidden + tombol); `r.FormValue("decision")` mengambil nilai pertama → **salah**. Karena itu: **hapus** input hidden `decision` pada form dan pakai dua tombol bernama `decision` (`value="assign"` / `"promote"` untuk Save, `value="reject"` untuk Decline). Itu membuat satu form per panel tanpa hidden yang bertabrakan.
- `required` pada `select`/`input` hanya berlaku saat tombol Save ditekan; tombol Decline diberi `formnovalidate` agar tidak terblokir validasi field.
- Tanpa JS: `hidden` pada panel New membuat Assign yang tampil. Agar tab tetap berguna, `hidden` ditambahkan **oleh JS** (`enhanceReviewTabs()`), bukan di markup — sehingga tanpa JS kedua field tampil (dua form masing-masing) dan tetap bisa dipakai.

### 3.2 JS (`web/src/training.js` baru, diinisialisasi dari `main.js`)
- `enhanceReviewTabs()`: cari `[data-review-tab]`; kalau ada, sembunyikan panel non-aktif (`[data-review-panel]`), pasang listener klik untuk ganti tab (set `aria-selected`, `hidden`, fokus ke field aktif).
- Idempoten (aman untuk `htmx:afterSwap`), pola sama dengan `initPhotoInputs()`/`initStreamPanel()`.
- Perilaku validasi ringan: kalau Save ditekan dengan dropdown kosong, biarkan HTML5 `required` menangani (tidak ada JS tambahan).

### 3.3 CSS (`web/src/app.css`)
- `.review-tabs` gaya sama dengan `.tabs`/`.photo-tab` yang sudah ada (border-bottom, `is-active` memakai `--accent`, `:focus-visible`).
- `.review-panel .stack` → label bertumpuk (span + field).
- `.review-buttons` → `display:flex; gap:10px; flex-wrap:wrap`; tombol **tidak** `flex:1` (lebar mengikuti isi) kecuali `< 640px` → `flex:1 1 auto`.
- Di layar < 640px: tab tetap satu baris; tombol Save/Decline memenuhi lebar.

### 3.4 Test
- **Go** (`internal/api/api_test.go`): perbarui assertion halaman training:
  - kandidat UNKNOWN memuat `data-review-tab="assign"`, `data-review-tab="new"`, `value="reject"` (Decline) dan **tidak** lagi memuat teks `Assign to person` / `+ New person`.
  - kandidat MATCH tetap memuat `Yes, add vector` dan `No` → ganti jadi `Decline`.
  - `TestTrainingReviewDecline`: pastikan `decision=reject` menghapus review + file dan **tidak** menambah vektor (bila belum ada).
- **E2E** (`e2e/tests/app.spec.ts`): buka `/training` dengan kandidat UNKNOWN (seed via Playground), lalu:
  1. Tab `New` tersembunyi secara default; klik tab `New` → input nama tampil, dropdown tersembunyi.
  2. Klik tab `Assign` → dropdown tampil lagi.
  3. Decline menghapus kandidat (jumlah pending turun 1, tombol bertambah).
- Tidak ada test untuk perilaku tanpa JS (cukup dijelaskan).

### 3.5 Teks Inggris di kartu review
| Sekarang | Ganti |
|---|---|
| `{{.Pending}} menunggu` | `{{.Pending}} pending` |
| `masuk {{.Review.Created}}` | `added {{.Review.Created}}` |
| `Photo yang diidentifikasi` | `Identified photo` |
| `Buka person` | `Open person` |
| `No` (tombol MATCH) | `Decline` |
| `Assign to person` | `Save` (tab Assign) |
| `+ New person` | `Save` (tab New) |

```mermaid
flowchart TD
    F1["F1 — Template: tab Assign/New + Save/Decline, teks English"] --> F2["F2 — JS training.js: enhanceReviewTabs (idempoten, htmx-safe)"]
    F2 --> F3["F3 — CSS: review-tabs, review-panel, review-buttons + responsif <640px"]
    F3 --> F4["F4 — Test Go (string baru) + E2E tab & decline"]
    F4 --> F5["F5 — Verifikasi (make test, test.sh 9/9, e2e, build), snapshot, commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5 todo
```

## 4. Fase
- [ ] F1 — `training.html`: panel UNKNOWN jadi tab Assign/New dengan field terpisah, tombol Save + Decline (tanpa hidden `decision` yang bertabrakan), teks kartu ke bahasa Inggris
- [ ] F2 — `web/src/training.js` + init di `main.js` dan `htmx:afterSwap` (idempoten)
- [ ] F3 — CSS `.review-tabs`/`.review-panel`/`.review-buttons`, tombol tidak melebar penuh, responsif < 640px
- [ ] F4 — Test Go (assertion string/tab baru) + E2E (tab switch, decline mengurangi pending)
- [ ] F5 — Verifikasi penuh, screenshot 1280px (dark + light), revisi snapshot `WALKTHROUGHS.md`, arsip PLAN, commit

## 5. Risiko
1. **`decision` ganda**: hidden input + tombol bernama sama membuat `FormValue` mengambil nilai pertama. Mitigasi: satu sumber saja (tombol), dan test memastikan `reject` benar-benar dipakai.
2. **Tanpa JS**: kalau `hidden` dipasang di markup, tab New tidak bisa dibuka. Mitigasi: `hidden` hanya ditambahkan oleh JS.
3. **`required` memblokir Decline**: Decline memakai `formnovalidate` supaya tetap bisa menolak kandidat tanpa mengisi field.
4. **htmx swap menghapus listener**: `enhanceReviewTabs()` harus idempoten dan dipanggil pada `htmx:afterSwap` (pola yang sudah dipakai `initPhotoInputs`).
5. **Regresi test lama**: assertion lama menyebut `Assign to person`/`+ New person`/`No`; semua harus diperbarui bersamaan.
6. **Label ganda**: `Save` muncul di dua form (Assign dan New) — hanya satu yang terlihat berkat tab. Test tidak boleh mengandalkan teks `Save` saja; gunakan `#review-assign`/`#review-new`.

## 6. Pertanyaan terbuka
1. Tab default saat kandidat UNKNOWN: **Assign** (seperti sekarang) atau **New**? Usul: **Assign** — alasan: sebagian besar kandidat berasal dari orang yang sudah ada di dataset; `New` dipakai saat benar-benar orang baru.
2. Declina di panel MATCH: ganti label `No` menjadi `Decline` agar konsisten, atau biarkan `No`? Usul: **Decline** — alasan: sejajar dengan panel UNKNOWN, dan "No" ambigu (tidak jelas menolak apa).
3. Kalau dropdown person kosong (belum ada person sama sekali) dan tab Assign aktif: sembunyikan tab Assign, atau tetap tampil dengan pesan "no people yet"? Usul: **tetap tampil dengan pesan** — alasan: pengguna melihat opsi yang tersedia tanpa harus menebak; field dinonaktifkan.
