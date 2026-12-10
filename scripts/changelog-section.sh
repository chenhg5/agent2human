#!/bin/sh
# Print the CHANGELOG.md section for a version (the lines after
# "## <version>" up to the next "## "), for the GitHub Release body.
# Exits 1 if CHANGELOG.md has no such section or it is empty, so a release
# cannot go out without notes.
# Usage: scripts/changelog-section.sh v0.1.0 [CHANGELOG.md]
set -eu
version=${1:?version}
file=${2:-CHANGELOG.md}
section=$(awk -v v="## $version" '
	$0 == v { found = 1; next }
	found && /^## / { exit }
	found { print }
' "$file")
if [ -z "$(printf '%s' "$section" | tr -d '[:space:]')" ]; then
	echo "no \"## $version\" section in $file" >&2
	exit 1
fi
printf '%s\n' "$section" | sed -e '/./,$!d'
