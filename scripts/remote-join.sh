#!/usr/bin/env bash
# Invoked by a2h remote invite create. The invite arrives on stdin.
set +x
set -euo pipefail
umask 077

version=${1:-}
target=${2:-both}
if [[ ! "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  printf 'Expected an a2h release tag such as v1.0.0.\n' >&2
  exit 2
fi
case "$target" in
  both|codex|claude) ;;
  *) printf 'Expected a skill target of both, codex or claude.\n' >&2; exit 2 ;;
esac

bin="$HOME/.local/bin/a2h"
if ! "$bin" remote join --help </dev/null >/dev/null 2>&1; then
  existing=$(command -v a2h || true)
  if [[ -n "$existing" ]] && "$existing" remote join --help </dev/null >/dev/null 2>&1; then
    bin=$existing
  else
    case "$(uname -s)" in
      Linux) os=linux ;;
      Darwin) os=darwin ;;
      *) printf 'Run this command in Linux, WSL or macOS.\n' >&2; exit 2 ;;
    esac
    case "$(uname -m)" in
      x86_64|amd64) arch=amd64 ;;
      arm64|aarch64) arch=arm64 ;;
      *) printf 'This CPU is unsupported by the a2h release.\n' >&2; exit 2 ;;
    esac
    package=a2h_${version#v}_${os}_${arch}
    base=https://github.com/chenhg5/agent2human/releases/download/$version
    work=$(mktemp -d)
    staged=
    trap 'rm -rf -- "$work"; if [[ -n "$staged" ]]; then rm -f -- "$staged"; fi' EXIT
    curl -fsSL "$base/$package.tar.gz" -o "$work/$package.tar.gz" </dev/null
    curl -fsSL "$base/checksums.txt" -o "$work/checksums.txt" </dev/null
    (
      cd "$work"
      awk -v archive="$package.tar.gz" '$2==archive {print; found=1} END {if (!found) exit 1}' checksums.txt > checksum
      if command -v sha256sum >/dev/null 2>&1; then
        sha256sum -c checksum >&2
      else
        shasum -a 256 -c checksum >&2
      fi
      tar -xzf "$package.tar.gz" "$package/a2h"
    )
    "$work/$package/a2h" remote join --help </dev/null >/dev/null
    mkdir -p "$(dirname "$bin")"
    staged=$(mktemp "$(dirname "$bin")/.a2h.XXXXXXXX")
    install -m 0755 "$work/$package/a2h" "$staged"
    mv -f -- "$staged" "$bin"
    staged=
  fi
fi

"$bin" remote join --target "$target"
if [[ "$(command -v a2h || true)" != "$bin" ]]; then
  printf 'Use %s, or put its directory first on PATH.\n' "$bin" >&2
fi
