#!/bin/sh
# 在开发机上编译出给服务器用的程序，放到 deploy/ark-scan。
# 用 CGO_ENABLED=0 编译成不依赖系统库的单个文件，才能在 alpine 镜像里跑。
set -e
cd "$(dirname "$0")/../server"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o ../deploy/ark-scan .
echo "已生成 deploy/ark-scan"
