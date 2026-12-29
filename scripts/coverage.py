#!/usr/bin/env python3
"""Report the coverage of a Go text profile: total, packages and changed lines."""

import argparse
import json
import re
import subprocess
import sys
from pathlib import Path

BLOCK = re.compile(r"(.+):(\d+)\.(\d+),(\d+)\.(\d+) (\d+) (\d+)")
HUNK = re.compile(r"@@ -\S+ \+(\d+)(?:,(\d+))? @@")
COLORS = ((90, "brightgreen"), (80, "green"), (70, "yellowgreen"), (60, "yellow"), (0, "red"))
MAX_PLACES = 15


def read_profile(path, module):
    """Return {(file, start, end): [statements, covered]}, start and end being (line, column)."""
    lines = path.read_text(encoding="utf-8").splitlines()
    if not lines or not re.fullmatch(r"mode: (atomic|set|count)", lines[0]):
        raise ValueError(f"{path}: not a Go coverage profile")
    blocks = {}
    for number, line in enumerate(lines[1:], 2):
        match = BLOCK.fullmatch(line)
        if not match:
            raise ValueError(f"{path}:{number}: malformed line")
        line1, col1, line2, col2, statements, count = map(int, match.groups()[1:])
        key = (match[1].removeprefix(f"{module}/"), (line1, col1), (line2, col2))
        block = blocks.setdefault(key, [statements, False])
        block[1] = block[1] or count > 0
    return blocks


def summarize(blocks):
    total = {"statements": 0, "covered": 0}
    packages = {}
    for (name, _, _), (statements, covered) in blocks.items():
        package = packages.setdefault(str(Path(name).parent), {"statements": 0, "covered": 0})
        for counts in (total, package):
            counts["statements"] += statements
            counts["covered"] += statements if covered else 0
    return {"total": total, "packages": packages}


def percent(counts):
    # The same float operations and rounding (%.1f) as `go tool cover`.
    return 100.0 * counts["covered"] / counts["statements"] if counts["statements"] else 0.0


def change(now, before):
    text = f"{percent(now) - percent(before):+.1f}"
    return "±0" if text in ("+0.0", "-0.0") else text


def read_base(path):
    try:
        base = json.loads(path.read_text(encoding="utf-8"))
        # Computing every percentage once rejects files of another shape here, not mid-report.
        for counts in (base["total"], *base["packages"].values()):
            percent(counts)
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        return None
    return base


def git(*args):
    return subprocess.run(
        ["git", "-c", "core.quotePath=false", *args],
        capture_output=True,
        encoding="utf-8",
        errors="replace",
    )


def changed_lines(rev):
    """Return {file: set of new line numbers} since rev, or None if rev is unknown."""
    if git("rev-parse", "--verify", "--quiet", "--end-of-options", f"{rev}^{{commit}}").returncode:
        return None
    # The options override user settings that would change the format parsed below.
    options = ["--unified=0", "--relative", "--no-color", "--no-ext-diff", "--no-textconv"]
    prefixes = ["--src-prefix=a/", "--dst-prefix=b/"]
    diff = git("diff", *options, *prefixes, rev, "--", "*.go")
    if diff.returncode:
        raise ValueError(f"git diff failed: {diff.stderr.strip()}")
    changed = {}
    name, header = None, False
    for line in diff.stdout.split("\n"):
        if line.startswith("diff --git "):
            name, header = None, True
        elif header and line.startswith("+++ b/"):
            name = line[6:].rstrip("\t")
        elif match := HUNK.match(line):
            header = False
            if name and not name.endswith("_test.go"):
                first, length = int(match[1]), int(match[2] or 1)
                changed.setdefault(name, set()).update(range(first, first + length))
    return changed


def diff_report(blocks, rev):
    """Return the sentence about the changed lines and the uncovered places."""
    changed = changed_lines(rev)
    if changed is None:
        return f"Changed lines: unknown revision {rev}, not measured", []
    lines = {}
    for (name, start, end), (_, covered) in blocks.items():
        # A block ending in column 1 has nothing on its last line.
        last = end[0] - (end[1] == 1)
        for line in changed.get(name, set()).intersection(range(start[0], last + 1)):
            lines[name, line] = lines.get((name, line), False) or covered
    if not lines:
        return f"Changed lines: none with statements since {rev}", []
    counts = {"statements": len(lines), "covered": sum(lines.values())}
    text = (
        f"Changed lines: {percent(counts):.1f} % covered "
        f"({counts['covered']} of {counts['statements']}) since {rev}"
    )
    spans = []
    for name, line in sorted(key for key, covered in lines.items() if not covered):
        if spans and spans[-1][0] == name and spans[-1][2] == line - 1:
            spans[-1][2] = line
        else:
            spans.append([name, line, line])
    places = [f"{n}:{a}" if a == b else f"{n}:{a}-{b}" for n, a, b in spans]
    if len(places) > MAX_PLACES:
        places[MAX_PLACES:] = [f"and {len(places) - MAX_PLACES} more"]
    return text, places


def package_rows(result, base):
    before = base["packages"] if base else {}
    for name in sorted(result["packages"].keys() | before.keys()):
        now = result["packages"].get(name)
        if now is None:
            yield name, "-", "-", "gone"
            continue
        delta = "" if not base else change(now, before[name]) if name in before else "new"
        yield name, str(now["statements"]), f"{percent(now):.1f} %", delta


def render(headline, rows, note, diff, markdown):
    text, places = diff or ("", [])
    if markdown:
        out = [f"## Coverage {headline}", ""]
        out += [note, ""] if note else []
        out += ["| Package | Statements | Coverage | Change |", "| --- | ---: | ---: | ---: |"]
        out += [f"| {' | '.join(row)} |" for row in rows]
        out += ["", text] if text else []
        if places:
            out += ["", "<details>", "<summary>Uncovered changed lines</summary>", ""]
            out += [f"- {place}" for place in places] + ["", "</details>"]
    else:
        out = [f"coverage {headline}"]
        out += [note] if note else []
        width = max((len(row[0]) for row in rows), default=0)
        out += [
            f"  {name:{width}}  {count:>6}  {value:>7}  {delta}".rstrip()
            for name, count, value, delta in rows
        ]
        out += [text] if text else []
        out += ["uncovered:", *(f"  {place}" for place in places)] if places else []
    return "\n".join(out) + "\n"


def parse_args():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("profile", type=Path, help="Go coverage text profile")
    parser.add_argument("--module", help="prefix to strip from file names (default: go.mod)")
    parser.add_argument("--min", type=Path, metavar="FILE", help="file with the minimum total")
    parser.add_argument("--base", type=Path, metavar="FILE", help="saved result to compare with")
    parser.add_argument("--diff", metavar="REV", help="report coverage of lines changed since REV")
    parser.add_argument("--save", type=Path, metavar="FILE", help="write the result as JSON")
    parser.add_argument("--badge", type=Path, metavar="FILE", help="write a shields.io endpoint")
    parser.add_argument("--summary", type=Path, metavar="FILE", help="append a Markdown report")
    return parser.parse_args()


def run(args):
    module = args.module
    if not module:
        match = re.search(r"^module\s+(\S+)", Path("go.mod").read_text(encoding="utf-8"), re.M)
        if not match:
            raise ValueError("go.mod: no module line")
        module = match[1].strip('"')
    blocks = read_profile(args.profile, module)
    minimum = float(args.min.read_text(encoding="utf-8")) if args.min else None
    result = summarize(blocks)
    total = f"{percent(result['total']):.1f}"

    # Read before --save, which may name the same file.
    base = read_base(args.base) if args.base else None
    headline = f"{total} %" + (f" ({change(result['total'], base['total'])})" if base else "")
    note = f"Nothing to compare with: {args.base}" if args.base and not base else ""
    rows = list(package_rows(result, base))
    diff = diff_report(blocks, args.diff) if args.diff else None

    sys.stdout.write(render(headline, rows, note, diff, markdown=False))
    if args.save:
        head = git("rev-parse", "HEAD")
        saved = {"commit": head.stdout.strip() if head.returncode == 0 else "", **result}
        args.save.write_text(json.dumps(saved, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    if args.badge:
        color = next(color for limit, color in COLORS if float(total) >= limit)
        badge = {"schemaVersion": 1, "label": "coverage", "message": f"{total} %", "color": color}
        args.badge.write_text(json.dumps(badge) + "\n", encoding="utf-8")
    if args.summary:
        with args.summary.open("a", encoding="utf-8") as file:
            file.write(render(headline, rows, note, diff, markdown=True))

    if minimum is not None and float(total) < minimum:
        print(f"coverage {total} % is below the minimum of {minimum} %", file=sys.stderr)
        return 1
    return 0


def main() -> int:
    args = parse_args()
    try:
        return run(args)
    except (OSError, ValueError) as error:
        print(f"coverage.py: {error}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
