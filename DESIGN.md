# DESIGN — glassmorphism dashboard

Sistem visual dashboard sawang-face-recognition — tema light blue (v2, menggantikan glass gelap). Login memakai palet yang sama. Aturan kerja ada di `AGENTS.md`; larangan pola "AI slop" ada di `.agents/skills/anti-ai-slop-design/SKILL.md`.

## 1. Prinsip

1. **Data dulu.** Halaman ini alat kerja, bukan landing page: tanpa hero, tanpa tagline besar, tanpa ilustrasi dekoratif.
2. **Glass secukupnya.** Efek kaca hanya untuk panel yang mengambang di atas latar bergradasi. Tabel besar tetap solid-translucent supaya tidak berat dan tetap terbaca.
3. **Satu aksen.** Aksen teal muda dipakai untuk aksi/status, bukan untuk dekorasi. Tanpa gradient text.
4. **Tenang.** Animasi hanya untuk feedback (hover, loading, toast), ≤ 160 ms.
5. **Kontras dulu, baru estetika.** Semua teks ≥ 4.5:1 terhadap latarnya.

## 2. Token

```css
:root {
  --bg-base: #e6f4fc;
  --bg-wash-1: #d5efff;
  --bg-wash-2: #e9f8ff;
  --panel: rgba(255, 255, 255, 0.85);
  --panel-solid: #ffffff;
  --line: #dbeaf6;
  --text: #14314b;
  --muted: #6f8ca4;
  --accent: #2f6bff;
  --accent-strong: #1d4ed8;
  --ok: #1f9d55;
  --warn: #d98b2b;
  --danger: #e05252;
  --r-lg: 20px;
  --shadow: 0 16px 36px rgba(47, 107, 255, 0.10);
}
```


Latar halaman (bukan gambar, supaya ringan):

```css
body {
  background:
    radial-gradient(900px 600px at 12% -10%, var(--bg-wash-1), transparent 60%),
    radial-gradient(800px 500px at 95% 8%, var(--bg-wash-2), transparent 55%),
    var(--bg-base);
  color: var(--text);
  font-family: ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif;
}
```

Resep kaca:

```css
.glass {
  background: linear-gradient(180deg, var(--glass-strong), var(--glass));
  border: 1px solid var(--glass-line);
  border-radius: var(--r-lg);
  box-shadow: var(--shadow), inset 0 1px 0 var(--glass-hi);
  backdrop-filter: blur(var(--blur)) saturate(140%);
}
```

Fallback (wajib):

```css
@supports not (backdrop-filter: blur(1px)) {
  .glass { background: #131c25; }
}
```

## 3. Tipografi & skala

| Peran | Ukuran / bobot |
|---|---|
| Judul halaman | 20px / 600 |
| Judul kartu | 14px / 600, letter-spacing 0.01em |
| Body / tabel | 14px / 400 |
| Metadata, label | 12px / 500, warna `--muted` |
| Angka besar (stat) | 28px / 600, `font-variant-numeric: tabular-nums` |
| Vector / jarak | monospace 12px (`ui-monospace, SFMono-Regular, Menlo`) |

- Tanpa font eksternal (tidak ada request ke Google Fonts).
- Angka rata kanan di kolom numerik, `tabular-nums` supaya tidak "geser".

## 4. Layout

```
┌────────────┬──────────────────────────────────────────────┐
│ sidebar    │ topbar: judul halaman + status login          │
│ 240px      ├──────────────────────────────────────────────┤
│ glass      │ konten (max 1280, padding 24–32)              │
│            │  stat cards → chart → tabel                   │
└────────────┴──────────────────────────────────────────────┘
```

- Sidebar: 240px, ikon inline SVG 18px + label 14px, item aktif ditandai latar `--glass-strong` + garis kiri 2px aksen (bukan pill penuh).
- Topbar 56px, hanya judul + nama user + tombol logout. Tanpa breadcrumb panjang.
- < 1024px: sidebar jadi drawer (tombol di topbar), konten full width.
- Grid konten: 12 kolom; stat card 3–4 per baris, chart 2 kolom, tabel full.

## 5. Komponen

**Card / panel** — `.glass`, padding 20–24, judul 14px + slot aksi kanan (link kecil).

**Stat card** — label 12px muted, angka 28px, delta kecil 12px (opsional), tanpa ikon besar.

**Tabel**
- Wadah: `rgba(255,255,255,.03)` + border `--glass-line`, radius `--r-md`.
- Header sticky, 12px uppercase `--muted`, border bawah.
- Baris 44px, zebra `rgba(255,255,255,.02)`, hover `rgba(255,255,255,.05)`.
- Kolom vektor: monospace, scroll horizontal, tanpa backdrop-filter.

**Badge status**
- `MATCH`: teks `--ok`, latar `rgba(111,227,193,.12)`, border `rgba(111,227,193,.35)`.
- `UNKNOWN`: teks `--warn`, latar `rgba(245,194,107,.12)`, border `rgba(245,194,107,.35)`.
- Bentuk `--r-pill`, 12px/600, padding 2px 10px. Tanpa emoji.

**Tombol**
- Primary: latar `--accent`, teks `#062a22`, hover 8% lebih gelap, radius `--r-sm`.
- Ghost: transparan, border `--glass-line`, teks `--text`.
- Danger: border + teks `--danger`, latar transparan.
- Tinggi 36–40px, padding 12–16px, `:focus-visible` pakai `--ring`.

**Input**
- Latar `rgba(0,0,0,.25)`, border `--glass-line`, radius `--r-sm`, tinggi 40px.
- Label di atas (12px muted), pesan error 12px `--danger` di bawah.

**Upload (Playground)**
- Drop zone: border dashed `--glass-line`, radius `--r-md`, tinggi 160px, teks "Tarik gambar ke sini atau pilih file".
- Preview kecil 96×96 dengan radius `--r-sm`; tombol "Uji" primary.
- Loading: teks "Memproses…" + spinner garis 14px, tanpa skeleton palsu.

**Switch (Setting)**
- Track 40×22px, radius pill, `rgba(255,255,255,.10)` saat mati, `--accent` saat hidup.
- Knob 18px putih, transisi 140ms; label teks di kiri (`Swagger`), status "Nyala/Mati" 12px `--muted`.
- `:focus-visible` = `--ring`; `role="switch"` + `aria-checked`; perubahan langsung POST (tanpa tombol simpan).

**Toast / flash**
- Pojok kanan atas, `.glass`, border kiri 2px sesuai status, auto-hilang 4 dtk.

**Empty state**
- Satu baris penjelasan + satu aksi. Tanpa ilustrasi besar.

## 6. Chart.js

```js
const theme = {
  text: '#9aa7b4', grid: 'rgba(255,255,255,.08)', accent: '#6fe3c1',
  accentFill: 'rgba(111,227,193,.18)', warn: '#f5c26b', danger: '#ff8a8a'
};
Chart.defaults.color = theme.text;
Chart.defaults.font.family = 'ui-sans-serif, system-ui, sans-serif';
Chart.defaults.borderColor = theme.grid;
```

- Bar: satu warna aksen, radius 6, lebar maksimum 28px, tanpa shadow.
- Doughnut: `cutout: '72%'`, tanpa border putih tebal.
- Line: 2px, titik hanya saat hover, `tension: 0.25`.
- Animasi 200 ms; `prefers-reduced-motion` → `animation: false`.
- Grid sumbu Y tipis, sumbu X tanpa garis.
- Legend hanya kalau > 1 dataset; posisi bawah, kotak 8px.

## 7. Aksesibilitas

- Kontras teks minimal 4.5:1; `--muted` di atas `--bg-base` ≈ 7:1.
- Fokus keyboard terlihat di semua elemen interaktif (`--ring`), urutan tab mengikuti layout.
- Target sentuh ≥ 40px di mobile.
- `prefers-reduced-motion: reduce` → matikan transisi & animasi chart.
- Status tidak hanya warna: badge selalu bertulisan MATCH/UNKNOWN.
- Form punya `<label>` nyata; error dihubungkan `aria-describedby`.
- Tabel punya `<caption class="sr-only">` dan header `<th scope="col">`.

## 8. Larangan (ringkas)

- Gradient ungu/pink, gradient text, glow berlebihan.
- Emoji sebagai ikon; ikon dari CDN; font eksternal.
- Hero besar + copy marketing di dashboard internal.
- Glass di dalam glass bertumpuk lebih dari 2 level.
- Animasi masuk-muncul per elemen, parallax, blur pada tabel panjang.
- Angka palsu/placeholder ("99.9% accuracy ✨") — semua data dari query.

Daftar lengkap + checklist review: `.agents/skills/anti-ai-slop-design/SKILL.md`.

## 9. Tailwind (resep kelas)

Build: sumber di `web/` (Vite + Tailwind), hasil ke `internal/dashboard/dist/` lalu di-`go:embed`. Tidak ada CDN dan tidak ada file CSS manual di `dist/`.

| Komponen | Kelas |
|---|---|
| Panel | `rounded-[18px] border border-white/15 bg-white/[.06] backdrop-blur-xl shadow-[0_18px_40px_rgba(0,0,0,.35)]` |
| Sidebar item aktif | `bg-white/10 border-l-2 border-[#6fe3c1] text-[#e8eef6]` |
| Tabel wadah | `rounded-[14px] border border-white/12 bg-white/[.03]` |
| Badge MATCH | `rounded-full border border-[#6fe3c1]/35 bg-[#6fe3c1]/12 px-2.5 py-0.5 text-xs font-semibold text-[#6fe3c1]` |
| Tombol primary | `h-10 rounded-[10px] bg-[#6fe3c1] px-4 text-sm font-semibold text-[#062a22] hover:bg-[#5fd6b4]` |
| Input | `h-10 rounded-[10px] border border-white/15 bg-black/25 px-3 text-sm` |

## 9b. Halaman login

Mengikuti referensi merah glassmorphism:

- Latar merah crimson dengan plume "feather" (SVG prosedural `login-wisps.svg`, di-embed).
- Split 2 kolom: hero kiri (headline 3 baris, "stays" bold) + card glass kanan.
- Card: blur 26px, border putih 20%, radius 16px; input putih (radius 8px, tinggi 46px), label 13px, tombol gradien merah `#d64545 → #b21f1f` + panah.
- Font **Poppins** self-hosted (`web/public/fonts`, woff2 300/400/600/700); tidak ada CDN.
- "Forgot Password!" dan "Sign Up" membuka info nyata via `/login?help=password|account` (bukan link mati).
- Mobile (<1024px): satu kolom, hero di atas card.

## 10. Review sebelum selesai

1. Screenshot 1280px dan 390px — tidak ada teks terpotong, sidebar tidak menutupi konten.
2. Keyboard-only: login → dashboard → dataset → detail → playground → setting.
3. Cek kontras (DevTools) untuk teks muted dan badge.
4. Pastikan tidak ada aset eksternal di Network tab (Chart.js, CSS, font semua lokal).
5. `prefers-reduced-motion` aktif → tidak ada animasi.
