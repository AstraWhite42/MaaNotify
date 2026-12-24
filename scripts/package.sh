#!/bin/sh
# Build the complete desktop release on macOS without accessing GitHub Releases.
set -eu
cd "$(dirname "$0")/.."
if [ "$#" -ne 1 ] || [ -z "$1" ] || [ "$1" = dev ]; then
  echo "Usage: ./scripts/package.sh vX.Y.Z[-beta.N]" >&2
  exit 1
fi
export MAANOTIFY_VERSION="$1"
. ./scripts/version.sh
tag=$MAANOTIFY_VERSION
prefix="MaaNotify-$tag"
mkdir -p dist/release
work=$(mktemp -d dist/release/.build.XXXXXXXX)
trap 'rm -rf "$work"' EXIT
out="$work/assets"
mkdir "$out"

awk -v tag="$tag" '
  /^## / { active = ($2 == tag); if (active) count++; next }
  active { print; if (NF) content = 1 }
  END { if (count != 1 || !content) exit 1 }
' CHANGELOG.md > "$work/notes.md" || {
  echo "Expected one non-empty CHANGELOG.md section for $tag" >&2
  exit 1
}

./scripts/build-mac.sh
mkdir "$work/mac"
cp LICENSE THIRD_PARTY_NOTICES.txt web/icons/NOTICE.txt "$work/mac/"
ditto dist/MaaNotify.app "$work/mac/MaaNotify.app"
mac="$out/$prefix-macos-universal.zip"
ditto -c -k --norsrc "$work/mac" "$mac"
ditto -x -k "$mac" "$work/check"
app="$work/check/MaaNotify.app"
codesign --verify --strict "$app"
test "$(plutil -extract CFBundleIdentifier raw "$app/Contents/Info.plist")" = org.sourcepowered.maanotify
test "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")" = "$numeric_version"
test "$("$app/Contents/MacOS/MaaNotify" --version)" = "MaaNotify $tag"

for arch in amd64 arm64; do
  label=$arch
  if [ "$arch" = amd64 ]; then label=x64; fi
  ./scripts/build.sh windows "$arch"
  win="$out/$prefix-windows-$label.zip"
  zip -jq "$win" "dist/windows-$arch/MaaNotify.exe" LICENSE THIRD_PARTY_NOTICES.txt web/icons/NOTICE.txt
  unzip -tq "$win"

  ./scripts/build.sh linux "$arch"
  linux="$out/$prefix-linux-$label.tar.gz"
  COPYFILE_DISABLE=1 tar -czf "$linux" LICENSE THIRD_PARTY_NOTICES.txt web/icons/NOTICE.txt \
    -C "dist/linux-$arch" MaaNotify
  tar -xOf "$linux" MaaNotify | cmp - "dist/linux-$arch/MaaNotify"
done

(
  cd "$out"
  shasum -a 256 MaaNotify-*.zip MaaNotify-*.tar.gz > SHA256SUMS
  shasum -a 256 -c SHA256SUMS
)
dest="dist/release/$tag"
mkdir -p "$dest/assets"
mv "$out"/* "$dest/assets/"
mv "$work/notes.md" "$dest/"
echo "$dest"
