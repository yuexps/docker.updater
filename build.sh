#!/bin/bash
set -e

echo "=================================================="
echo "[INFO] 开始打包构建 Docker Updater"
echo "=================================================="

# 1. 构建 Vue 3 前端静态资产
echo "[INFO] 正在构建 Vue 3 前端静态资产..."
cd frontend
npm run build
cd ..

# 2. 交叉编译 Linux x86_64 二进制文件
echo "[INFO] 正在交叉编译 Linux x86_64 二进制文件..."
go mod tidy
mkdir -p fnpack/app/bin
export GOOS=linux
export GOARCH=amd64
# 兼容无 AVX 的老 CPU（J4105/N5095 等），锁定 x86-64 baseline
export GOAMD64=v1
# 纯 Go 静态链接，不依赖宿主 glibc
export CGO_ENABLED=0
go build -trimpath -ldflags="-s -w" -o fnpack/app/bin/docker-updater

# 3. 调用 fnpack 构建 fpk 安装包
echo "[INFO] 正在调用 fnpack 构建 fpk 安装包..."
cd fnpack
chmod +x fnpack-1.3.4-linux-amd64
./fnpack-1.3.4-linux-amd64 build
cd ..

echo "=================================================="
echo "[INFO] 核心构建与 .fpk 打包已完成！"
echo "=================================================="
