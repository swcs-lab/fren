---
name: glassmorphism-guard
description: Jaga konsistensi sistem visual glassmorphism dashboard (token, blur, kontras, fallback, tema Chart.js) sesuai DESIGN.md. Pakai saat menambah atau mengubah komponen dashboard, CSS, atau chart.
---

# Glassmorphism guard

Sumber kebenaran: `DESIGN.md`. Skill ini memeriksa penerapannya; bukan alasan untuk menambah efek baru.

## Kapan dipakai

- Menambah/mengubah template, partial htmx, atau CSS dashboard.
- Menambah komponen baru (card, tabel, badge, form, toast, chart).
- Review tampilan sebelum merge.

## Token wajib

| Keperluan | Pakai |
|---|---|
| Latar halaman | `--bg-base` + dua radial wash (`--bg-wash-1/2`) |
| Panel kaca | `.glass` (gradient putih 4–10%, border `--glass-line`, blur `--blur`, radius `--r-lg`) |
| Teks utama | `--text` |
| Metadata | `--muted` (≥ 4.5:1) |
| Aksen/aksi | `--accent` saja |
| Status | `--ok`, `--warn`, `--danger` + teks status |
| Radius | `--r-sm` 10, `--r-md` 14, `--r-lg` 18 |

Dilarang mengarang warna/radius/blur baru. Kalau butuh token baru, tambahkan dulu di `DESIGN.md`.

## Batas pemakaian kaca

- Maksimum **2 lapis** glass bertumpuk (sidebar + card). Tabel panjang: permukaan translucent solid, **tanpa** `backdrop-filter`.
- `backdrop-filter` hanya untuk elemen diam (panel, card, toast). Jangan pada baris tabel atau elemen yang di-scroll.
- Wajib ada fallback:

```css
@supports not (backdrop-filter: blur(1px)) {
  .glass { background: #131c25; }
}
```

## Kontras & aksesibilitas

- Teks muted di atas `--bg-base` harus ≥ 4.5:1; jangan taruh `--faint` untuk teks penting.
- Fokus keyboard: `:focus-visible` → `--ring`, jangan `outline: none`.
- Badge status selalu punya teks; warna bukan satu-satunya penanda.
- Target klik ≥ 40px; form pakai `<label>` nyata.

## Chart.js

- Ambil warna dari token (`--text`, `--muted`, `--accent`, `--warn`); grid `rgba(255,255,255,.08)`.
- Tanpa shadow, gradient fill berlebihan, atau border putih tebal.
- Satu aksen untuk data utama; status memakai `--ok`/`--warn`.
- `prefers-reduced-motion` → `animation: false`.
- Chart.js **vendored** (`static/chart.umd.min.js`), bukan CDN.

## Gerak

- Transisi 120–160 ms, hanya `background`, `border-color`, `opacity`, `transform: translateY(1px)`.
- Tidak ada animasi masuk per elemen, tidak ada parallax.
- Reduced motion: semuanya mati.

## Checklist review

- [ ] Semua warna/radius/blur berasal dari token `DESIGN.md`.
- [ ] Glass tidak dipakai di tabel panjang atau bertumpuk > 2 lapis.
- [ ] Fallback `@supports` ada dan menghasilkan latar solid.
- [ ] Kontras muted dan badge lolos (cek DevTools).
- [ ] Chart.js memakai tema token, animasi dimatikan untuk reduce-motion.
- [ ] Tidak ada aset eksternal di Network tab.
- [ ] Screenshot 1280px & 390px tanpa teks terpotong.
- [ ] Keyboard-only pass pada halaman yang diubah.

## Kesalahan umum

| Salah | Benar |
|---|---|
| `bg-white/5` tanpa border | `.glass` (border `--glass-line` + inset highlight) |
| `blur-3xl` di semua elemen | `--blur` (18px) hanya pada panel |
| Badge hanya warna | Badge + teks `MATCH` / `UNKNOWN` |
| Chart ungu default | Warna dari token (`--accent`) |
| `rounded-2xl` acak | `--r-md` / `--r-lg` sesuai komponen |
| Border putih penuh (`border-white`) | `border-white/14` |
