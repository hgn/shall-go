#!/bin/sh
# Print the section of a version in CHANGELOG.md, for example: scripts/release-notes.sh v0.1.2
set -eu
notes=$(awk -v version="${1#v}" '
	/^## / { inside = ($2 == version); next }
	inside
' "$(dirname "$0")/../CHANGELOG.md")
[ -n "$notes" ] || { echo "CHANGELOG.md has no section ${1#v}" >&2; exit 1; }
printf '%s\n' "$notes"
