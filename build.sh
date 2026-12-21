#!/bin/bash
# 一键构建：构建前端 -> 同步到后端 html/dist -> Go 编译单二进制（前端已内嵌）-> 导出 Linux 安装包
# Linux 安装包默认交叉编译 amd64；如需其它架构：LINUX_ARCH=arm64 ./build.sh
set -e

PROJECT_DIR="$(cd "$(dirname "$0")" && pwd)"

echo "=========================================="
echo "  个人图书管理系统 - 生产构建"
echo "=========================================="

echo ""
echo "[1/4] 构建前端 (vite build)..."
cd "$PROJECT_DIR/frontend"
npm run build

echo ""
echo "[2/4] 同步前端产物到 backend/html/dist ..."
rm -rf "$PROJECT_DIR/backend/html/dist"
cp -r "$PROJECT_DIR/frontend/dist" "$PROJECT_DIR/backend/html/dist"

echo ""
echo "[3/4] 编译后端单二进制 (go build，mobi 提取走 go-fitz/nocgo)..."
cd "$PROJECT_DIR/backend"
CGO_ENABLED=0 go build -tags nocgo -o moyue-server .

# macOS 本机运行需 libmupdf：给二进制注入 LC_RPATH 以便 dyld 经 @rpath 找到库。
if [ "$(uname)" = "Darwin" ] && command -v brew >/dev/null 2>&1; then
  MUPDF_PREFIX="$(brew --prefix mupdf 2>/dev/null || true)"
  if [ -n "$MUPDF_PREFIX" ] && [ -f "$MUPDF_PREFIX/lib/libmupdf.dylib" ]; then
    install_name_tool -add_rpath "$MUPDF_PREFIX/lib" moyue-server 2>/dev/null || true
    echo "  已注入 libmupdf rpath: $MUPDF_PREFIX/lib（运行期设 FZ_VERSION 匹配版本）"
  fi
fi

echo ""
echo "[4/4] 交叉编译并打包 Linux 安装包到 releases/linux/ ..."
VERSION="$(grep '^export const APP_VERSION' "$PROJECT_DIR/frontend/src/utils/version.js" | sed -E "s/.*'([^']+)'.*/\1/" | tr -d '\r')"
VERSION="${VERSION:-0.0.0}"
LINUX_ARCH="${LINUX_ARCH:-amd64}"
RELEASE_DIR="$PROJECT_DIR/releases/linux"
mkdir -p "$RELEASE_DIR"
STAGE="$(mktemp -d)"
CGO_ENABLED=0 GOOS=linux GOARCH="$LINUX_ARCH" go build -tags nocgo -trimpath -ldflags "-s -w" -o "$STAGE/moyue-server" .
# 配置文件必须与二进制同目录（后端按二进制所在目录查找 config.yaml）
if [ -f "$PROJECT_DIR/backend/config.yaml" ]; then
  cp "$PROJECT_DIR/backend/config.yaml" "$STAGE/config.yaml"
  echo "  使用本地配置：backend/config.yaml"
else
  cp "$PROJECT_DIR/backend/config.yaml.example" "$STAGE/config.yaml"
  echo "  使用示例配置：backend/config.yaml.example"
fi
PKG_NAME="moyue-server-v${VERSION}-linux-${LINUX_ARCH}.tar.gz"
tar -czf "$RELEASE_DIR/$PKG_NAME" -C "$STAGE" moyue-server config.yaml
rm -rf "$STAGE"

echo ""
echo "=========================================="
echo "  构建完成：$PROJECT_DIR/backend/moyue-server（本机二进制）"
echo "  Linux 安装包：$RELEASE_DIR/$PKG_NAME"
echo "  运行：./backend/moyue-server"
echo "  访问：http://localhost:18080"
echo "=========================================="
