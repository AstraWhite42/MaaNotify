# Shared by the standalone builds and the release packager.
MAANOTIFY_VERSION=${MAANOTIFY_VERSION:-dev}
if [ "$MAANOTIFY_VERSION" = dev ]; then
  numeric_version=0.0.0
else
  case "$MAANOTIFY_VERSION" in *[!a-z0-9.-]*) echo "Invalid version" >&2; exit 1 ;; esac
  number='(0|[1-9][0-9]*)'
  if ! printf '%s\n' "$MAANOTIFY_VERSION" | LC_ALL=C grep -Exq "v$number\.$number\.$number(-(alpha|beta|rc)\.[1-9][0-9]*)?"; then
    echo "Invalid version: $MAANOTIFY_VERSION" >&2
    exit 1
  fi
  numeric_version=${MAANOTIFY_VERSION#v}
  numeric_version=${numeric_version%%-*}
fi
