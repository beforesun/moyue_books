# syntax=docker/dockerfile:1

# ============================================================
# 多阶段构建：前端内嵌进 Go 单二进制，最终镜像仅含运行所需文件。
# 用法：
#   docker build -t moyue-books .
#   docker run -d -p 18080:18080 -v $(pwd)/data:/app/data moyue-books
# ============================================================

# ---------- 1. 构建前端 ----------
# 前端产物是纯静态文件，与架构无关：固定用构建机平台（amd64）构建，
# 避免 QEMU 模拟 arm64 跑 node 导致缓慢/异常。
FROM --platform=$BUILDPLATFORM node:18-alpine AS frontend
WORKDIR /frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
# 默认 base='./'，直接以根路径提供前端；fpk 网关前缀由 fnos/build.sh 注入，此处无需设置
RUN npm run build \
  && mkdir -p /dist \
  && cp -r dist/. /dist

# ---------- 2. 构建后端（前端经 //go:embed 内嵌） ----------
FROM golang:1.25-alpine AS backend
RUN apk add --no-cache git
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
# go:embed all:dist 需要 html/dist 在编译期存在
COPY --from=frontend /dist ./html/dist
# mobi 文本提取走 go-fitz 的 nocgo（purego）实现：编译期仍免 CGO，
# 运行期需随附 libmupdf 共享库（见运行镜像）。
# TARGETARCH 由 buildx 多平台构建注入（amd64/arm64），确保各平台二进制架构正确。
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -tags nocgo -trimpath -ldflags "-s -w" -o /out/moyue-server .

# ---------- 3. 运行镜像 ----------
FROM alpine:3.20
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata mupdf \
  && addgroup -S moyue && adduser -S moyue -G moyue

COPY --from=backend /out/moyue-server /app/moyue-server
COPY docker-entrypoint.sh /app/docker-entrypoint.sh
RUN chmod +x /app/docker-entrypoint.sh

ENV MB_DATA_DIR=/app/data \
    PORT=18080 \
    MB_LISTEN=lan
EXPOSE 18080
VOLUME ["/app/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://localhost:18080/ >/dev/null 2>&1 || exit 1

USER moyue
ENTRYPOINT ["/app/docker-entrypoint.sh"]
