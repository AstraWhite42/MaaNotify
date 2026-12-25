#!/bin/sh
# Build a standalone executable. Defaults to the current Go target.
set -eu
cd "$(dirname "$0")/.."
. ./scripts/version.sh
os=${1:-$(go env GOOS)}
arch=${2:-$(go env GOARCH)}
case "$arch" in
  amd64|arm64) ;;
  *) echo "Unsupported architecture: $arch" >&2; exit 1 ;;
esac

flags="-s -w -X main.version=$MAANOTIFY_VERSION"
case "$os" in
  linux|darwin)
    name=MaaNotify
    ;;
  windows)
    name=MaaNotify.exe
    flags="$flags -H=windowsgui"
    # Go links .syso files from the main package directory.
    prefix="rsrc_$$"
    resource="${prefix}_windows_${arch}.syso"
    trap 'rm -f "$resource"' EXIT
    GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)" \
      go run github.com/tc-hib/go-winres@v0.3.3 simply \
        --product-name MaaNotify --original-filename MaaNotify.exe \
        --file-version "$numeric_version" --product-version "${MAANOTIFY_VERSION#v}" \
        --icon assets/MaaNotify.png --arch "$arch" --manifest none --out "$prefix"
    test -s "$resource"
    ;;
  *) echo "Unsupported OS: $os" >&2; exit 1 ;;
esac

target="dist/$os-$arch/$name"
cgo=0
if [ "$os" = darwin ]; then cgo=1; fi
CGO_ENABLED="$cgo" GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags="$flags" -o "$target" .
echo "$target"
