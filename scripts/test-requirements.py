#!/usr/bin/env python3
"""Tests of requirements.py, run on a made-up tree."""

import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().with_name("requirements.py")
A, B, C, D, E = (letter * 16 for letter in "ghjkm")


def anchor(ident):
    return f"{ident}:{'0' * 64}"


GO = f"""package a

// table anchor {anchor(C)}
var table = `
}}
`

// TestDoc checks {anchor(A)}
func TestDoc(t *testing.T) {{
    s := "}}"
    _ = `
}}
` // {anchor(B)}
}}

func helper() {{
    // {anchor(D)}
}}
"""


class RequirementsTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.dir = Path(temporary.name)
        requirements = [
            {"id": f"req-{i}", "group": ["x"], "status": "active", "content": {"text": "a | <b>"}}
            for i in (E, D, C, B, A)
        ]
        self.write("internal/a/a_test.go", GO)
        self.write("tests/cases/x/one.toml", f'checks = ["{anchor(A)}"]\n')
        self.write("tests/scenarios/team.py", f'X = "{anchor(B)}"\n')
        self.write("scripts/untested.toml", f'{E} = "a goal"\n')
        self.write("requirements/list.json", json.dumps({"requirements": requirements}))
        self.write("shall", f"#!{sys.executable}\nprint(open('list.json').read())\n")
        (self.dir / "shall").chmod(0o755)
        shutil.copy(SCRIPT, self.dir / "scripts")

    def write(self, name, text):
        path = self.dir / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def run_script(self, *args, status=0):
        done = subprocess.run(
            [sys.executable, self.dir / "scripts/requirements.py", "./shall", *args],
            check=False,
            cwd=self.dir,
            capture_output=True,
            encoding="utf-8",
        )
        self.assertEqual(done.returncode, status, done.stderr)
        return done

    def row(self, ident):
        lines = (self.dir / "coverage.md").read_text(encoding="utf-8").splitlines()
        return [line for line in lines if line.startswith(f"| `req-{ident[:8]}`")][-1]

    def test_anchors_belong_to_functions_or_files(self):
        self.run_script()
        text = "a \\| \\<b>"
        self.assertEqual(self.row(A), f"| `req-{A[:8]}` | {text} | TestDoc | x/one |  |")
        self.assertEqual(self.row(B), f"| `req-{B[:8]}` | {text} | TestDoc |  | team |")
        self.assertIn("| a_test.go |", self.row(C))
        self.assertIn("| a_test.go |", self.row(D))
        self.assertIn("not tested: a goal", self.row(E))

    def test_requirement_without_test_and_reason_is_listed_first(self):
        self.write("scripts/untested.toml", "")
        self.run_script()
        text = (self.dir / "coverage.md").read_text(encoding="utf-8")
        first = text.split("\n## ")[1]
        self.assertTrue(first.startswith("Without a test and a reason"))
        self.assertIn(f"req-{E[:8]}", first)

    def test_outdated_reasons_are_errors(self):
        for ident, why in ((A, "tested"), ("n" * 16, "not an active requirement")):
            with self.subTest(why):
                self.write("scripts/untested.toml", f'{ident} = "r"\n')
                done = self.run_script(status=1)
                self.assertIn(f"{ident}: {why}", done.stderr)
                self.assertFalse((self.dir / "coverage.md").exists())

    def test_check(self):
        self.assertIn("make coverage.md", self.run_script("--check", status=1).stderr)
        self.assertFalse((self.dir / "coverage.md").exists())
        self.run_script()
        self.run_script("--check")
        self.write("coverage.md", "old\n")
        self.run_script("--check", status=1)
        self.assertEqual((self.dir / "coverage.md").read_text(), "old\n")

    def test_unreadable_input(self):
        self.write("tests/cases/x/one.toml", "checks = [\n")
        self.assertIn("one.toml", self.run_script(status=2).stderr)


if __name__ == "__main__":
    unittest.main()
