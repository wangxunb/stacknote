#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT"

VERSION="${VERSION:-$(date +%Y%m%d-%H%M%S)}"

echo "[1/4] Building frontend"
if [[ "${SKIP_NPM_INSTALL:-0}" == "1" ]]; then
  echo "Skipping npm ci because SKIP_NPM_INSTALL=1"
else
  npm ci
fi
npm run build

echo "[2/4] Embedding frontend into Go binary"
rm -rf server/webembed/dist
mkdir -p server/webembed/dist
cp -a dist/. server/webembed/dist/
# 重新放回占位文件：源码仓库靠它保证 clone 后 go:embed 能找到目录。
# 构建产物本身被 .gitignore 忽略，但 .gitkeep 必须留在工作区。
echo "构建产物目录占位文件。build-release.sh 会把前端 dist/ 复制到这里供 go:embed 打包。" \
  > server/webembed/dist/.gitkeep

echo "[3/4] Building single Linux binary"
mkdir -p release
(
  cd server
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o "$ROOT/release/stacknote" \
    ./cmd/stacknote
)
chmod +x release/stacknote

echo "[4/4] Preparing config file"
if [[ ! -f release/config.env ]]; then
  cp deploy/config.env.example release/config.env
fi
chmod 600 release/config.env
mkdir -p release/data

echo
echo "Done:"
echo "  binary: $ROOT/release/stacknote"
echo "  config: $ROOT/release/config.env"
echo "Next: edit release/config.env, then upload both files to the server."
