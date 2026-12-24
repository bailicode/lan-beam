#!/usr/bin/env bash
set -euo pipefail

VERSION="1.1.0"
ARCH="all"
OUT_DIR="dist"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version) VERSION="$2"; shift 2 ;;
    --arch) ARCH="$2"; shift 2 ;;
    --out-dir) OUT_DIR="$2"; shift 2 ;;
    *) echo "Unknown argument: $1" >&2; exit 1 ;;
  esac
done

VERSION="${VERSION#v}"
if [[ -z "$VERSION" ]]; then
  echo "Version cannot be empty" >&2
  exit 1
fi

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$REPO_ROOT"
mkdir -p "$OUT_DIR"
OUT_DIR_ABS="$(cd "$OUT_DIR" && pwd)"

STAGE_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/lanbeam-mac-pkg.XXXXXX")"
trap 'rm -rf "$STAGE_ROOT"' EXIT

ICNS_PATH="${STAGE_ROOT}/AppIcon.icns"
echo "==> [macOS] Generating AppIcon.icns from lanbeam.ico..."
go run ./cmd/release-helper icns \
  --ico "${REPO_ROOT}/internal/desktop/assets/lanbeam.ico" \
  --out "$ICNS_PATH"

build_arch() {
  local arch="$1"
  local goarch="$2"
  local work="${STAGE_ROOT}/${arch}"
  local app_dir="${work}/LanBeam.app"
  local macos_dir="${app_dir}/Contents/MacOS"
  local res_dir="${app_dir}/Contents/Resources"
  mkdir -p "$macos_dir" "$res_dir"

  echo "==> [macOS/${arch}] Building LanBeam v${VERSION} (zero CGO)..."
  CGO_ENABLED=0 GOOS=darwin GOARCH="$goarch" go build \
    -trimpath \
    -ldflags "-s -w -X main.appVersion=${VERSION}" \
    -o "${macos_dir}/LanBeam" .
  chmod 0755 "${macos_dir}/LanBeam"

  cp "$ICNS_PATH" "${res_dir}/AppIcon.icns"
  sed "s/__VERSION__/${VERSION}/g" "${REPO_ROOT}/packaging/macos/Info.plist.tmpl" > "${app_dir}/Contents/Info.plist"

  if command -v codesign >/dev/null 2>&1; then
    echo "==> [macOS/${arch}] Applying ad-hoc code signature..."
    codesign --force --deep --sign - "$app_dir"
  fi

  local dmg_path="${OUT_DIR_ABS}/LanBeam-${VERSION}-darwin-${arch}.dmg"
  if command -v hdiutil >/dev/null 2>&1; then
    local dmg_stage="${work}/dmg-stage"
    mkdir -p "$dmg_stage"
    cp -R "$app_dir" "${dmg_stage}/LanBeam.app"
    ln -s /Applications "${dmg_stage}/Applications"
    echo "==> [macOS/${arch}] Creating DMG: ${dmg_path}"
    hdiutil create -volname "LanBeam" -srcfolder "$dmg_stage" -ov -format UDZO "$dmg_path"
  else
    echo "ERROR: hdiutil not available; macOS DMG packaging must run on macOS." >&2
    exit 1
  fi

  local portable_name="LanBeam-${VERSION}-darwin-${arch}-Portable"
  local portable_zip="${OUT_DIR_ABS}/${portable_name}.zip"
  echo "==> [macOS/${arch}] Creating Portable ZIP: ${portable_zip}"
  if command -v ditto >/dev/null 2>&1; then
    local p_stage="${work}/${portable_name}"
    mkdir -p "$p_stage"
    cp -R "$app_dir" "${p_stage}/LanBeam.app"
    cat > "${p_stage}/LanBeam.portable" <<'EOF'
# Keep this file next to LanBeam.app to enable Portable Mode.
# 保留此文件在 LanBeam.app 同级目录即可启用便携模式：
# 配置与缓存将保存在旁边的 data/ 目录中，不在系统目录留痕。
# このファイルを LanBeam.app と同じフォルダに置くとポータブルモードが有効になります：
# 設定とキャッシュは隣の data/ フォルダに保存され、システム領域には書き込みません。
EOF
    cp "${REPO_ROOT}/LICENSE" "${p_stage}/LICENSE"
    cat > "${p_stage}/README-Portable.txt" <<'EOF'
LanBeam Portable Mode (macOS) / 便携绿色版说明 / ポータブル版ガイド
=================================================================
1. Keep LanBeam.portable next to LanBeam.app; config.json will be stored in ./data/.
2. If Gatekeeper blocks first launch, run: xattr -cr LanBeam.app

中文说明：
1. 保持 LanBeam.portable 与 LanBeam.app 位于同一目录，配置 (config.json) 将保存在 ./data/。
2. 若首次启动被 Gatekeeper 拦截，请执行：xattr -cr LanBeam.app

日本語ガイド：
1. LanBeam.portable を LanBeam.app と同じフォルダに置くと、設定 (config.json) は ./data/ に保存されます。
2. 初回起動時に Gatekeeper でブロックされた場合は次を実行してください：xattr -cr LanBeam.app
EOF
    ditto -c -k --sequesterRsrc --keepParent "$p_stage" "$portable_zip"
  else
    go run ./cmd/release-helper portable \
      --os darwin \
      --arch "$arch" \
      --version "$VERSION" \
      --app-dir "$app_dir" \
      --license "${REPO_ROOT}/LICENSE" \
      --out-dir "$OUT_DIR_ABS"
  fi
}

if [[ "$ARCH" == "all" || "$ARCH" == "x64" ]]; then
  build_arch "x64" "amd64"
fi
if [[ "$ARCH" == "all" || "$ARCH" == "arm64" ]]; then
  build_arch "arm64" "arm64"
fi

echo "==> macOS artifacts generated in ${OUT_DIR_ABS}"
ls -lh "${OUT_DIR_ABS}"/LanBeam-"${VERSION}"-darwin-*
