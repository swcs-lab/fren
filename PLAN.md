# PLAN — Playground Stream (WebRTC + ffmpeg), Settings stream, menu Evaluate

Dokumen kerja (draft diskusi). Keadaan repo sekarang ada di `WALKTHROUGHS.md` (snapshot point 1-7); baca dulu sebelum menyusun rencana baru.

## 1. Konteks

### 1.1 Kenapa rencana ini hilang (alasan, dengan bukti)

Rencana "Stream WebRTC + ffmpeg + menu Evaluate" **pernah ditulis** dan **tersimpan di git**, tapi isinya tidak pernah dieksekusi dan tidak pernah masuk `WALKTHROUGHS.md`. Rantainya:

| Commit | Isi | Akibat |
|---|---|---|
| `ad1c864` | `docs(plan): draf decline review, Playground Stream, menu Evaluate` — PLAN 129 baris berisi WebRTC/ffmpeg/Evaluate | rencana tersimpan **di git saja**, belum dikerjakan |
| `d7a1f2e` → `f55f50a` | eksperimen "WALKTHROUGHS satu entri" lalu di-revert | PLAN masih utuh |
| `bbf3610` | PLAN ditimpa dengan rencana lain (WALKTHROUGHS snapshot), lalu `archive_plan.sh` me-reset PLAN ke 3 baris | **PLAN lama hilang dari working tree** (diff: 131 → 3 baris) |

Penyebabnya, bukan satu bug teknis:

1. **`PLAN.md` dirancang sebagai "draft diskusi aktif", bukan backlog.** Saat topik berganti, isinya diganti. Tidak ada aturan yang mewajibkan memindahkan butir **belum selesai** ke tempat lain lebih dulu.
2. **`archive_plan.sh` hanya memvalidasi `- [ ]` lalu me-reset.** Waktu PLAN diganti manual (ditulis ulang), tidak ada yang menghadang: script tidak pernah melihat PLAN lama, jadi guard `- [ ]` tidak terpicu.
3. **`WALKTHROUGHS.md` adalah snapshot keadaan, bukan daftar pekerjaan tertunda.** Revisi snapshot hanya mencatat apa yang **sudah** ada di kode. Rencana yang belum dieksekusi memang tidak punya tempat di sana — dan aturan R1–R5 melarang menyalin `PLAN.md` mentah.
4. **Tidak ada pemeriksaan silang** antara "commit PLAN yang berisi fase belum selesai" dan "PLAN sekarang". Semua hijau karena verifikasi hanya menguji kode.

Kesimpulan jujur: rencananya hilang karena **proses**, bukan karena kode. Yang bisa memulihkan hanyalah git (`git show ad1c864:PLAN.md`) — dan itu yang dipakai untuk menulis ulang dokumen ini.

### 1.2 Keadaan kode saat ini (diverifikasi)

- **Training review** sudah punya tombol buang: `decision=reject` ("Tidak") di panel MATCH, `assign`/`promote` di panel UNKNOWN (`web/public/templates/views/app/training.html`). Jadi butir "Decline" **sudah selesai**.
- **Input foto** sudah punya tab **File / Kamera** dengan `getUserMedia` (`web/src/photo-input.js`), dipakai di `/dataset/new`, `/dataset/{id}/new-vector`, `/playground`. Butir "tab Kamera" **sudah selesai**.
- **Playground** hanya unggah satu foto (`POST /playground`); belum ada mode realtime.
- **Tidak ada** `pion/webrtc` di `go.mod`, tidak ada `internal/api/stream.go`, tidak ada route `/ws/stream`, tidak ada ffmpeg di kode/Dockerfile, tidak ada `stream_*` di `settings`, tidak ada `/evaluate` maupun endpoint `/person/{id}/distances`.

Artinya dari 10 tujuan rencana lama: **2 selesai, 1 tidak relevan (AGENTS.md sudah berubah), 7 belum dikerjakan.**

## 2. Tujuan

1. **Playground tab `Identify` | `Stream`**: `Identify` = perilaku sekarang (unggah foto), `Stream` = realtime dari kamera.
2. **Transport WebRTC** (`github.com/pion/webrtc/v4`): browser mengirim track video, server menerima; hasil deteksi dikirim balik lewat **data channel** `results`.
3. **Decode dengan ffmpeg** (keputusan tetap, bukan fase sementara): RTP → ffmpeg (`rawvideo`/`image2pipe`) → frame siap deteksi. Alasan: sumber berikutnya **CCTV (RTSP)** memakai jalur decode yang sama.
4. **Settings stream** di tabel `settings`: `stream_resolution` (`320x240`/`640x480`/`1280x720`, default `640x480`), `stream_fps` (1–30, default `5`), `stream_max_faces` (1–**20** maks, default `3`). **Hanya settings** yang membatasi — tidak ada cap keras terpisah di kode, batas 20 ditegakkan lewat validasi settings. Dipakai Playground Stream **dan** endpoint stream. `MAX_CONCURRENT_IDENTIFY` **bukan** pengatur jumlah wajah.
5. **Endpoint signaling berupa WebSocket**: `GET /ws/stream` (upgrade). Satu koneksi WS dipakai untuk **seluruh** signaling WebRTC: klien kirim `{"type":"offer","sdp":{...}}`, server balas `{"type":"answer","sdp":{...}}`, lalu ICE candidate dua arah (`{"type":"ice","candidate":{...}}`). Tidak ada HTTP POST untuk SDP — signaling memang butuh bolak-balik (offer → answer → trickle ICE), jadi WS adalah pilihan yang benar.
   - Auth: sesi dashboard **atau** header `X-API-Key` (WS tidak bisa kirim header dari browser, jadi dashboard pakai cookie; klien API key memakai header saat handshake). **Bukan** query string.
   - Config: `GET /api/v1/stream/config` (API key atau sesi) → `{width,height,fps,max_faces}`.
5a. **Satu sesi stream per identitas** (sesi dashboard atau API key): permintaan kedua saat sesi masih aktif → `409` dengan pesan jelas. Mencegah proses ffmpeg menumpuk.
6. **Overlay box + nama** digambar di `<canvas>` 2D di atas `<video>`. Hijau = MATCH (nama + distance), kuning = UNKNOWN. **Tanpa ringkasan sesi.**
7. **Tanpa kamera / izin ditolak** → pesan "camera unavailable", tombol disabled, **tanpa** fallback unggah per frame. ffmpeg tidak ada → pesan jelas, tab Stream tidak crash.
7a. **Kandidat review dari stream** memakai throttle **per person** yang sudah ada (`persons.last_insert_review_at`, `review_min_gap_seconds` default 60 detik) — **bukan** throttle per sesi. Konsekuensi yang harus dipahami: pada frame pertama, **setiap person** yang belum punya review dalam 60 detik terakhir mendapat satu review (3 wajah berbeda = 3 baris). Setelah 60 detik, person yang sama boleh masuk lagi; di antaranya tidak ada insert. Tidak ada kode throttle baru — cukup pakai `captureReviews` / `TryCreateReview`.
7b. **Log per sesi stream**: satu baris `identify_logs` dengan `status` = status **wajah pertama** yang terdeteksi (MATCH/UNKNOWN, tanpa nilai baru) dan `source='stream'`. Kontrak kolom `status` tidak berubah.
8. **Menu Evaluate** (`/evaluate`): halaman murni FE (tanpa tabel). `Add person` → dropdown → kartu: foto person kiri, **line chart** kanan. Intra-person saja (pasangan unik, **pasangan distance 0 diabaikan**), garis putus-putus merah = `match_threshold`.
9. **Endpoint** `GET /api/v1/person/{id}/distances` menghitung jarak di SQL (`vec_l2`), **tanpa tabel baru**.
10. **State Evaluate hanya di memori halaman** (bukan localStorage/sessionStorage): pindah halaman via htmx = hilang.
11. **WebRTC tidak masuk E2E** (pipeline kamera diuji manual); E2E hanya UI: tab Stream ada, tombol disabled tanpa kamera, validasi settings, auth endpoint offer.
12. **Cegah terulang**: butir PLAN yang belum selesai wajib dicatat sebelum PLAN diganti (lihat §3.6).

## 3. Perubahan (rencana teknis)

### 3.1 Settings stream
- Key baru di tabel `settings` (**bukan perubahan skema**: tabel key/value, hanya baris baru):

  | key | default | validasi |
  |---|---|---|
  | `stream_resolution` | `640x480` | hanya `320x240`, `640x480`, `1280x720` |
  | `stream_fps` | `5` | 1–30 |
  | `stream_max_faces` | `3` | 1–20 (**batas keras 20 hanya di sini**, tidak ada cap kedua di kode) |

- `web/public/templates/views/app/setting.html`: dropdown resolusi + input fps + input max wajah.
- `saveSetting` memvalidasi ketiganya bersama threshold/rate limit/retensi yang sudah ada (gagal → `?error=stream`).
- `GET /api/v1/stream/config` → `{width,height,fps,max_faces}` untuk klien Playground. **Dianotasi swaggo** (ringkasan, 200/401).
- **Swagger**: hanya `GET /api/v1/stream/config` yang masuk. `GET /ws/stream` tidak (bukan HTTP JSON) dan `GET /api/v1/person/{id}/distances` tidak (sesi dashboard) — konsisten dengan aturan "endpoint dashboard tidak didokumentasikan".

### 3.2 Backend stream (`internal/api/stream.go`)
- `GET /ws/stream` (WebSocket, upgrade dari HTTP): satu koneksi untuk signaling + status. Pesan:
  | Arah | Bentuk | Isi |
  |---|---|---|
  | klien → server | `{"type":"offer","sdp":{...}}` | SDP offer (server membuat `RTCPeerConnection` + data channel `results` + transceiver video recvonly) |
  | server → klien | `{"type":"answer","sdp":{...}}` | SDP answer |
  | dua arah | `{"type":"ice","candidate":{...}}` | trickle ICE |
  | server → klien | `{"type":"error","message":"..."}` | ffmpeg tidak ada, codec tidak didukung, sesi sudah aktif |
  | server → klien | `{"type":"ready"}` | pipeline ffmpeg siap menerima frame |
  - Deteksi dikirim lewat **data channel `results`** (bukan WS), agar sinkron dengan track video.
- Auth saat handshake: `requireSession` **atau** `requireAPIKey` (header), bukan query string.
- **Pipeline decode** (keputusan tetap): RTP → `pion.SampleBuilder` (menyusun frame dari paket RTP) → **ffmpeg** → `rawvideo rgb24` → detektor. Tanpa port UDP tambahan; jalur yang sama bisa dipakai RTSP/CCTV nanti.
- **Per codec** (karena ffmpeg di mesin ini **tidak punya demuxer raw VP8** — sudah dicek: hanya `ivf`, `h264`, `rawvideo`, `image2pipe`):
  | Codec | Cara ke ffmpeg |
  |---|---|
  | **VP8** | bungkus jadi **IVF**: tulis header IVF 32 byte sekali (signature `DKIF`, codec `VP80`, width/height, timebase), lalu tiap frame diawali header frame 12 byte (size + timestamp) → `ffmpeg -f ivf -i - -f rawvideo -pix_fmt rgb24 -` |
  | **H264** | payload annex-B apa adanya → `ffmpeg -f h264 -i - -f rawvideo -pix_fmt rgb24 -` |
  | lain | tolak saat offer dengan pesan jelas |
- Writer IVF adalah ~40 baris Go di `internal/api/stream.go` (tanpa dependency baru) dan wajib punya unit test kecil (header valid, ukuran frame, timestamp naik).
- Sampling mengikuti `stream_fps`; wajah per frame dibatasi `stream_max_faces`.
- **Sesi unik**: satu peer per identitas (sesi/key); koneksi WS kedua saat sesi aktif → pesan WS `{"type":"error","message":"stream session already active"}` lalu ditutup (`close 1008`); sesi lama ditutup saat koneksi putus/idle.
- Hasil per sampel ke data channel: `{"w":..,"h":..,"faces":[{"box":{x,y,w,h},"match":"..","distance":0.31,"status":"MATCH"}]}`.
- Idle 30 detik → tutup peer; `identify_logs` **1 baris per sesi** dengan `status` wajah pertama + `source='stream'`.
- Kandidat review dari frame stream memakai `captureReviews` yang sudah ada → otomatis menghormati `review_min_gap_seconds` **per person** (dan throttle global untuk UNKNOWN). Tidak ada jalur review baru, tidak ada state throttle tambahan per sesi.
- Konsekuensi yang diterima: satu frame dengan beberapa person yang masing-masing lolos throttle akan menghasilkan beberapa baris `identify_reviews` sekaligus. Yang dijaga adalah "tiap person maksimal 1 review per 60 detik", bukan "1 review per sesi per menit".
- **Catatan implementasi penting**: `normalizedJPEGs()` yang sekarang menerima **satu** JPEG untuk semua wajah. Frame stream perlu di-encode **satu JPEG per frame** (`image/jpeg` quality 100, sama seperti `face.DecodeBytes`) lalu dipakai semua wajah pada frame itu — jangan mengubah signature `captureReviews`, cukup siapkan `[][]byte` dari frame RGB.
- **Resolusi**: `stream_resolution` hanya constraint `getUserMedia` di klien; server **tidak** men-scale. Payload `{"w","h"}` memakai dimensi frame nyata dari ffmpeg, dan overlay klien diskalakan dari nilai itu.
- ffmpeg wajib ada: `Dockerfile` menambah paket `ffmpeg`; host dev `brew install ffmpeg`. Bila biner tidak ada → error jelas di endpoint + pesan di UI.

### 3.3 Playground: tab Identify | Stream
- `web/public/templates/views/app/playground.html`: tab `Identify` (default) dan `Stream`.
- `web/src/stream.js`: `Start camera`/`Stop`, `getUserMedia` memakai `StreamConfig`, `RTCPeerConnection`, data channel `results`, render `<video>` + `<canvas>` overlay (diskalakan dari `w/h`).
- Tanpa kamera/izin → "camera unavailable", tombol disabled.

### 3.4 Menu Evaluate
**Backend** — `GET /api/v1/person/{id}/distances`, **auth: sesi dashboard saja** (bukan API key; data ini untuk evaluasi internal):

```sql
SELECT a.id, b.id, vec_l2(a.embedding, b.embedding) AS distance
FROM vectors a
JOIN vectors b ON a.person_id = b.person_id AND a.id < b.id
WHERE a.person_id = ?
  AND vec_l2(a.embedding, b.embedding) > 0;
```

Respons: `{"person_id":"…","threshold":0.45,"pairs":[{"a":"…","b":"…","distance":0.31}]}`.

**Frontend** (`/evaluate`, `views/app/evaluate.html`, `web/src/evaluate.js`):
- `let cards = []` di modul (state memori halaman).
- `Add person` → dropdown (hanya person yang belum dipilih) → `Add`.
- Kartu: foto person kiri, `<canvas>` Chart.js line kanan (label `1..N`), garis merah `borderDash:[6,4]` pada `threshold`, ringkasan `min/max/mean` + jumlah pasangan, tombol `Remove`.
- Sidebar: `Evaluate` setelah `Playground`; breadcrumb `Dashboard / Evaluate`.
- `menuDescriptions` di `internal/api/handlers.go` ditambah entri `evaluate` (agar topbar menampilkan deskripsi seperti halaman lain, bukan fallback judul).

### 3.5 Test
- `TestTrainingReviewDecline` — sudah tercakup `TestReviewThrottleAndDecisions`; tambahkan bila belum ada.
- `TestStreamConfig` (validasi + endpoint), `TestStreamSignalingAuth` (sesi vs API key), `TestFFmpegMissing` (pesan error).
- `TestPersonDistances` — abaikan pasangan `distance = 0`, person dengan 1 vektor → `pairs: []`.
- `TestIVFWriter` — header IVF valid (signature `DKIF`, codec `VP80`, width/height benar), ukuran frame & timestamp naik per frame.
- `TestStreamMaxFacesLimit` — settings menolak `stream_max_faces` > 20 dan `stream_fps` di luar 1–30.
- `TestStreamLogStatus` — log sesi memakai status wajah pertama dan `source='stream'`.
- `TestStreamReviewThrottle` — per person: wajah sama < 60 detik tidak membuat review kedua, ≥ 60 detik boleh lagi; dua person berbeda di frame yang sama sama-sama mendapat review (membuktikan tidak ada throttle per sesi).
- E2E **tanpa WebRTC**: tab Stream render, tombol disabled tanpa kamera, validasi settings, auth endpoint offer.

### 3.6 Cegah rencana hilang lagi (aturan repo)
- Sebelum `PLAN.md` diganti topik, butir yang belum selesai **wajib** dipindah dulu: jalankan `archive_plan.sh` (yang menolak bila ada `- [ ]`), atau catat di commit message + buka PLAN baru yang menyebutnya.
- Tambahan di `AGENTS.md`: satu baris larangan "mengganti isi `PLAN.md` selama masih ada `- [ ]` yang bukan bagian topik baru" + cara cek `git log -p -- PLAN.md`.

## 4. Fase

- [ ] F1 — Settings `stream_resolution`/`stream_fps`/`stream_max_faces` + `GET /api/v1/stream/config` + validasi `saveSetting` + pesan error per kode (`?error=stream|threshold|limit|password`) + anotasi swaggo untuk `/stream/config`
- [ ] F2 — `internal/api/stream.go`: WebSocket `GET /ws/stream` (pion signaling offer/answer/ICE), decode SampleBuilder+ffmpeg (VP8→IVF, H264 annex-B), sesi unik per identitas, sampling fps, `stream_max_faces` (maks 20 dari settings), data channel `results`, JPEG per frame untuk review, log 1 baris/sesi (`status` wajah pertama, `source=stream`), review via `captureReviews` (throttle **per person** 60 detik), **perbaikan `api_key_id` di `requireAPIKey`**; Dockerfile + `ffmpeg`
- [ ] F3 — Playground tab Identify/Stream (`web/src/stream.js` + init di `main.js` dan `htmx:afterSwap`), overlay canvas 2D, start/stop, pesan "camera unavailable"
- [ ] F4 — Menu Evaluate: sidebar + route + `menuDescriptions["evaluate"]` + `GET /api/v1/person/{id}/distances` + kartu foto & line chart (threshold merah putus-putus), state memori
- [ ] F5 — Test Go (`TestIVFWriter`, `TestStreamConfig`, `TestStreamSignalingAuth`, `TestFFmpegMissing`, `TestPersonDistances`, `TestStreamMaxFacesLimit`, `TestStreamLogStatus`, `TestStreamReviewThrottle`) + E2E UI tanpa WebRTC
- [ ] F6 — `AGENTS.md`: larangan mengganti PLAN saat masih ada fase belum selesai + cara verifikasi
- [ ] F7 — Verifikasi penuh (`make test`, `./test.sh` 9/9, `make e2e`, `make build`), screenshot 1280px, revisi snapshot `WALKTHROUGHS.md`, commit

```mermaid
flowchart TD
    F1["F1 — Settings stream + /stream/config"] --> F2["F2 — WS signaling + ffmpeg + audit key"]
    F2 --> F3["F3 — Playground tab Identify/Stream"]
    F1 --> F4["F4 — Menu Evaluate + /person/{id}/distances"]
    F3 --> F5["F5 — Test Go + E2E UI"]
    F4 --> F5
    F5 --> F6["F6 — AGENTS.md: larangan PLAN hilang"]
    F6 --> F7["F7 — Verifikasi + snapshot + commit"]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2,F3,F4,F5,F6,F7 todo
```

## 5. Risiko
1. **WebRTC tidak diuji E2E** (keputusan #11): regresi pipeline kamera bisa lolos CI; mitigasi = checklist manual di jawaban + test unit WS signaling (auth, pesan error, sesi ganda).
2. **Beban CPU stream**: `stream_fps` × `stream_max_faces` = descriptor/detik (default 5×3 = 15), ditambah proses ffmpeg per sesi. Batas atas keduanya lewat settings (fps ≤ 30, wajah ≤ 20) → maksimum teoretis 600 descriptor/detik kalau keduanya dipasang mentok; dokumentasikan di halaman Setting.
2b. **Review stream bisa lebih dari satu baris per frame** (karena throttle per person). Kalau antrean jadi terlalu ramai saat stream panjang, naikkan `review_min_gap_seconds` — bukan menambah throttle sesi.
3a. **Codec**: hanya VP8/H264. VP8 butuh writer IVF sendiri (ffmpeg tanpa demuxer raw VP8) — risiko bug di header/timestamp IVF membuat frame rusak atau ffmpeg berhenti; mitigasi = unit test writer + log stderr ffmpeg. Codec lain ditolak saat offer, jangan diam-diam gagal.
3. **ffmpeg adalah dependency biner baru**: menambah ukuran image, wajib ada di host dev. Bila hilang → fitur Stream gagal (pesan jelas), bukan crash.
4. **Data pribadi di stream**: frame video diproses di memori; pastikan tidak ada penyimpanan frame kecuali kandidat review (yang memang butuh keputusan user).
5. **`api_key_id` diperbaiki di F2** — tapi baris `identify_logs` **lama** tetap NULL (tidak di-backfill). Kalau audit historis per-key dibutuhkan, itu pekerjaan terpisah (UPDATE massal tidak disarankan: data lama tidak menyimpan informasinya).
6. **Evaluate**: person dengan 1 vektor → chart kosong (tampilkan pesan jelas); threshold diambil saat request, ubah Setting = perlu refresh manual.
7. **Rencana bisa hilang lagi** bila aturan §3.6 tidak ditegakkan; ini risiko proses, bukan teknis.

## 6. Pertanyaan terbuka
Tidak ada; semua pertanyaan sudah dijawab dan keputusannya tercatat di Tujuan (§2), teknis (§3), serta di bawah ini.

### 6.1 Keputusan yang mengikat
1. **Batas wajah per frame** cukup dari **settings** (`stream_max_faces`, maks **20**); tidak ada cap keras terpisah di kode. Validasi settings yang menolak nilai > 20 (`?error=stream`).
2. **Log per sesi stream**: `status` = status **wajah pertama** (urutan detektor), `source='stream'`; kolom `status` tetap hanya MATCH/UNKNOWN.
2a. **Review dari stream = throttle per person** (bukan per sesi): `persons.last_insert_review_at` > `review_min_gap_seconds` (60 detik) → person itu boleh masuk antrean lagi. Pada frame pertama, semua person yang lolos throttle ikut ter-insert; sesudahnya menunggu 60 detik per person. Ini perilaku `captureReviews` yang sudah ada — tidak ada kode throttle baru.
3. **Menu Evaluate tampil biasa** di sidebar (baca-saja, tanpa switch settings).
4. **Path signaling**: **WebSocket** `GET /ws/stream` (sama seperti `/ws/dashboard`), config di `GET /api/v1/stream/config`. Pengecualian prefix dicatat di `AGENTS.md`. Bukan HTTP POST — signaling butuh offer/answer/trickle-ICE dua arah.
5. **Decode**: `pion.SampleBuilder` menyusun frame dari RTP, lalu pipe ke ffmpeg → `rawvideo rgb24`. VP8 dibungkus **IVF** dulu (ffmpeg tidak punya demuxer raw VP8), H264 dikirim annex-B. Tanpa port UDP baru.
6. **Sesi stream**: maksimum **1** per identitas (sesi dashboard atau API key); offer kedua → 409.
7. **Auth `GET /api/v1/person/{id}/distances`**: sesi dashboard saja.
8. **`api_key_id` diperbaiki di F2**: `requireAPIKey` menyimpan `k.ID` ke context (`apiKeyIDKey`) sehingga `identify_logs.api_key_id` terisi — berlaku juga untuk baris lama-kedepan dari semua endpoint API.
9. **Pesan error Setting per kode**: `pageSetting` memakai switch `?error=stream|threshold|limit|password` (sekarang semua `?error=` menampilkan pesan password).
10. **`stream_resolution` = constraint `getUserMedia` saja**; server memakai dimensi frame nyata, tanpa resize.
11. **Swagger**: hanya `GET /api/v1/stream/config` didokumentasikan. `/ws/stream` (WebSocket) dan `/person/{id}/distances` (sesi dashboard) tidak.
12. **`menuDescriptions["evaluate"]`** ditambahkan agar topbar konsisten (bukan fallback judul).
