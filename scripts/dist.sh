#!/bin/sh
# Package the binaries built by `make cross` for a release.
# Usage: scripts/dist.sh <version> <dist-dir>
# Produces <dist-dir>/a2h_<version without v>_<os>_<arch>.tar.gz (.zip for
# Windows) and <dist-dir>/checksums.txt (sha256).
set -eu

version=${1:?version}
dist=${2:?dist dir}
ver=${version#v}
root=$(cd "$(dirname "$0")/.." && pwd)

cd "$dist"
rm -f a2h_*.tar.gz a2h_*.zip checksums.txt
for dir in bin/a2h_*_*; do
	platform=${dir#bin/a2h_}     # e.g. linux_amd64
	name="a2h_${ver}_${platform}"
	stage="stage/$name"
	rm -rf "$stage"
	mkdir -p "$stage"
	cp "$dir"/a2h* "$stage/"
	cp "$root/LICENSE" "$root/README.md" "$root/README.zh-CN.md" "$root/CHANGELOG.md" "$stage/"
	mkdir -p "$stage/docs"
	cp "$root/docs/ui.md" "$root/docs/ui.zh-CN.md" "$root/docs/contacts.md" "$root/docs/contacts.zh-CN.md" "$root/docs/records.md" "$root/docs/records.zh-CN.md" "$stage/docs/"
	cp -R "$root/skills" "$stage/skills"
	rm -f "$stage/skills/"*.go # the embed file is for the binary, not the package
	cp -R "$root/examples" "$stage/examples"
	case "$platform" in
	windows_*) (cd stage && zip -qr "../$name.zip" "$name") ;;
	*) tar -C stage -czf "$name.tar.gz" "$name" ;;
	esac
done
rm -rf stage
if command -v sha256sum >/dev/null 2>&1; then
	sha256sum a2h_*.tar.gz a2h_*.zip > checksums.txt
else
	shasum -a 256 a2h_*.tar.gz a2h_*.zip > checksums.txt
fi
ls -l a2h_* checksums.txt
