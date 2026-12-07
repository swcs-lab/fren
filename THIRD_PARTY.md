# Third-party notices

Daftar dependensi dan lisensi pihak ketiga. Update saat menambah/menghapus dependency.

## Model

| Aset | Sumber | Lisensi |
|---|---|---|
| `dlib_face_recognition_resnet_model_v1.dat`, `shape_predictor_5_face_landmarks.dat`, `mmod_human_face_detector.dat` | dlib (Davis King) — http://dlib.net | Boost Software License 1.0 (model & dlib) |

Model di-`go:embed` ke binary; tidak didistribusikan terpisah.

## Go

| Modul | Lisensi |
|---|---|
| `github.com/Kagami/go-face` (sampai migrasi pure Go selesai) | MIT |
| `github.com/viant/sqlite-vec` | MIT |
| `modernc.org/sqlite` + `modernc.org/libc` | BSD-3-Clause |
| `github.com/google/uuid` | BSD-3-Clause |
| `github.com/golang-jwt/jwt/v5` | MIT |
| `github.com/joho/godotenv` | MIT |
| `github.com/swaggo/swag`, `github.com/swaggo/http-swagger/v2` | MIT |
| `golang.org/x/crypto` | BSD-3-Clause |

## Frontend / aset

| Paket | Lisensi |
|---|---|
| htmx | BSD-2-Clause |
| Chart.js | MIT |
| Tailwind CSS | MIT |
| Vite | MIT |
| Playwright (`@playwright/test`) | Apache-2.0 |
| Poppins (Google Fonts, woff2 self-hosted) | SIL Open Font License 1.1 |

## Catatan

- Dataset contoh (`dataset/`, `uji/`) hanya untuk pengujian lokal; sebagian foto berasal dari media dan **tidak** berlisensi bebas.
- Bundle frontend (`internal/api/dist/`) memuat Chart.js, Tailwind, dan font Poppins; lisensi di atas tetap berlaku.
