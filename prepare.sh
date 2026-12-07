#!/usr/bin/env bash

make web && make build
./learn.sh                 # opsional: isi data demo
PORT=5050 ./bin/sawangfr   # login 12345678 → buat API key → /swagger/
