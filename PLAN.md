# PLAN — Perbaiki Stream Playground: data channel, toggle tombol, dan log sesi

Dokumen kerja (draft diskusi). Keadaan repo sekarang ada di `WALKTHROUGHS.md` (snapshot point 1-7).

## 1. Konteks

### 1.1 Gejala
- Kamera tampil, "stream aktif", WS `/ws/stream` hidup 12–30 detik, **tidak ada box/nama** di canvas.
- Log server bersih (tidak ada error ffmpeg) tetapi **tidak ada satu pun log tentang stream** (kapan mulai, frame masuk, wajah terdeteksi, berapa yang dikirim).
- Tombol **Start camera** dan **Stop** tampil bersamaan; setelah stream aktif keduanya masih terlihat.

### 1.2 Penyebab yang sudah diverifikasi (bukan dugaan)

**A. Data channel dobel → hasil tidak pernah sampai ke klien (bug utama).**
- `web/src/stream.js:129` → klien memanggil `pc.createDataChannel("results")`.
- `internal/api/stream.go:146` → server juga memanggil `peer.CreateDataChannel("results", nil)`.
- Di WebRTC, dua sisi yang sama-sama membuat channel dengan label sama menghasilkan **dua SCTP stream berbeda**, bukan satu channel. Server mengirim di channel buatannya; klien mendengarkan di channel buatannya → `dc.onmessage` tidak pernah terpanggil.
- Konsekuensi logis yang cocok dengan gejala: `dc.OnOpen` di server tidak pernah jalan, jadi `pending`/`results` tidak terkirim, canvas tetap kosong walau deteksi berhasil.

**B. Canvas tidak digambar saat tidak ada hasil.**
- `drawOverlay()` dipanggil tiap `requestAnimationFrame`, tetapi ukuran canvas hanya dihitung saat ada payload; sebelum payload pertama, `canvas.width/height` tetap 0 → area overlay tidak terlihat sama sekali.

**C. Tombol tidak punya state.**
- Template `playground.html` merender Start dan Stop sekaligus (Stop `disabled`), lalu `stream.js` hanya mengubah `disabled`. Keduanya tetap terlihat.

**D. Tidak ada observability.**
- `stream.go` hanya mencatat error ffmpeg ke stderr-nya. Tidak ada log: sesi mulai, codec, jumlah frame, jumlah wajah, frame terkirim, sesi selesai. Saat gagal, tidak ada jejak untuk didiagnosis.

## 2. Tujuan

1. **Satu data channel saja**: server yang membuat channel `results`; klien **wajib** memakai `pc.ondatachannel` (tidak boleh `createDataChannel`). Hasil deteksi sampai ke klien dan box tergambar.
2. **Tombol mengikuti state**: sebelum stream → hanya **Start camera**; saat aktif → hanya **Stop**; setelah stop → Start lagi. Status teks tetap ada (`meminta izin`, `stream aktif`, `kamera tidak tersedia`).
3. **Canvas selalu siap**: ukuran canvas disamakan dengan video sejak video punya dimensi (tanpa menunggu payload), dan overlay digambar walau `faces` kosong.
4. **Log sesi stream yang informatif** (prefix `stream:`), minimal:
   - `stream: sesi mulai id=<uuid> codec=video/VP8 auth=session|key`
   - `stream: ffmpeg siap (WxH @ Nfps, maks M wajah)`
   - `stream: frame #N wajah=K kirim=ya|tidak` (throttle agar tidak spam; log tiap deteksi atau tiap 5 detik)
   - `stream: review dibuat person=<nama|UNKNOWN> distance=<x>`
   - `stream: sesi selesai id=… durasi=…s frame=… packet=… wajah=…`
   - `stream: error …` untuk codec tak didukung, ffmpeg hilang, sesi dobel
5. **Tidak mengubah** perilaku lain: settings `stream_*`, throttle review per person, log `identify_logs` 1 baris/sesi, auth WS.
6. **Regresi terjaga**: `TestIVFWriter*`, `TestStream*`, E2E tetap hijau; tambah test untuk aturan "klien tidak boleh membuat channel" (unit) dan assert canvas sizing (E2E).

## 3. Perubahan (rencana teknis)

### 3.1 Klien (`web/src/stream.js`)
- Hapus `pc.createDataChannel("results")`. Ganti dengan:
  ```js
  pc.ondatachannel = (ev) => {
    const dc = ev.channel;
    dc.onmessage = (msg) => { lastPayload = JSON.parse(msg.data); ... };
  };
  ```
- Tombol: tambah helper `setButtons(mode)` dengan tiga mode `idle` | `starting` | `live`:
  | mode | Start | Stop |
  |---|---|---|
  | idle | tampil, enabled | sembunyi |
  | starting | sembunyi | tampil, disabled |
  | live | sembunyi | tampil, enabled |
  Pakai atribut `hidden` (bukan hanya `disabled`) supaya benar-benar tidak tampil.
- Canvas: `syncCanvasSize()` dipanggil pada `loadedmetadata`/`resize`, menyetel `canvas.width = round(videoWidth*ratio)`, `height = …`; `drawOverlay()` dipanggil dengan payload `null` → hanya `clearRect` (kotak lama hilang saat wajah hilang).
- Saat `ws.onclose`/`stop`: kembali ke `idle`, `lastPayload = null`, canvas dibersihkan.

### 3.2 Server (`internal/api/stream.go`)
- Pastikan hanya server yang membuat channel (sudah) + tambah komentar mengapa; **jangan** menerima channel buatan klien.
- Tambah penghitung sesi: `packets`, `frames`, `faces`, `startedAt`; log ringkas pada:
  - sesi mulai (setelah codec diketahui): `id`, `codec`, `auth`, `fps`, `resolusi`, `maks wajah`
  - ffmpeg siap (sekali)
  - deteksi: log per event (bukan per frame) — `frame=… wajah=… kirim=…`; kalau tidak ada wajah, log tiap 5 detik sekali agar tidak spam
  - review dibuat: nama/UNKNOWN + distance
  - sesi selesai: durasi, total packet/frame/wajah, alasan (`idle`, `client close`, `error`)
- `dc.OnOpen` → log `stream: data channel terbuka`; `dc.OnClose` → log.
- Naikkan `WriteBufferSize`/`ReadBufferSize` tetap 1024 (tidak berubah).

### 3.3 Template (`web/public/templates/views/app/playground.html`)
- Start: `<button class="primary" data-stream-start>` (tanpa `hidden`).
- Stop: `<button class="btn-ghost" data-stream-stop hidden>`.
- Tambah `<p class="muted small" data-stream-hint hidden>…</p>` untuk pesan kamera tidak tersedia (opsional, pakai `[data-stream-status]` yang sudah ada).

### 3.4 CSS (`web/src/app.css`)
- `.stream-stage[data-live="true"] canvas` tetap `position:absolute`; tambahkan `canvas { display:block; }` dan pastikan saat `hidden` video tidak menyisakan ruang.
- `.stream-actions [hidden] { display: none !important; }` agar `hidden` menang atas `display:flex` parent.

### 3.5 Test
- Go: `TestStreamDataChannelServerOwned` — pastikan server membuat channel `results` (assert lewat helper internal) dan tidak ada jalur yang menerima channel klien. (Bila tidak bisa diuji tanpa peer nyata, cukup assert konstanta `streamDataChannelLabel` dipakai di satu tempat.)
- E2E: sebelum start → `[data-stream-stop]` `hidden`; setelah start (kamera fake: izin ditolak) → Start muncul lagi dan status berisi `camera unavailable`.
- E2E: canvas punya `width>0` setelah video tampil (pakai fake camera).

### 3.6 Log contoh yang diharapkan
```
stream: sesi mulai id=01a2… codec=video/VP8 auth=session fps=5 res=640x480 max_faces=3
stream: ffmpeg siap
stream: data channel terbuka
stream: frame #1 wajah=1 kirim=ya → UNKNOWN d=0.612
stream: review dibuat person=UNKNOWN distance=0.612
stream: frame #30 wajah=0 (tidak ada wajah 5s terakhir)
stream: sesi selesai id=01a2… durasi=31.2s packet=352 frame=64 wajah=17 alasan=client close
```

```mermaid
flowchart TD
    F1["F1 — Klien: ondatachannel + tombol state + canvas sizing"] --> F2["F2 — Server: log sesi stream lengkap"]
    F2 --> F3["F3 — Template/CSS: Stop hidden, hidden menang"]
    F3 --> F4["F4 — Test: Go + E2E (tombol, canvas, log)"]
    F4 --> F5["F5 — Verifikasi manual kamera + revisi snapshot + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5 todo
```

## 4. Fase
- [ ] F1 — `web/src/stream.js`: `pc.ondatachannel` (hapus `createDataChannel`), `setButtons(idle|starting|live)`, `syncCanvasSize` + clear overlay saat tanpa payload
- [ ] F2 — `internal/api/stream.go`: log sesi mulai/codec/ffmpeg siap/data channel/deteksi/review/selesai + alasan berhenti
- [ ] F3 — `playground.html` + `app.css`: Stop `hidden` sejak awal, aturan `[hidden]{display:none!important}`
- [ ] F4 — Test: E2E tombol + canvas; Go: label channel satu sumber (`streamDataChannelLabel`)
- [ ] F5 — Verifikasi: `make test`, `./test.sh` 9/9, `make e2e`, uji manual stream (box UNKNOWN muncul), revisi `WALKTHROUGHS.md`, commit

## 5. Risiko
1. **`ondatachannel` hanya terpicu setelah peer connection menerima channel** — kalau klien mendaftarkannya setelah `setRemoteDescription`, event bisa terlewat. Mitigasi: pasang handler **sebelum** `createOffer`.
2. **Log per deteksi bisa membanjiri** pada fps tinggi. Mitigasi: log hanya saat wajah terdeteksi, dan ringkasan tiap 5 detik bila kosong.
3. **Canvas ukuran 0** bila video belum punya metadata (autoplay ditolak). Mitigasi: `syncCanvasSize()` dipanggil di `loadedmetadata` + `resize`, dan `drawOverlay` tidak error saat lebar 0.
4. **Perubahan hanya di klien** tidak akan menolong kalau browser menolak codec; log baru di F2 yang akan menunjukkannya (codec + jumlah packet).
5. **Regresi E2E**: test lama mengandalkan tombol Start terlihat setelah start gagal; perlu disesuaikan agar tidak rapuh.

## 6. Pertanyaan terbuka
1. Log deteksi: tiap frame yang ada wajahnya, atau tiap 5 detik sekali? Usul: **tiap frame yang ada wajah + ringkasan 5 detik saat kosong** — alasan: terlihat langsung di terminal tanpa membanjiri log saat kamera sepi.
2. Setelah Stop, apakah status teks dikosongkan atau menampilkan "stream dihentikan"? Usul: **"stream dihentikan"** — alasan: memberi konfirmasi aksi, bukan kembali ke keadaan awal yang ambigu.
3. Tombol Stop saat `starting` (belum dapat kamera): enabled untuk membatalkan, atau disabled sampai live? Usul: **enabled** — alasan: pengguna harus bisa membatalkan permintaan izin kamera yang menggantung.
