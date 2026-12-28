#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 4 ]]; then
  printf 'Usage from the repository root: %s GOOS GOARCH DIST ARCHIVE_DIR\n' "$0" >&2
  exit 1
fi

target_os=$1
target_arch=$2
target="$target_os-$target_arch"
build_dir="$3/$target"
archive_dir=$4

if ! read -r version _ < internal/buildinfo/VERSION || [[ ! "$version" =~ ^[0-9A-Za-z.+-]+$ ]]; then
  printf 'Missing or invalid version in internal/buildinfo/VERSION\n' >&2
  exit 1
fi

mkdir -p "$archive_dir"
desktop="$archive_dir/hakolink-v$version-$target"
cli="$archive_dir/hako-v$version-$target"

require_file() {
  if [[ ! -s "$1" || ! -f "$1" ]]; then
    printf 'Missing or empty package file: %s\n' "$1" >&2
    exit 1
  fi
}

# Older CLI builds also used the name hakolink. Verify both entry points.
require_binary() {
  require_file "$1"
  if ! go version -m "$1" | awk -v path="$2" -v os="$target_os" -v arch="$target_arch" '
    $1 == "path" && $2 == path { entry = 1 }
    $2 == "GOOS=" os { platform = 1 }
    $2 == "GOARCH=" arch { cpu = 1 }
    END { exit !(entry && platform && cpu) }
  '; then
    printf 'Expected %s built for %s in %s\n' "$2" "$target" "$1" >&2
    exit 1
  fi
}

case "$target_os" in
  darwin)
    require_binary "$build_dir/hako" hakolink/cmd/hako
    require_binary "$build_dir/HakoLink.app/Contents/MacOS/hakolink" hakolink
    require_file "$build_dir/HakoLink.app/Contents/Info.plist"
    require_file "$build_dir/HakoLink.app/Contents/Resources/HakoLink.icns"
    ditto -c -k --keepParent --norsrc "$build_dir/HakoLink.app" "$desktop.zip"
    COPYFILE_DISABLE=1 tar -czf "$cli.tar.gz" -C "$build_dir" hako
    ;;
  linux)
    require_binary "$build_dir/hako" hakolink/cmd/hako
    require_binary "$build_dir/hakolink" hakolink
    resources=(
      share/applications/hakolink.desktop
      share/icons/hicolor/scalable/apps/hakolink.svg
      share/icons/hicolor/48x48/apps/hakolink.png
    )
    for resource in "${resources[@]}"; do
      require_file "$build_dir/$resource"
    done
    COPYFILE_DISABLE=1 tar -czf "$desktop.tar.gz" -C "$build_dir" hakolink "${resources[@]}"
    COPYFILE_DISABLE=1 tar -czf "$cli.tar.gz" -C "$build_dir" hako
    ;;
  windows)
    require_file "rsrc_windows_$target_arch.syso"
    require_binary "$build_dir/hako.exe" hakolink/cmd/hako
    require_binary "$build_dir/hakolink.exe" hakolink
    zip -q -j - "$build_dir/hakolink.exe" > "$desktop.zip"
    zip -q -j - "$build_dir/hako.exe" > "$cli.zip"
    ;;
  *)
    printf 'Unsupported package platform: %s\n' "$target" >&2
    exit 1
    ;;
esac
