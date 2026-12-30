#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

APP_NAME="LanBeam"
OUT_DIR="output"
VER_LDFLAGS=""
if [[ -n "${VERSION:-}" ]]; then
  VER_LDFLAGS=" -X main.appVersion=${VERSION}"
fi

if ! command -v go >/dev/null 2>&1; then
  echo "[错误] 未检测到 Go 环境，请先安装 Go 1.22+ 并加入 PATH。" >&2
  echo "下载地址: https://go.dev/dl/" >&2
  exit 1
fi

print_size() {
  local file="$1"
  local size
  if size=$(stat -c%s "$file" 2>/dev/null); then
    :
  elif size=$(stat -f%z "$file" 2>/dev/null); then
    :
  else
    size="?"
  fi
  echo "     OK (${size} bytes) : ${file}"
}

gen_win_syso() {
  echo "[图标] 生成 Windows COFF 图标资源 (.syso)..."
  go run ./cmd/release-helper syso --arch all --out-dir .
}

clean_win_syso() {
  rm -f resource_windows_amd64.syso resource_windows_arm64.syso
}

clean_tmp_go() {
  local f
  for f in *_tmp.go tmp_*.go; do
    [[ -f "$f" ]] || continue
    echo "[清理] 移除根目录残留临时 Go 文件: $f"
    rm -f -- "$f"
  done
}

clean_tmp_go

do_build() {
  mkdir -p "$OUT_DIR"
  local ext=""
  local ldflags="-s -w${VER_LDFLAGS}"
  local host_os
  host_os="$(go env GOOS)"
  if [[ "$host_os" == "windows" ]]; then
    ext=".exe"
    ldflags="-s -w -H=windowsgui${VER_LDFLAGS}"
    trap clean_win_syso EXIT
    gen_win_syso
  fi
  local target="${OUT_DIR}/${APP_NAME}${ext}"
  echo "[构建] 正在编译当前平台二进制 (${host_os}/$(go env GOARCH))..."
  CGO_ENABLED=0 go build -trimpath -ldflags "$ldflags" -o "$target" .
  if [[ "$host_os" == "windows" ]]; then
    clean_win_syso
    trap - EXIT
  fi
  print_size "$target"
}

cross_build() {
  local os="$1"
  local arch="$2"
  local target="$3"
  local ldflags="${4:--s -w}"
  mkdir -p "$(dirname "$target")"
  echo "  -> ${os}/${arch} : ${target}"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$ldflags" -o "$target" .
  print_size "$target"
}

do_all() {
  trap clean_win_syso EXIT
  gen_win_syso
  echo "[构建] 正在交叉编译全平台二进制 (6 个目标，零 CGO)..."
  cross_build windows amd64 "${OUT_DIR}/windows-amd64/${APP_NAME}.exe" "-s -w -H=windowsgui${VER_LDFLAGS}"
  cross_build windows arm64 "${OUT_DIR}/windows-arm64/${APP_NAME}.exe" "-s -w -H=windowsgui${VER_LDFLAGS}"
  cross_build linux amd64 "${OUT_DIR}/linux-amd64/${APP_NAME}" "-s -w${VER_LDFLAGS}"
  cross_build linux arm64 "${OUT_DIR}/linux-arm64/${APP_NAME}" "-s -w${VER_LDFLAGS}"
  cross_build darwin amd64 "${OUT_DIR}/darwin-amd64/${APP_NAME}" "-s -w${VER_LDFLAGS}"
  cross_build darwin arm64 "${OUT_DIR}/darwin-arm64/${APP_NAME}" "-s -w${VER_LDFLAGS}"
  clean_win_syso
  trap - EXIT
  echo "[完成] 全部二进制已输出至 ${OUT_DIR}/ 目录。"
}

do_dev() {
  if [[ $# -eq 0 ]]; then
    echo "[开发] 启动 LanBeam (默认桌面模式)..."
    go run .
  else
    echo "[开发] 运行: go run . $*"
    go run . "$@"
  fi
}

do_check() {
  echo "[门禁] 运行 scripts/check.sh ..."
  bash scripts/check.sh
}

do_test() {
  echo "[测试] 运行全仓测试..."
  go test -v -race ./...
}

do_fmt() {
  echo "[格式] 运行 gofmt ..."
  gofmt -w .
}

do_clean() {
  if [[ -d "$OUT_DIR" ]]; then
    echo "[清理] 删除 ${OUT_DIR}/ ..."
    rm -rf "$OUT_DIR"
  fi
  echo "[完成] 清理结束。"
}

show_help() {
  cat <<EOF
用法: ./scripts/build.sh [命令] [附加参数]
  无参数    交互菜单（非交互终端默认执行 build）
  build     编译当前平台二进制 (${OUT_DIR}/${APP_NAME})
  all       交叉编译 Win GUI/Mac/Linux (amd64+arm64)
  dev [...] 启动本地开发 (默认: go run .)
  check     运行一键门禁 (scripts/check.sh)
  test      运行全部单元测试（含 -race）
  fmt       格式化代码 (gofmt -w .)
  clean     清理 ${OUT_DIR}/ 目录
EOF
}

if [[ $# -eq 0 ]]; then
  if [[ -t 0 ]]; then
    echo "====================================================="
    echo "  LanBeam 跨平台开发与构建脚本 ($(uname -s))"
    echo "====================================================="
    echo "  [1] 编译当前平台二进制 (${OUT_DIR}/${APP_NAME}) [默认回车]"
    echo "  [2] 交叉编译全平台二进制 (Win GUI / Mac / Linux amd64+arm64)"
    echo "  [3] 启动本地开发服务 (go run .)"
    echo "  [4] 运行一键门禁 (scripts/check.sh)"
    echo "  [5] 运行全部自动化测试 (go test -v -race ./...)"
    echo "  [6] 格式化代码 (gofmt -w .)"
    echo "  [7] 清理构建产物 (${OUT_DIR}/)"
    echo "  [0] 退出"
    echo "====================================================="
    read -r -p "请选择操作 [1]: " choice
    choice="${choice:-1}"
    case "$choice" in
      1) do_build ;;
      2) do_all ;;
      3) do_dev ;;
      4) do_check ;;
      5) do_test ;;
      6) do_fmt ;;
      7) do_clean ;;
      0) exit 0 ;;
      *) echo "[提示] 无效选择: $choice" >&2; exit 1 ;;
    esac
  else
    do_build
  fi
  exit 0
fi

action="$1"
shift
case "$action" in
  build) do_build ;;
  all) do_all ;;
  dev) do_dev "$@" ;;
  check) do_check ;;
  test) do_test ;;
  fmt) do_fmt ;;
  clean) do_clean ;;
  help|-h|--help) show_help ;;
  *)
    echo "[错误] 未知命令: $action" >&2
    show_help >&2
    exit 1
    ;;
esac
