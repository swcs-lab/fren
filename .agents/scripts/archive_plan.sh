#!/usr/bin/env bash
# Arsipkan PLAN.md yang sudah 100% dieksekusi.
#
# WALKTHROUGHS.md = snapshot KEADAAN repo (point 1-7), bukan log per tanggal.
# Script ini TIDAK menulis snapshot: snapshot direvisi oleh pelaku pekerjaan
# (bagian yang terdampak saja). Script hanya memvalidasi lalu me-reset PLAN.md.
# Riwayat per tanggal ada di git: `git log -p -- WALKTHROUGHS.md`.
set -euo pipefail
cd "$(dirname "$0")/../.."

plan="PLAN.md"
log="WALKTHROUGHS.md"

if [ ! -s "$plan" ]; then
	echo "PLAN.md kosong / tidak ada; tidak ada yang diarsipkan." >&2
	exit 1
fi

if grep -q "PLAN — <isi topik>" "$plan"; then
	echo "PLAN.md masih template kosong; isi dulu." >&2
	exit 1
fi

# PLAN kosong hasil reset tidak perlu diarsipkan lagi.
if ! grep -qE '^## [0-9]+\.' "$plan"; then
	echo "PLAN.md tidak berisi rencana (tidak ada bagian bernomor); tidak ada yang diarsipkan." >&2
	exit 1
fi

if grep -qE '^[[:space:]]*- \[ \]' "$plan"; then
	echo "PLAN.md masih punya checklist '- [ ]'. Selesaikan dulu (Loop Engineering 100%)." >&2
	exit 1
fi

if [ -f "$log" ] && grep -qE '^## 20[0-9]{2}-[0-9]{2}-[0-9]{2}T' "$log"; then
	echo "WALKTHROUGHS.md masih format lama (entri bertanggal). Ubah ke snapshot point 1-7 dulu." >&2
	exit 1
fi

title=$(head -n 1 "$plan" | sed 's/^# *//')

cat >"$plan" <<'TPL'
# PLAN

Tidak ada rencana aktif. Keadaan repo ada di `WALKTHROUGHS.md` (snapshot point 1-7); riwayat per tanggal di `git log`.
TPL

cat <<MSG
PLAN.md direset (selesai: $title).

Wajib sekarang: revisi WALKTHROUGHS.md — perbarui HANYA bagian 1-7 yang terdampak
pekerjaan ini (jangan tambah entri, jangan salin PLAN.md, jangan tulis tanggal).
Lalu commit snapshot bersama kode yang berubah.
MSG
