#!/bin/sh
# Try a built program in a new repository: smoke.sh <absolute path of shall> <new directory>
set -eu
export GIT_AUTHOR_NAME=Test GIT_AUTHOR_EMAIL=test@example.org
export GIT_COMMITTER_NAME=Test GIT_COMMITTER_EMAIL=test@example.org
mkdir -p "$2" && cd "$2"
"$1" --version
"$1" init
"$1" new --text "It works." -m "First requirement"
"$1" check --history && "$1" list
