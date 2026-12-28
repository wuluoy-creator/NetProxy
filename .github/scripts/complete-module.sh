#!/usr/bin/env sh
# 文件: .github/scripts/complete-module.sh
# 功能: 不重新压缩核心，将 Android 平台 DEX 和 Web 面板追加到模块 ZIP。
# 用法: sh .github/scripts/complete-module.sh <模块包> <classes.dex> <Web 产物目录>
# 依赖: POSIX sh、7z、dirname、basename

set -eu

test "$#" -eq 3
module="$(CDPATH= cd -- "$(dirname -- "$1")" && pwd)/$(basename -- "$1")"
test -s "$module"
test -s "$2"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT HUP INT TERM
mkdir "$stage/bin"
cp "$2" "$stage/bin/android-platform.dex"
sh "$(dirname -- "$0")/stage-web-panel.sh" "$3" "$stage/webroot"
(
  cd "$stage"
  7z a -tzip -mx=0 "$module" bin/android-platform.dex
  7z a -tzip -mm=XZ:d=64m -mx=9 "$module" webroot
)
7z t "$module"
