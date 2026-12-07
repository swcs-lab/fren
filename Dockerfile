# Build: Go + cgo (dlib). `internal/dashboard/dist/` dan `models/` sudah di-commit;
# `cmd/sawangfr` baru ada setelah fase R1.
FROM golang:1.27-bookworm AS build

RUN apt-get update && apt-get install -y --no-install-recommends \
	g++ \
	libdlib-dev \
	libblas-dev \
	liblapack-dev \
	libopenblas-dev \
	libjpeg62-turbo-dev \
	&& rm -rf /var/lib/apt/lists/*

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ENV CGO_ENABLED=1

RUN mkdir -p /out/storage \
	&& go build -trimpath -ldflags "-s -w -X main.dockerBuild=true" -o /out/sawangfr ./cmd/sawangfr

# Runtime butuh shared lib dlib/openblas/jpeg. Paket -dev dipakai agar symlink
# -lblas/-lcblas/-llapack tersedia; bisa dirampingkan setelah build diverifikasi.
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
	libdlib19.1 \
	libopenblas-dev \
	libblas-dev \
	liblapack-dev \
	libjpeg62-turbo \
	ca-certificates \
	&& rm -rf /var/lib/apt/lists/* \
	&& useradd --system --uid 65532 --create-home --shell /usr/sbin/nologin app

WORKDIR /app

COPY --from=build --chown=app:app /out/sawangfr /app/sawangfr
# siapkan folder storage agar named volume mewarisi ownership nonroot
COPY --from=build --chown=app:app /out/storage /app/storage

# storage selalu ./storage relatif cwd (di sini /app/storage), tidak bisa diubah env
ENV IS_DOCKER=true

VOLUME ["/app/storage"]
EXPOSE 5000
USER app

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s \
	CMD ["/app/sawangfr", "healthcheck"]

ENTRYPOINT ["/app/sawangfr"]
