#!/usr/bin/env python3
"""Tests of coverage.py, run as the CI runs it."""

import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().with_name("coverage.py")
MODULE = "example.org/m"
ENV = {
    **{key: value for key, value in os.environ.items() if not key.startswith("GIT_")},
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t",
    "GIT_AUTHOR_EMAIL": "t@example.org",
    "GIT_COMMITTER_NAME": "t",
    "GIT_COMMITTER_EMAIL": "t@example.org",
    "LC_ALL": "C.UTF-8",
}


def block(name, first, last, statements, count, endcol=9):
    return f"{MODULE}/{name}:{first}.2,{last}.{endcol} {statements} {count}"


class CoverageTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.dir = Path(temporary.name)
        self.write("go.mod", f"module {MODULE}\n")

    def write(self, name, text):
        path = self.dir / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def run_script(self, *blocks, args=(), status=0):
        self.write("profile", "\n".join(["mode: count", *blocks]) + "\n")
        done = subprocess.run(
            [sys.executable, SCRIPT, "profile", *args],
            cwd=self.dir,
            env=ENV,
            capture_output=True,
            encoding="utf-8",
        )
        self.assertEqual(done.returncode, status, done.stderr)
        return done

    def git(self, *args):
        done = subprocess.run(
            ["git", *args], cwd=self.dir, env=ENV, check=True, capture_output=True, text=True
        )
        return done.stdout.strip()

    def test_duplicate_blocks_count_once(self):
        out = self.run_script(
            block("a/x.go", 1, 2, 3, 0),
            block("a/x.go", 1, 2, 3, 5),
            block("a/x.go", 1, 2, 3, 0),
            block("a/x.go", 3, 4, 1, 0),
            args=["--save", "result.json"],
        ).stdout
        self.assertIn("coverage 75.0 %", out)
        saved = json.loads((self.dir / "result.json").read_text())
        self.assertEqual(saved["total"], {"statements": 4, "covered": 3})
        self.assertEqual(saved["packages"], {"a": {"statements": 4, "covered": 3}})

    def test_rounds_like_go(self):
        out = self.run_script(block("x.go", 1, 1, 2, 1), block("x.go", 2, 2, 1, 0)).stdout
        self.assertIn("coverage 66.7 %", out)

    def test_change_new_and_vanished_package(self):
        self.run_script(
            block("a/x.go", 1, 2, 1, 1),
            block("a/x.go", 3, 4, 1, 0),
            block("old/x.go", 1, 2, 2, 1),
            args=["--save", "base.json"],
        )
        out = self.run_script(
            block("a/x.go", 1, 2, 1, 1),
            block("a/x.go", 3, 4, 1, 1),
            block("new/x.go", 1, 2, 2, 0),
            args=["--base", "base.json", "--summary", "summary.md"],
        ).stdout
        self.assertIn("coverage 50.0 % (-25.0)", out)
        self.assertRegex(out, r"a +2 +100\.0 % +\+50\.0")
        self.assertRegex(out, r"new +2 +0\.0 % +new")
        self.assertRegex(out, r"old +- +- +gone")
        summary = (self.dir / "summary.md").read_text()
        self.assertIn("## Coverage 50.0 % (-25.0)", summary)
        self.assertIn("| old | - | - | gone |", summary)

    def test_no_change_and_same_file_for_base_and_save(self):
        args = ["--base", "base.json", "--save", "base.json"]
        first = self.run_script(block("x.go", 1, 2, 1, 1), args=args).stdout
        self.assertIn("Nothing to compare with", first)
        second = self.run_script(block("x.go", 1, 2, 1, 1), args=args).stdout
        self.assertIn("coverage 100.0 % (±0)", second)

    def test_unreadable_base(self):
        for text in ("{", "[]", '{"total": 1, "packages": {}}', '{"total": {}}'):
            with self.subTest(text=text):
                self.write("base.json", text)
                out = self.run_script(block("x.go", 1, 2, 1, 1), args=["--base", "base.json"])
                self.assertIn("Nothing to compare with", out.stdout)

    def test_minimum_and_badge(self):
        blocks = (block("x.go", 1, 2, 2, 1), block("x.go", 3, 4, 1, 0))
        self.write("min", "66.7\n")
        self.run_script(*blocks, args=["--min", "min"])
        self.write("min", "66.8\n")
        done = self.run_script(*blocks, args=["--min", "min", "--badge", "badge.json"], status=1)
        self.assertIn("below the minimum", done.stderr)
        badge = json.loads((self.dir / "badge.json").read_text())
        self.assertEqual((badge["message"], badge["color"]), ("66.7 %", "yellow"))

    def test_bad_input(self):
        self.run_script("garbage", status=2)
        self.run_script(args=["--min", "missing"], status=2)

    def test_changed_lines(self):
        self.git("init", "-q")
        self.write("a/x.go", "one\ntwo\nthree\nfour\nfive\n")
        self.write("a/gone.go", "one\n")
        self.write("a/note.go", "// old\ncode\n")
        self.git("add", ".")
        self.git("commit", "-qm", "base")
        rev = self.git("rev-parse", "HEAD")
        self.write("a/x.go", "one\nTWO\nTHREE\nfour\nFIVE\n")
        (self.dir / "a/gone.go").unlink()
        self.write("a/note.go", "// new\ncode\n")
        self.write("a/added.go", "1\n2\n3\n4\n")
        self.write("a/x_test.go", "1\n")
        self.git("add", ".")
        out = self.run_script(
            block("a/x.go", 2, 3, 2, 0),
            # line 3 is also in a covered block, so it is covered
            block("a/x.go", 3, 4, 1, 1),
            # ends in column 1, so line 5 is not part of it
            block("a/x.go", 4, 5, 1, 0, endcol=1),
            block("a/note.go", 2, 2, 1, 0),
            block("a/added.go", 2, 4, 3, 0),
            block("a/x_test.go", 1, 1, 1, 0),
            args=["--diff", rev, "--summary", "summary.md"],
        ).stdout
        self.assertIn("Changed lines: 20.0 % covered (1 of 5)", out)
        self.assertEqual(
            [line.strip() for line in out.split("uncovered:\n")[1].splitlines()],
            ["a/added.go:2-4", "a/x.go:2"],
        )
        self.assertIn("<details>", (self.dir / "summary.md").read_text())

    def test_comment_only_change(self):
        self.git("init", "-q")
        self.write("x.go", "// old\ncode\n")
        self.git("add", ".")
        self.git("commit", "-qm", "base")
        self.write("x.go", "// new\ncode\n")
        out = self.run_script(block("x.go", 2, 2, 1, 0), args=["--diff", "HEAD"]).stdout
        self.assertIn("none with statements", out)

    def test_unknown_revision(self):
        self.git("init", "-q")
        for rev in ("0" * 40, "0" * 64, "nonsense"):
            with self.subTest(rev=rev):
                out = self.run_script(block("x.go", 1, 2, 1, 1), args=["--diff", rev]).stdout
                self.assertIn("unknown revision", out)


if __name__ == "__main__":
    unittest.main()
