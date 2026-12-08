#!/usr/bin/env bash
# Arsipkan PLAN.md yang sudah 100% dieksekusi ke WALKTHROUGHS.md.
#
# WALKTHROUGHS.md = SATU entri keadaan (bukan log per tanggal, bukan append):
# entri itu direvisi memakai PLAN.md, lalu PLAN.md direset ke 3 baris.
# Riwayat lengkap ada di git: `git log -p -- WALKTHROUGHS.md`.
#
# WALKTHROUGHS.md HANYA boleh ditulis lewat script ini (CRITICAL).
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

# Isi entri diambil dari bagian PLAN; tanpa §1 entri akan cacat.
section() {
	awk -v n="^## $1\\." '$0 ~ n {flag=1; next} /^## [0-9]+\./ {flag=0} flag' "$plan"
}

konteks=$(section 1)
if [ -z "${konteks//[$' \t\n']/}" ]; then
	echo "PLAN.md tidak punya '## 1. Konteks'; entri WALKTHROUGHS butuh bagian itu." >&2
	exit 1
fi

title=$(head -n 1 "$plan" | sed 's/^# *//')
stamp=$(date -u +"%Y-%m-%dT%H:%M:%SZ")

default_header='# WALKTHROUGHS

Keadaan repo sebelum `PLAN.md` terakhir dieksekusi. Satu entri, direvisi tiap arsip.
Riwayat lengkap: `git log -p -- WALKTHROUGHS.md`.
DILARANG diedit manual. Hanya `.agents/scripts/archive_plan.sh` yang menulis file ini.'

{
	printf '%s\n\n' "$default_header"
	printf '## %s — keadaan sebelum "%s"\n\n' "$stamp" "$title"
	printf '### Konteks sebelum eksekusi\n%s\n\n' "$konteks"
	printf '### Yang dieksekusi\n%s\n\n' "$(section 4)"
	printf '### Yang berubah karena PLAN ini\n%s\n' "$(section 3 | sed -nE 's/^### [0-9.]+ */- /p')"
} >"$log"

cat >"$plan" <<'TPL'
# PLAN

Tidak ada rencana aktif. Riwayat pekerjaan ada di `WALKTHROUGHS.md` (satu entri keadaan) dan `git log`.
TPL

echo "WALKTHROUGHS.md direvisi jadi satu entri; PLAN.md direset."
