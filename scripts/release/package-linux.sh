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

if ! command -v nfpm >/dev/null 2>&1; then
  echo "ERROR: nfpm not found. Install with: go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.41.2" >&2
  exit 1
fi

STAGE_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/lanbeam-linux-pkg.XXXXXX")"
trap 'rm -rf "$STAGE_ROOT"' EXIT

build_arch() {
  local arch="$1"
  local goarch="$2"
  local work="${STAGE_ROOT}/${arch}"
  mkdir -p "$work"
  local bin_path="${work}/LanBeam"

  echo "==> [Linux/${arch}] Building LanBeam v${VERSION} (zero CGO)..."
  CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" go build \
    -trimpath \
    -ldflags "-s -w -X main.appVersion=${VERSION}" \
    -o "$bin_path" .
  chmod 0755 "$bin_path"

  echo "==> [Linux/${arch}] Creating Portable tar.gz..."
  go run ./cmd/release-helper portable \
    --os linux \
    --arch "$arch" \
    --version "$VERSION" \
    --binary "$bin_path" \
    --license "${REPO_ROOT}/LICENSE" \
    --out-dir "$OUT_DIR_ABS"

  local nfpm_cfg="${work}/nfpm.yaml"
  sed \
    -e "s|__ARCH__|${goarch}|g" \
    -e "s|__VERSION__|${VERSION}|g" \
    -e "s|__BINARY__|${bin_path}|g" \
    "${REPO_ROOT}/packaging/linux/nfpm.yaml.tmpl" > "$nfpm_cfg"

  local deb_path="${OUT_DIR_ABS}/LanBeam-${VERSION}-linux-${arch}.deb"
  local rpm_path="${OUT_DIR_ABS}/LanBeam-${VERSION}-linux-${arch}.rpm"

  echo "==> [Linux/${arch}] Building .deb package: ${deb_path}"
  nfpm pkg --config "$nfpm_cfg" --packager deb --target "$deb_path"

  echo "==> [Linux/${arch}] Building .rpm package: ${rpm_path}"
  nfpm pkg --config "$nfpm_cfg" --packager rpm --target "$rpm_path"
}

if [[ "$ARCH" == "all" || "$ARCH" == "x64" ]]; then
  build_arch "x64" "amd64"
fi
if [[ "$ARCH" == "all" || "$ARCH" == "arm64" ]]; then
  build_arch "arm64" "arm64"
fi

echo "==> Linux artifacts generated in ${OUT_DIR_ABS}"
ls -lh "${OUT_DIR_ABS}"/LanBeam-"${VERSION}"-linux-*
