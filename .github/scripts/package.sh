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
archive="$archive_dir/hakolink-v$version-desktop-$target"

require_file() {
  if [[ ! -s "$1" || ! -f "$1" ]]; then
    printf 'Missing or empty desktop package file: %s\n' "$1" >&2
    exit 1
  fi
}

case "$target_os" in
  darwin)
    require_file "$build_dir/HakoLink.app/Contents/Info.plist"
    require_file "$build_dir/HakoLink.app/Contents/MacOS/hakolink"
    require_file "$build_dir/HakoLink.app/Contents/Resources/HakoLink.icns"
    for language in en ja zh-Hans; do
      require_file "$build_dir/HakoLink.app/Contents/Resources/$language.lproj/InfoPlist.strings"
    done
    ditto -c -k --keepParent --norsrc "$build_dir/HakoLink.app" "$archive.zip"
    ;;
  linux)
    require_file "$build_dir/hakolink-desktop"
    require_file "$build_dir/share/applications/hakolink-desktop.desktop"
    require_file "$build_dir/share/icons/hicolor/scalable/apps/hakolink-desktop.svg"
    require_file "$build_dir/share/icons/hicolor/48x48/apps/hakolink-desktop.png"
    COPYFILE_DISABLE=1 tar -czf "$archive.tar.gz" -C "$build_dir" hakolink-desktop share
    ;;
  windows)
    require_file "rsrc_windows_$target_arch.syso"
    require_file "$build_dir/hakolink-desktop.exe"
    zip -q -j "$archive.zip" "$build_dir/hakolink-desktop.exe"
    ;;
  *)
    printf 'Unsupported desktop package platform: %s\n' "$target" >&2
    exit 1
    ;;
esac
