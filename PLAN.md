# PLAN — decline review, Playground Stream (WebRTC + ffmpeg), menu Evaluate

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- **Training review** (UNKNOWN) hanya punya dua jalur: `Assign` (dropdown + Save) atau `New` (nama + Save). Belum ada cara cepat membuang kandidat yang memang bukan siapa-siapa.
- Backend sudah punya `decision=reject` yang **menghapus baris review + file foto**, jadi "Decline" tidak butuh skema/handler baru.
- **Playground** hanya mendukung unggah satu foto. Belum ada mode realtime dari kamera.
- Kamera di browser butuh `getUserMedia`; mode **Stream** memakai **WebRTC** (`RTCPeerConnection`): browser mengirim track video, server Go menerima via `github.com/pion/webrtc/v4`, frame didekode dengan **ffmpeg**, hasil dikirim balik lewat **data channel**. Overlay box/nama digambar di `<canvas>` 2D di atas `<video>` (bukan WebGL).
- **Evaluasi person** belum ada. Embedding per person sudah ada di tabel `vectors`; jarak dihitung di SQL (`vec_l2`) tanpa tabel baru.
- **Resolusi/FPS/batas wajah streaming** belum punya sumber konfigurasi tunggal; diatur di tabel `settings` agar dashboard dan endpoint stream memakai nilai sama tanpa rebuild.
- **AGENTS.md**: pertanyaan terbuka baru diwajibkan bernomor, tetapi **usul + alasan** hilang dari format, padahal itu bagian paling berguna.

## 2. Tujuan
1. **Decline** di kartu review Training: tombol di sebelah `Save` yang menghapus kandidat + file foto tanpa menambah vektor.
2. **Playground tabs**: `Identify` (perilaku sekarang) dan `Stream` (WebRTC realtime, overlay box + nama saja).
3. **Resolusi, FPS, dan batas wajah stream** dari Settings: dropdown resolusi (`320x240`, `640x480`, `1280x720`; default `640x480`), input fps (default `5`, 1–30), input **max wajah per frame** (default `3`, 1–20). Dipakai Playground Stream **dan** endpoint stream. Env `MAX_CONCURRENT_IDENTIFY` **bukan** pengatur jumlah wajah.
4. **Tanpa kamera** → pesan "camera unavailable", tanpa fallback unggah per frame.
5. **Menu Evaluate** (`/evaluate`): halaman murni FE (tanpa tabel), tombol **Add person** → dropdown → kartu penuh: foto person kiri, **line chart** kanan.
   - Intra-person saja: vektor person dibandingkan dengan vektor person yang sama (pasangan unik), **pasangan distance 0 diabaikan**.
   - Garis putus-putus merah = `match_threshold` dari settings.
6. **State Evaluate hanya di memori halaman** (bukan sessionStorage/localStorage): pindah halaman via htmx = hilang, seperti state komponen React.
7. **AGENTS.md**: pertanyaan terbuka wajib bernomor **dan wajib menyertakan usul + alasan**; `new_plan.sh` mengikuti format itu.
8. **Decoder video memakai ffmpeg** (keputusan tetap, bukan fase sementara): stream WebRTC/CCTV didekode ffmpeg, karena ke depan sumbernya juga **CCTV (RTSP)**.
9. **WebRTC tidak masuk E2E**: pipeline kamera diuji manual; E2E hanya UI (tab Stream, tombol disabled tanpa kamera, validasi settings, auth endpoint offer).
10. **Tanpa ringkasan sesi** di UI Stream: cukup render box + nama pada livestream.

## 3. Perubahan (rencana teknis)

### 3.1 Decline di review Training
- `views/app/training.html`: pada kedua panel (Assign/New) tambah form `decision=reject` dengan tombol **Decline** (gaya `danger`) sejajar di kanan `Save`.
- Handler `decideReview` tidak berubah (`reject` sudah didukung).
- Toast sukses: "Candidate declined".
- Test: `TestTrainingReviewDecline` — review + file hilang, jumlah vektor person tidak berubah.

### 3.2 Settings stream
- Key baru di `settings`:
  | key | default | validasi |
  |---|---|---|
  | `stream_resolution` | `640x480` | hanya `320x240`, `640x480`, `1280x720` |
  | `stream_fps` | `5` | 1–30 |
  | `stream_max_faces` | `3` | 1–20 |
- `views/app/setting.html`: dropdown resolusi + input fps + input max wajah per frame.
- `saveSetting` memvalidasi ketiganya (selain threshold/rate limit/retensi yang sudah ada).
- `GET /api/v1/stream/config` (API key) + variabel template `StreamConfig` di Playground: `{width,height,fps,max_faces}`.

### 3.3 Backend stream (`internal/api/stream.go`, pion/webrtc v4 + ffmpeg)
- `POST /ws/stream/offer`: body JSON SDP offer (`{sdp,type}`).
  - Auth: sesi dashboard **atau** header `X-API-Key` (bukan query string, agar tidak tercatat di log akses).
  - Server membuat `RTCPeerConnection` + data channel `results`, menerima track video (recvonly).
- **Decode ffmpeg**: RTP dari pion diumpankan ke proses ffmpeg (stdin → `image2pipe`/`rawvideo` → stdout) untuk menghasilkan frame siap deteksi.
  - `ffmpeg` wajib tersedia; Dockerfile menambah paket `ffmpeg`, host dev `brew install ffmpeg`.
  - Bila biner tidak ada: endpoint membalas error jelas, tab Stream menampilkan pesan (bukan crash).
- Sampling frame mengikuti `stream_fps`; wajah per frame dibatasi `stream_max_faces` (default 3).
- Hasil per sampel ke data channel: `{"w":..,"h":..,"faces":[{"box":{x,y,w,h},"match":"..","distance":0.31,"status":"MATCH"}]}`.
- Idle 30 detik; `identify_logs` tetap **1 baris per sesi** (`source='stream'`).
- Ekstensi masa depan (tidak dikerjakan di fase ini): ingest RTSP langsung (`ffmpeg -i rtsp://…`) dengan kontrak hasil sama.

### 3.4 Playground: tab Identify | Stream
- `views/app/playground.html`: tab `Identify` (default) dan `Stream`.
- `web/src/stream.js`: `Start camera`/`Stop`, `getUserMedia` memakai `StreamConfig`, `RTCPeerConnection`, data channel `results`.
- Render `<video>` lokal + `<canvas>` 2D overlay (box/nama), diskalakan dari `w/h` respons.
- Warna overlay: hijau = MATCH (nama + distance), kuning = UNKNOWN. **Tanpa ringkasan sesi.**
- Tanpa kamera/izin → pesan "camera unavailable", tombol disabled.

### 3.5 Menu Evaluate
**Backend** — `GET /api/v1/person/{id}/distances`:

```sql
SELECT a.id, b.id, vec_l2(a.embedding, b.embedding) AS distance
FROM vectors a
JOIN vectors b ON a.person_id = b.person_id AND a.id < b.id
WHERE a.person_id = ?
  AND vec_l2(a.embedding, b.embedding) > 0;
```

Respons: `{"person_id":"…","threshold":0.45,"pairs":[{"a":"…","b":"…","distance":0.31}]}`.

**Frontend** (`/evaluate`, `views/app/evaluate.html`, `web/src/evaluate.js`)
- Tanpa tabel, tanpa persistensi: `let cards = []` di modul; pindah halaman = reset.
- `Add person` → dropdown (hanya person yang belum dipilih) → `Add`.
- Kartu: foto person kiri, `<canvas>` Chart.js line kanan (label `1..N`, distance), garis merah putus-putus `borderDash:[6,4]` pada `threshold`, ringkasan `min/max/mean` + jumlah pasangan, tombol `Remove`.
- Sidebar: `Evaluate` di grup MAIN setelah `Playground`; breadcrumb `Dashboard / Evaluate`.

### 3.6 AGENTS.md + template
- Bagian `## 6. Pertanyaan terbuka`: wajib bernomor **dan** setiap item menyertakan `Usul: **…** — <alasan singkat>; alasan: <alasan teknis/produk>`.
- `new_plan.sh` menghasilkan placeholder sesuai format itu.

```mermaid
flowchart TD
    F1["F1 — AGENTS.md + template"] --> F2["F2 — Decline review"]
    F1 --> F3["F3 — Settings stream + backend WebRTC/ffmpeg"]
    F3 --> F4["F4 — Playground tab Identify/Stream"]
    F3 --> F5["F5 — Menu Evaluate + line chart"]
    F2 --> F6["F6 — Test Go + E2E UI + screenshot"]
    F4 --> F6
    F5 --> F6
    F6 --> F7["F7 — Arsip PLAN + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6,F7 todo
```

## 4. Fase
- [ ] F1 — AGENTS.md: pertanyaan terbuka bernomor + wajib usul/alasan; `new_plan.sh` mengikuti
- [ ] F2 — Decline di kartu review Training + toast + `TestTrainingReviewDecline`
- [ ] F3 — Settings `stream_resolution`/`stream_fps`/`stream_max_faces` + `GET /api/v1/stream/config`; `POST /ws/stream/offer` (pion + ffmpeg, sampel fps, data channel, log per sesi) + `GET /api/v1/person/{id}/distances`; image Docker dapat `ffmpeg`
- [ ] F4 — Playground tab Identify/Stream: getUserMedia + WebRTC, overlay canvas 2D, start/stop, pesan "camera unavailable"
- [ ] F5 — Menu Evaluate: sidebar + route + kartu foto & line chart (threshold merah putus-putus), state memori halaman
- [ ] F6 — Test: `TestTrainingReviewDecline`, `TestPersonDistances` (abaikan distance 0), `TestStreamConfig` (validasi + endpoint), `TestStreamOfferAuth` (session vs API key), `TestFFmpegMissing` (pesan error); E2E **tanpa WebRTC**; screenshot 1280px Playground & Evaluate
- [ ] F7 — Verifikasi penuh (`make test`, `./test.sh` 9/9, `make e2e`, `make build`), arsip PLAN, commit

## 5. Risiko
1. **WebRTC tidak diuji E2E** (keputusan #9): pipeline kamera diuji manual; regresi pipeline bisa lolos CI.
2. **Beban CPU stream**: fps settings (default 5) × `stream_max_faces` (default 3) = 15 descriptor/detik. Menaikkan max wajah menaikkan beban linear.
3. **API key untuk stream**: lewat header `X-API-Key` pada `POST /ws/stream/offer` (bukan query string).
4. **`identify_logs` dari stream**: ditulis 1 baris per sesi; tanpa agregasi akan membanjiri DB.
5. **Evaluate**: person dengan 1 vektor tidak punya pasangan → chart kosong (pesan jelas); pasangan distance 0 dibuang.
6. **Threshold di chart**: diambil saat request; bila diubah di Setting, chart perlu direfresh manual.
7. **ffmpeg adalah dependency biner baru**: harus ada di image Docker dan host dev, menambah ukuran image. Bila hilang, fitur Stream gagal dengan pesan jelas. Ini keputusan #8 (siap CCTV), bukan workaround.
8. **State Evaluate hilang saat pindah halaman** — perilaku yang diminta; jangan diganti localStorage tanpa persetujuan.
9. **Template PLAN berubah format** hanya untuk PLAN baru; entri lama WALKTHROUGHS tidak diedit manual.

## 6. Pertanyaan terbuka
Tidak ada; semua pertanyaan sudah dijawab dan keputusannya tercatat di Tujuan (§2) serta bagian teknis.

## 7. Perubahan WALKTHROUGHS
- [PLAN — Tab Assign/New di kartu review Training] ganti "tab Assign/New dengan tombol Save" → "tab Assign/New dengan tombol Save dan Decline (menghapus kandidat + foto)"
- [PLAN — htmx via Vite, banner startup, CI release satu runner, ERD jujur] tambahkan "Playground punya tab Identify/Stream (WebRTC + ffmpeg via POST /ws/stream/offer) dan menu Evaluate untuk evaluasi intra-person"
- [PLAN — htmx via Vite, banner startup, CI release satu runner, ERD jujur] ganti "batas wajah dari env MAX_CONCURRENT_IDENTIFY" → "batas wajah per frame dari settings `stream_max_faces` (default 3)"
