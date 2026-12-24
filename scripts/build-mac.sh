#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
. ./scripts/version.sh
build=${GITHUB_RUN_NUMBER:-1}
case "$build" in *[!0-9]*) echo "Invalid build number" >&2; exit 1 ;; esac
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
app="$work/MaaNotify.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
setdir="$work/MaaNotify.iconset"
mkdir -p "$setdir"
for n in 16 32 128 256 512; do
 for scale in 1 2; do
  suffix=""
  if [ "$scale" = 2 ]; then suffix="@2x"; fi
  size=$((n * scale))
  sips -s format png assets/MaaNotify-macOS.png -z "$size" "$size" --out "$setdir/icon_${n}x${n}$suffix.png" >/dev/null
 done
done
iconutil -c icns "$setdir" -o "$app/Contents/Resources/MaaNotify.icns"
cat >"$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>org.sourcepowered.maanotify</string>
<key>CFBundleExecutable</key><string>MaaNotify</string>
<key>CFBundleName</key><string>MaaNotify</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleIconFile</key><string>MaaNotify</string>
<key>CFBundleShortVersionString</key><string>$numeric_version</string>
<key>CFBundleVersion</key><string>$build</string>
<key>LSUIElement</key><true/>
</dict></plist>
PLIST
./scripts/build.sh darwin amd64
./scripts/build.sh darwin arm64
bin="$app/Contents/MacOS/MaaNotify"
lipo -create dist/darwin-amd64/MaaNotify dist/darwin-arm64/MaaNotify -output "$bin"
case "$(lipo -archs "$bin")" in
  "x86_64 arm64"|"arm64 x86_64") ;;
  *) echo "Expected a universal macOS executable" >&2; exit 1 ;;
esac
plutil -lint "$app/Contents/Info.plist"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
test "$("$bin" --version)" = "MaaNotify $MAANOTIFY_VERSION"
ditto "$app" dist/MaaNotify.app
codesign --verify --strict dist/MaaNotify.app
