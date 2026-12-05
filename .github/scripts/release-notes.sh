#!/usr/bin/env bash
# Prints the CHANGELOG.md section for a version, for the GitHub release notes.
#
#   release-notes.sh <version> [changelog]
#
# Looks for "## [<version>]" and prints up to the next "## [" heading. If there
# is none it falls back to "## [Unreleased]", and if that is missing too it
# prints a one-line note, so a release is never blocked by a missing entry.
set -euo pipefail
version="${1:?usage: release-notes.sh <version> [changelog]}"
file="${2:-$(dirname "$0")/../../CHANGELOG.md}"

section() {
  awk -v want="$1" '
    index($0, "## [" want "]") == 1 { on = 1; next }
    on && index($0, "## [") == 1     { exit }
    on                               { print }
  ' "$file"
}

notes="$(section "$version")"
[ -z "${notes//[[:space:]]/}" ] && notes="$(section "Unreleased")"
if [ -z "${notes//[[:space:]]/}" ]; then
  echo "Release ${version}. See CHANGELOG.md for details."
else
  printf '%s\n' "$notes" | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}'
fi
