#!/usr/bin/env python3
"""Generate grouped release notes from git log (Conventional Commits)."""
from __future__ import annotations

import argparse
import re
import subprocess
import sys
from collections import defaultdict

GROUPS = [
    ("feat", "✨ Features"),
    ("fix", "🐛 Fixes"),
    ("perf", "⚡ Performance"),
    ("refactor", "♻️ Refactor"),
    ("test", "🧪 Tests"),
    ("docs", "📝 Docs"),
    ("style", "🎨 Style"),
    ("chore", "🔧 Chores"),
    ("build", "📦 Build & CI"),
    ("ci", "📦 Build & CI"),
]
BREAKING = "💥 Breaking changes"
OTHER = "🗂 Lainnya"
BOTS = re.compile(r"\[bot\]$|^github-actions", re.I)
CONVENTIONAL = re.compile(r"^(?P<type>[a-z]+)(?:\((?P<scope>[^)]+)\))?(?P<breaking>!)?:\s*(?P<subject>.+)$")


def git_log(prev: str, tag: str) -> list[tuple[str, str, str]]:
    rev = f"{prev}..{tag}" if prev else tag
    out = subprocess.run(
        ["git", "log", rev, "--no-merges", "--pretty=format:%h%x00%an%x00%s%x00%b%x1e"],
        capture_output=True,
        text=True,
        check=True,
    ).stdout
    rows = []
    for entry in out.split("\x1e"):
        entry = entry.strip("\n")
        if not entry:
            continue
        parts = entry.split("\x00")
        if len(parts) < 3:
            continue
        sha, author, subject = parts[0], parts[1], parts[2]
        body = parts[3] if len(parts) > 3 else ""
        rows.append((sha, author, subject, body))
    return rows


def group_commits(rows):
    buckets = defaultdict(list)
    authors = set()
    for sha, author, subject, body in rows:
        authors.add(author)
        for co in re.findall(r"Co-authored-by:\s*([^<\n]+)", body or ""):
            authors.add(co.strip())
        m = CONVENTIONAL.match(subject)
        breaking = bool(re.search(r"^BREAKING[ -]CHANGE:", body or "", re.M))
        if m and (m.group("breaking") or breaking):
            buckets[BREAKING].append((sha, subject))
            continue
        if m:
            kind = m.group("type")
            title = next((t for k, t in GROUPS if k == kind), OTHER)
            buckets[title].append((sha, subject))
        else:
            buckets[OTHER].append((sha, subject))
    authors = {a for a in authors if not BOTS.search(a)}
    return buckets, sorted(authors)


def render(buckets, authors, prev, tag, artifacts, date) -> str:
    lines = [f"## Release {tag} — {date}", ""]
    order = [title for _, title in GROUPS] + [BREAKING, OTHER]
    seen = []
    for title in order:
        if title in buckets and title not in seen:
            seen.append(title)
            lines.append(f"### {title}")
            for sha, subject in buckets[title]:
                lines.append(f"- {subject} (`{sha}`)")
            lines.append("")
    if prev:
        lines.append(f"**Full changelog:** `{prev}...{tag}`")
    else:
        lines.append(f"**Full changelog:** `{tag}`")
    lines.append("")
    if artifacts:
        lines.append("### 📦 Artifacts")
        for name in artifacts:
            lines.append(f"- `{name}`")
        lines.append("- `checksums.txt`")
        lines.append("")
    if authors:
        lines.append("### ❤️ Contributors")
        lines.append(", ".join(f"@{a}" for a in authors))
        lines.append("")
    return "\n".join(lines).rstrip() + "\n"


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--prev", default="")
    ap.add_argument("--tag", required=True)
    ap.add_argument("--date", required=True)
    ap.add_argument("--artifact", action="append", default=[])
    ap.add_argument("--fixture", help="file log git untuk pengujian (tanpa memanggil git)")
    args = ap.parse_args()

    if args.fixture:
        raw = open(args.fixture, encoding="utf-8").read()
        rows = []
        for entry in raw.split("\x1e"):
            entry = entry.strip("\n")
            if not entry:
                continue
            parts = entry.split("\x00")
            rows.append((parts[0], parts[1], parts[2], parts[3] if len(parts) > 3 else ""))
    else:
        rows = git_log(args.prev, args.tag)

    buckets, authors = group_commits(rows)
    sys.stdout.write(render(buckets, authors, args.prev, args.tag, args.artifact, args.date))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
