#!/usr/bin/env python3
"""Write coverage.md: which test names which requirement.

Only the ID of an anchor counts here, `make anchors` checks that its version is current.
"""

import argparse
import json
import re
import shutil
import subprocess
import sys
import tomllib
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUTPUT = "coverage.md"
REASONS = "scripts/untested.toml"
LETTERS = "[ghjkmnpqrstvwxyz]{16}"
ANCHOR = re.compile(f"({LETTERS}):[0-9a-f]{{64}}")
# comments and literals, so that braces and `func` inside of them do not count
GO_OPAQUE = re.compile(
    r"""//[^\n]*|/\*.*?\*/|`[^`]*`|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])+'""", re.DOTALL
)
GO_TEST = re.compile(r"^func ((?:Test|Benchmark|Fuzz)(?![a-z])\w*)", re.MULTILINE)
SHOWN, WIDTH = 3, 80


class Stale(Exception):
    pass


def function_spans(source):
    """(start, end, name) of every test function, its doc comment included."""
    code = GO_OPAQUE.sub(lambda m: re.sub(r"[^\n]", "_", m[0]), source)
    for found in GO_TEST.finditer(code):
        start = found.start()
        while start:
            above = source.rfind("\n", 0, start - 1) + 1
            if not source.startswith("//", above):
                break
            start = above
        depth = 0
        for brace in re.compile(r"[{}]").finditer(code, found.end()):
            depth += 1 if brace[0] == "{" else -1
            if not depth:
                yield start, brace.end(), found[1]
                break


def go_names():
    files = sorted(f for top in ("cmd", "internal") for f in (ROOT / top).rglob("*_test.go"))
    for file in files:
        source = file.read_text(encoding="utf-8")
        spans = list(function_spans(source))
        for anchor in ANCHOR.finditer(source):
            inside = (name for start, end, name in spans if start <= anchor.start() < end)
            yield anchor[1], next(inside, file.name)


def case_names():
    cases = ROOT / "tests/cases"
    for file in sorted(cases.rglob("*.toml")):
        try:
            checks = tomllib.loads(file.read_text(encoding="utf-8")).get("checks", [])
        except tomllib.TOMLDecodeError as error:
            raise ValueError(f"{file}: {error}") from error
        for anchor in checks:
            if found := ANCHOR.fullmatch(anchor):
                yield found[1], file.relative_to(cases).with_suffix("").as_posix()


def scenario_names():
    # the same files that run-scenarios.py --anchors reads
    for file in sorted((ROOT / "tests/scenarios").glob("*.py")):
        for anchor in ANCHOR.finditer(file.read_text(encoding="utf-8")):
            yield anchor[1], file.stem


def collect(pairs, where):
    named = {}
    for ident, name in pairs:
        named.setdefault(ident, set()).add(name)
    # most likely a submodule that is not checked out, which must not look like missing tests
    if not named:
        raise ValueError(f"no anchors found in {where}")
    return named


def active_requirements(program):
    """Sorted by group, then ID."""
    done = subprocess.run(
        [program, "list", "--json"],
        check=False,
        cwd=ROOT / "requirements",
        capture_output=True,
        text=True,
    )
    if done.returncode:
        raise ValueError(f"{program} list failed: {done.stderr.strip() or done.stdout.strip()}")
    found = [
        (":".join(r["group"]), r["id"].removeprefix("req-"), r["content"].get("text", ""))
        for r in json.loads(done.stdout)["requirements"]
        if r["status"] == "active"
    ]
    return sorted(found)


def cell(text):
    return text.replace("\\", "\\\\").replace("|", "\\|").replace("<", "\\<")


def short(text):
    text = " ".join(text.split())
    if len(text) > WIDTH:
        text = text[: WIDTH - 3].rsplit(" ", 1)[0] + "..."
    return cell(text)


def listed(names):
    names = sorted(names)
    more = [f"+{len(names) - SHOWN}"] if len(names) > SHOWN else []
    return ", ".join(names[:SHOWN] + more)


def table(rows, named, reasons):
    lines = [
        "| Requirement | Text | Go tests | Cases | Scenarios |",
        "|---|---|---|---|---|",
    ]
    for _, ident, text in rows:
        tests, cases, scenarios = (listed(source.get(ident, ())) for source in named)
        if ident in reasons:
            tests = f"not tested: {cell(reasons[ident])}"
        lines.append(f"| `req-{ident[:8]}` | {short(text)} | {tests} | {cases} | {scenarios} |")
    return lines


def render(requirements, named, reasons):
    active = {ident for _, ident, _ in requirements}
    tested = active & set().union(*named)
    stale = [f"{i}: tested" for i in sorted(reasons.keys() & tested)]
    stale += [f"{i}: not an active requirement" for i in sorted(reasons.keys() - active)]
    if stale:
        raise Stale(f"remove from {REASONS}:\n  " + "\n  ".join(stale))
    missing = [r for r in requirements if r[1] not in tested and r[1] not in reasons]

    counts = [
        ("Active requirements", len(active)),
        ("Named by a Go test", len(active & named[0].keys())),
        ("Named by a shared case", len(active & named[1].keys())),
        ("Named by a scenario", len(active & named[2].keys())),
        ("Named by any of them", len(tested)),
        ("Not tested, with a reason", len(reasons)),
        ("Without a test and a reason", len(missing)),
    ]
    lines = [
        "# Requirement coverage",
        "",
        "Generated by `make coverage.md`, do not edit. It says which test names which requirement,",
        "not whether the anchor is current (`make anchors`). The scenario `landscape` stands for",
        "what all scenarios share. Reasons for requirements without a test are in",
        f"`{REASONS}`.",
        "",
        "| | Requirements |",
        "|---|---:|",
        *(f"| {what} | {count} |" for what, count in counts),
    ]
    if missing:
        lines += ["", "## Without a test and a reason", ""]
        lines += ["| Requirement | Group | Text |", "|---|---|---|"]
        lines += [f"| `req-{i[:8]}` | {g} | {short(text)} |" for g, i, text in missing]
    groups = {}
    for requirement in requirements:
        groups.setdefault(requirement[0], []).append(requirement)
    for group, rows in groups.items():
        lines += ["", f"## {group or 'No group'}", "", *table(rows, named, reasons)]
    return "\n".join(lines) + "\n"


def generate(program):
    found = shutil.which(program)
    if found is None:
        raise ValueError(f"not an executable program: {program}")
    named = [
        collect(go_names(), "cmd and internal"),
        collect(case_names(), "tests/cases"),
        collect(scenario_names(), "tests/scenarios"),
    ]
    reasons = tomllib.loads((ROOT / REASONS).read_text(encoding="utf-8"))
    return render(active_requirements(Path(found).absolute()), named, reasons)


def main() -> int:
    parser = argparse.ArgumentParser(
        description=__doc__,
        epilog="Exit codes: 0 success, 1 coverage.md or a reason is outdated, 2 unreadable input.",
    )
    parser.add_argument("shall", help="the built program, such as bin/shall")
    parser.add_argument("--check", action="store_true", help="only compare, write nothing")
    options = parser.parse_args()
    target = ROOT / OUTPUT
    try:
        text = generate(options.shall)
        if not options.check:
            target.write_text(text, encoding="utf-8")
        elif not target.exists() or target.read_text(encoding="utf-8") != text:
            print(f"{OUTPUT} is not current, run: make {OUTPUT}", file=sys.stderr)
            return 1
    except Stale as error:
        print(error, file=sys.stderr)
        return 1
    except (OSError, ValueError, KeyError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
