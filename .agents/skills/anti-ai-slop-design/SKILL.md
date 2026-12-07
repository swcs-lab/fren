---
name: anti-ai-slop-design
description: Tolak pola UI/copy "AI-generated" yang generik (gradient ungu, emoji ikon, hero marketing, angka palsu) saat membangun atau me-review dashboard di repo ini. Pakai setiap kali menyentuh template, CSS, atau teks UI.
---

# Anti AI-slop design

Dipakai bersama `DESIGN.md` (token glassmorphism) dan `AGENTS.md` (aturan repo).
Tujuan: dashboard internal yang tenang, terbaca, dan jelas dibuat manusia untuk alat kerja — bukan landing page template.

## Kapan dipakai

- Menulis/mengubah template HTML, CSS, JS dashboard.
- Menulis label, pesan error, empty state, teks tombol.
- Me-review tampilan atau screenshot sebelum dianggap selesai.

## Larangan keras (visual)

1. Gradient ungu–pink, gradient text, glow neon, atau warna aksen lebih dari satu.
2. Emoji sebagai ikon (`✨`, `🚀`, `🔥`, `⚡`). Ikon harus SVG inline 18px.
3. Font eksternal, ikon CDN, animasi library dari CDN.
4. Hero besar, tagline pemasaran, "Welcome to your dashboard ✨" di halaman internal.
5. Kartu serba rounded-pill; radius mengikuti token (`10/14/18px`).
6. Shadow tebal di semua elemen, border putih 100%, atau glass di dalam glass 3 lapis.
7. Parallax, animasi masuk per elemen, skeleton loader palsu tanpa data.
8. Ilustrasi/3D/stock image dekoratif di panel data.
9. Angka placeholder ("99.9% akurasi", "Trusted by 10k users") — semua data dari query.
10. Tombol tanpa fungsi, menu mati, atau link `#`.

## Larangan keras (copy)

- Kata terlarang di UI: *seamless, elevate, unleash, supercharge, effortless, cutting-edge, revolutionary, game-changing, AI-powered magic, delve, journey*.
- Judul berbusa: "Unlock the power of…", "Your data, reimagined".
- Kalimat pemanis di error/empty state. Tulis sebab + aksi: "Belum ada data. Tambah person lewat API."
- Campur bahasa tanpa alasan (istilah teknis tetap Inggris: vector, JWT, API key; kalimat tetap Indonesia).

## Aturan tata letak

- Sidebar tetap, konten rata kiri; tidak memusatkan semua elemen.
- Satu fokus per halaman: judul → aksi utama → data.
- Tabel: header jelas, kolom angka rata kanan, tidak ada ikon dekoratif.
- Form: label di atas, error di bawah field, tombol aksi di kanan bawah.
- Spasi memakai skala 4px (8/12/16/24/32); jangan campur 13px/17px/23px.
- Warna status selalu disertai teks (MATCH/UNKNOWN), tidak hanya warna.

## Aturan gerak

- Transisi hanya untuk state: hover, focus, loading, toast; 120–160 ms.
- `prefers-reduced-motion: reduce` → semua animasi mati, termasuk Chart.js.
- Tidak ada autoplay, parallax, atau animasi loop.

## Data & kejujuran

- Chart butuh data nyata; kalau kosong tampilkan empty state, bukan grafik contoh.
- Jangan membulatkan angka sampai menyesatkan; tampilkan satuan (jarak 0.31, 9/9 benar).
- Tampilkan sumber: "dari 30 vektor di database".

## Checklist review

- [ ] Tidak ada item dari daftar larangan di atas.
- [ ] Kontras teks muted ≥ 4.5:1; badge + teks status terbaca tanpa warna.
- [ ] Keyboard-only bisa menyelesaikan alur utama.
- [ ] Network tab: 0 request eksternal (font/ikon/CDN).
- [ ] Semua tombol/menu punya tujuan nyata.
- [ ] Screenshot 1280px dan 390px: tidak ada teks terpotong, tidak ada scroll horizontal di body.
- [ ] Copy bebas kata terlarang; error/empty state berisi sebab + aksi.
- [ ] Radius, warna, blur sesuai `DESIGN.md` (tidak ada nilai acak).

## Contoh

Buruk:

```html
<div class="bg-gradient-to-r from-purple-500 to-pink-500 text-white rounded-full shadow-2xl p-12 text-center">
  <h1 class="text-5xl font-black">✨ Unlock Face AI Power ✨</h1>
  <p class="opacity-80">Seamlessly recognize everyone in seconds.</p>
  <button class="rounded-full px-8 py-4">🚀 Get Started</button>
</div>
```

Baik:

```html
<section class="glass p-6">
  <div class="flex items-baseline justify-between">
    <h2 class="text-sm font-semibold">Vektor per person</h2>
    <span class="text-xs text-muted">30 vektor · 3 person</span>
  </div>
  <canvas id="vectors-chart" height="220" aria-label="Jumlah vektor per person"></canvas>
</section>
```

## Cara verifikasi cepat

1. `go run ./cmd/sawangfr` (atau mode dev), buka tiap halaman.
2. DevTools → Network → filter "3rd-party": harus kosong.
3. Tab melalui halaman: fokus selalu terlihat, urutan masuk akal.
4. Ubah OS ke reduce-motion: tidak ada animasi tersisa.
