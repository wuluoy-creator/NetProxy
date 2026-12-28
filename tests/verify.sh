#!/usr/bin/env sh
# 文件: tests/verify.sh
# 功能: 按范围编排 NetProxy 本地开发与发布前验证。
# 用法: sh tests/verify.sh <quick|android|web|docs|full>
# 依赖: 对应范围的 Go、Node.js、npm、Gradle、POSIX sh、7z、file、grep、sed

set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
RUN_QUICK=0
RUN_ANDROID=0
RUN_WEB=0
RUN_DOCS=0

usage() {
  cat <<'EOF'
用法: sh tests/verify.sh <范围>...

范围:
  quick    Go、Shell 契约与工作流脚本检查
  android  Android 平台单元测试与 DEX 构建
  web      Web 测试编译与生产构建（需要 Node.js 与 wasm-opt）
  docs     文档内容、契约与单元测试
  full     执行全部范围

EOF
}

run_quick() {
  printf '%s\n' '==> 执行核心验证'
  sh "$ROOT/tests/ci_verify.sh"
}

run_android() {
  printf '%s\n' '==> 验证 Android 平台 DEX'
  (
    cd "$ROOT/src/manager"
    ./gradlew :android-platform:assembleDex --build-cache --parallel --no-daemon
  )
}

run_web() {
  printf '%s\n' '==> 验证 Web 生产构建'
  (
    cd "$ROOT/src/manager"
    ./gradlew :shared:compileTestKotlinWasmJs :web:wasmJsBrowserDistribution --build-cache --parallel --no-daemon
  )
}

run_docs() {
  printf '%s\n' '==> 检查文档内容与契约'
  (
    cd "$ROOT/docs"
    npm ci --no-audit --no-fund
    npm run check
  )
}

[ "$#" -gt 0 ] || {
  usage >&2
  exit 2
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    quick) RUN_QUICK=1 ;;
    android) RUN_ANDROID=1 ;;
    web) RUN_WEB=1 ;;
    docs) RUN_DOCS=1 ;;
    full|all)
      RUN_QUICK=1
      RUN_ANDROID=1
      RUN_WEB=1
      RUN_DOCS=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      printf '%s\n' "未知验证范围: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done

[ "$RUN_QUICK" = 0 ] || run_quick
[ "$RUN_ANDROID" = 0 ] || run_android
[ "$RUN_WEB" = 0 ] || run_web
[ "$RUN_DOCS" = 0 ] || run_docs

git -C "$ROOT" diff --check
printf '%s\n' '验证通过'
