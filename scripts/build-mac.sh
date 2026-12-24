#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
app="dist/MaaNotify.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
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
cat >"$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>local.maanotify.app</string>
<key>CFBundleExecutable</key><string>MaaNotify</string>
<key>CFBundleName</key><string>MaaNotify</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleIconFile</key><string>MaaNotify</string>
<key>CFBundleShortVersionString</key><string>0.1.0</string>
<key>CFBundleVersion</key><string>1</string>
<key>LSUIElement</key><true/>
</dict></plist>
PLIST
arch=$(go env GOARCH)
./scripts/build.sh darwin "$arch"
cp "dist/darwin-$arch/MaaNotify" "$app/Contents/MacOS/MaaNotify"
codesign --force --sign - "$app"
codesign --verify "$app"
