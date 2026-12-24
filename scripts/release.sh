#!/usr/bin/env bash
# Builds one docconvert release archive with the same flags as the release workflow.
#
#   scripts/release.sh <os> <arch> <version> <output-dir>
#
# <os> and <arch> are GOOS and GOARCH values. linux/arm defaults to GOARM=7.
# <output-dir> may be relative to the caller's directory.
set -euo pipefail

if [ "$#" -ne 4 ]; then
  echo "usage: $0 <os> <arch> <version> <output-dir>" >&2
  exit 2
fi

mkdir -p "$4"
# Resolve the output directory before changing to the repository root.
output_dir=$(cd "$4" && pwd)
target_os=$1
target_arch=$2
version=$3

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

name="docconvert_${version}_${target_os}_${target_arch}"
binary=docconvert
archive="$output_dir/$name.tar.gz"
case "$target_os" in
  linux | darwin) ;;
  windows)
    binary=docconvert.exe
    archive="$output_dir/$name.zip"
    ;;
  *)
    echo "unsupported os $target_os" >&2
    exit 2
    ;;
  esac

if [ "$target_arch" = arm ]; then
  export GOARM=${GOARM:-7}
else
  unset GOARM
fi

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/$name"

# minimal_fonts omits the bundled Office and OFD font sets. The command reads
# a system font or the font given with -font.
CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go build -trimpath -tags minimal_fonts \
  -ldflags "-s -w -X main.version=$version" \
  -o "$stage/$name/$binary" ./cmd/docconvert
cp LICENSE "$stage/$name/LICENSE"

(
  cd "$stage"
  if [ "$target_os" = windows ]; then
    # GitHub runners ship zip. Fall back to Python's zipfile for local builds.
    if command -v zip >/dev/null 2>&1; then
      zip -q -r "$archive" "$name"
    else
      python3 -m zipfile -c "$archive" "$name"
    fi
  else
    tar -czf "$archive" "$name"
  fi
)
echo "$archive"
