#!/usr/bin/env sh
# 文件: .github/scripts/publish-nightly.sh
# 功能: 发布已验证的 Android 模块开发包，保留同一个 nightly Release
# 用法: publish-nightly.sh <模块包文件名> <发布说明>
# 依赖: GitHub CLI、mktemp、GITHUB_REPOSITORY、GITHUB_SHA、GH_TOKEN

set -eu

module="$1"
notes="$2"
test -s "$notes"

repo="${GITHUB_REPOSITORY:?}"
commit="${GITHUB_SHA:?}"
tag=nightly
title="NetProxy 测试版"

sh "$(dirname "$0")/release-packages.sh" "$module" "$tag" >/dev/null

lookup_error=$(mktemp)
trap 'rm -f "$lookup_error"' EXIT
# gh 的 JSON 错误正文可能没有换行，只从 stderr 判断 HTTP 状态。
if assets=$(gh api "repos/$repo/releases/tags/$tag" --jq '
  if .immutable or .draft or (.prerelease | not) then error("不是可更新的 nightly 预发布")
  else .assets[] | select(.state == "uploaded") | .name end' 2>"$lookup_error"); then
  # nightly 标签只用作固定下载入口，不随构建推送；实际源码由发布说明标明。
  # 模块文件名按版本和提交计数生成，但同一次提交重试时可能与旧附件同名；必须覆盖，不能只更新说明。
  gh release upload "$tag" "$module" --clobber --repo "$repo"
  gh release upload "$tag" update.json update-lite.json --clobber --repo "$repo"
  gh release edit "$tag" --title "$title" --notes-file "$notes" --repo "$repo"

  # 只移除旧模块 ZIP；保留既有桌面附件和其他资产。
  while IFS= read -r asset; do
    if [ "$asset" != "$module" ] && printf '%s\n' "$asset" | grep -Eq '^NetProxy_v[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.-]+)?_[0-9]+(_android_arm64(_lite)?)?\.zip$'; then
      gh release delete-asset "$tag" "$asset" --yes --repo "$repo"
    fi
  done <<EOF
$assets
EOF
elif grep -Eq '^gh: .*\(HTTP 404\)$' "$lookup_error"; then
  gh release create "$tag" --target "$commit" --prerelease --latest=false --title "$title" --notes-file "$notes" --repo "$repo" "$module" update.json update-lite.json
else
  cat "$lookup_error" >&2
  exit 1
fi
