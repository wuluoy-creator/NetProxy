#!/usr/bin/env sh
# 功能: 按版本与构建号核对模块包，输出精确文件名并生成更新清单。
# 用法: release-packages.sh <完整版模块包> <发布标签>
set -eu
base=${1%_android_arm64.zip}
tag=$2
repo=${GITHUB_REPOSITORY:?}
test "$base" != "$1"
printf '%s\n' "$base" | grep -Eq '^NetProxy_v[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.-]+)?_[1-9][0-9]*$'
version=${base%_*}
version=${version#NetProxy_}
if [ "$tag" = nightly ]; then
  changelog="https://github.com/$repo/releases/tag/nightly"
else
  test "$version" = "$tag"
  changelog="https://raw.githubusercontent.com/$repo/refs/heads/main/docs/changelog.md"
fi
test -s "$1" || { echo "缺少模块包: $1" >&2; exit 1; }
printf '%s\n' "$1"
case "$tag" in *-*) exit 0 ;; esac
printf '{"version":"Module %s","versionCode":%s,"zipUrl":"https://github.com/%s/releases/download/%s/%s","changelog":"%s"}\n' \
  "$version" "${base##*_}" "$repo" "$tag" "$1" "$changelog" > update.json
# 旧 Lite 的 module.prop 仍使用原入口，新旧清单指向同一个 ZIP。
cp update.json update-lite.json
