# sawang-face-recognition

Enroll wajah + identify (single & multi-wajah), dashboard internal, dan review kandidat MATCH.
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

Di container (build flag `main.dockerBuild`), mode `vector/learn/test` ditolak; `serve`, tanpa argumen, dan `healthcheck` tetap jalan. Tidak ada env yang bisa menimpanya.

## Konfigurasi

- `.env` opsional (dotenv). Precedence: **env proses > `.env` > default kode**.
- Env proses: `PORT`, `APP_ENV`, `JWT_SECRET`, `API_KEY`, `CORS_ORIGINS`, `TRUSTED_PROXIES`, `MAX_CONCURRENT_IDENTIFY`. `.env` opsional (contoh `.env.example`), precedence: env proses > `.env` > default kode.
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
| GET | `/metrics` |

Buat API key dari dashboard menu **API Keys**. Contoh:

```bash
curl -H "X-API-Key: $KEY" -F name=raffi -F image=@dataset/raffi-ahmad-1.png \
  http://127.0.0.1:5000/api/v1/persons
curl -H "X-API-Key: $KEY" -F image=@uji/raffi-ahmad-3.jpg \
  http://127.0.0.1:5000/api/v1/identify
```

## Training berbasis review

Menu **Training** menampilkan kandidat MATCH (satu wajah + fotonya) untuk diputuskan **Ya/Tidak**.
Ya menambah satu vektor ke person tersebut; keduanya menghapus file foto kandidat. Tidak ada
training head atau model versioning: pengenalan memakai vektor dlib apa adanya.

## Test

```bash
make test          # gofmt + golangci-lint + go vet + go test + unit frontend (Vitest)
make e2e           # Playwright: login → enroll → review → playground → setting → swagger
make verify        # make test && make e2e
./learn.sh && ./test.sh   # regresi uji/ (target 9/9)
```

E2E mereset `./storage` dan memakai port **5051** (macOS AirPlay memakai 5000).

## Frontend & docs

```bash
make web           # deno install + vendor htmx + vite build -> web/dist (go:embed)
make swagger       # generate docs/ ; UI di /swagger/ (bisa dimatikan di Setting)
```

## Backup & restore

Backup memakai `VACUUM INTO` (aman saat server hidup) dan **hanya** menyalin
`face.db` + `photos/`; `models/` sudah di-`go:embed` di binary.

```bash
make backup                     # -> storage/backup/<RFC3339>/
make backup DIR=/path/backup    # folder sendiri
```

Restore **menolak** berjalan saat server masih hidup (cek `/api/v1/health`),
menolak bila `storage/` tidak kosong tanpa `--force`, dan menolak backup dengan
`schemaVersion` lebih baru dari binary:

```bash
make restore DIR=/path/backup FORCE=1
# atau langsung: ./bin/sawangfr restore /path/backup --force
```

## Rilis

Tag `vX.Y.Z` memicu workflow `.github/workflows/release.yml` (satu runner Ubuntu): build
`sawangfr-linux-amd64` dan `sawangfr-windows-amd64.exe` (cgo + dlib, Windows via mingw),
`checksums.txt`, plus release notes terkelompok dari Conventional Commit
(`.github/scripts/release_notes.py`). macOS tidak dirilis; build sendiri dengan dlib.

## Docker

```bash
docker compose up --build   # :5000, volume ./storage
```

## Catatan

- `models/embed.go` meng-embed model dlib; saat start diekstrak ke `storage/models/_embedded`.
- Frontend: Vite + htmx + Chart.js + Tailwind (font Poppins bundled) (`web/`), hasil build di `web/dist` dan di-`go:embed`.
- Swagger: `make swagger` → `/swagger/` (bisa dimatikan dari Setting).
