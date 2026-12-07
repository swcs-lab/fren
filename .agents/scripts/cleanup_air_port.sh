#!/usr/bin/env bash
# Bersihkan proses yang masih memegang port dev sebelum/sesudah air run.
set -uo pipefail

port="${PORT:-5000}"

if command -v lsof >/dev/null 2>&1; then
	pids=$(lsof -ti "tcp:${port}" 2>/dev/null || true)
	if [ -n "${pids}" ]; then
		# shellcheck disable=SC2086
		kill ${pids} 2>/dev/null || true
	fi
fi

exit 0
