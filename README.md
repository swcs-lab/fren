# sawang-face-recognition

Enroll wajah + identify (single & multi-wajah), dashboard internal, dan training head dari vektor.
Base embedding memakai dlib (`go-face`, cgo); perhitungan lain pure Go.

## Jalankan

```bash
make build                 # bin/sawangfr
./bin/sawangfr             # app mode (HTTP) di :5000
# atau
make dev                   # air (foreground; jangan jalankan backend di background)
```

Buka `http://127.0.0.1:5000` (di macOS, AirPlay sering memakai 5000 — jalankan `PORT=5050 ./bin/sawangfr` bila bentrok) → login password default `12345678` (ganti di menu Setting).

## Mode

| Perintah | Mode |
|---|---|
| `./bin/sawangfr` / `serve` | app (API + dashboard) |
| `./bin/sawangfr healthcheck` | cek `http://127.0.0.1:$PORT/api/v1/health` |
| `./bin/sawangfr vector <img>` | cetak vektor JSON |
| `./bin/sawangfr learn <dir>` | isi DB dari folder (test mode) |
| `./bin/sawangfr test <dir>` | regresi folder (test mode) |

Di container (`IS_DOCKER=true` atau build flag `dockerBuild`), mode `vector/learn/test` ditolak.

## Konfigurasi

- `.env` opsional (dotenv). Precedence: **env proses > `.env` > default kode**.
- Contoh ada di `.env.example`: `PORT`, `IS_DOCKER`, `APP_ENV`, `JWT_SECRET`, `API_KEY`, `CORS_ORIGINS`, `TRUSTED_PROXIES`, `MAX_CONCURRENT_IDENTIFY`.
- Konfigurasi runtime lain di tabel `settings` (menu Setting / Origins).
- State **selalu** di `./storage` (`database/face.db`, `photos/`, `models/`).

## API (butuh `X-API-Key`)

| Method | Path |
|---|---|
| GET | `/api/v1/health` |
| POST | `/api/v1/persons` (multipart `name`, `image`, boleh diulang) |
| GET | `/api/v1/persons?page=&per_page=&q=` |
| DELETE | `/api/v1/person/{id}` |
| POST | `/api/v1/identify` (wajib tepat 1 wajah) |
| POST | `/api/v1/identify/faces` (semua wajah + `box`) |
| GET | `/api/v1/models` |
| GET | `/api/v1/model/{id}` (status/progress training) |
| POST | `/api/v1/train` (langsung 200, poll status) |
| POST | `/api/v1/model/{id}/activate` |
| DELETE | `/api/v1/model/{id}` (soft delete) |
| GET | `/metrics` |

Buat API key dari dashboard menu **API Keys**. Contoh:

```bash
curl -H "X-API-Key: $KEY" -F name=raffi -F image=@dataset/raffi-ahmad-1.png \
  http://127.0.0.1:5000/api/v1/persons
curl -H "X-API-Key: $KEY" -F image=@uji/raffi-ahmad-3.jpg \
  http://127.0.0.1:5000/api/v1/identify
```

## Training

Menu Training → **Train**. Dataset = vektor yang ada (bukan foto); base selalu model dlib v0.
Training berjalan di background, `progress` dipoll dari `GET /api/v1/model/{id}`; model baru
otomatis diaktifkan (bisa dimatikan lewat setting `auto_activate_training=false`).
Vektor tidak pernah diubah/dihapus oleh model.

## Test

```bash
make test          # gofmt + golangci-lint + go vet + go test + unit frontend (Vitest)
make e2e           # Playwright: login → enroll → training → playground → setting → swagger
make verify        # make test && make e2e
./learn.sh && ./test.sh   # regresi uji/ (target 9/9)
```

E2E mereset `./storage` dan memakai port **5051** (macOS AirPlay memakai 5000).

## Frontend & docs

```bash
make web           # deno install + vendor htmx + vite build -> web/dist (go:embed)
make swagger       # generate docs/ ; UI di /swagger/ (bisa dimatikan di Setting)
```

## Backup

SQLite berjalan dengan WAL; jangan copy file mentah saat server hidup. Hentikan container/server lalu:

```bash
sqlite3 storage/database/face.db "VACUUM INTO 'storage/database/backup.db'"
# atau sqlite3 storage/database/face.db ".backup storage/database/backup.db"
```

Sertakan juga `storage/photos/` dan `storage/models/` (satu folder `storage/` = satu volume backup).

## Docker

```bash
docker compose up --build   # :5000, volume ./storage
```

## Catatan

- `models/embed.go` meng-embed model dlib; saat start diekstrak ke `storage/models/_embedded`.
- Frontend: Vite + htmx + Chart.js + Tailwind (font Poppins bundled) (`web/`), hasil build di `web/dist` dan di-`go:embed`.
- Swagger: `make swagger` → `/swagger/` (bisa dimatikan dari Setting).
