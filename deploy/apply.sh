#!/bin/sh
# 改完 data/triggers.yaml 或 data/races.yaml 之后运行这个，让改动生效。
# 先检查有没有写错（比如干员名字打错），有错就停下并指出来，没错才重启服务。
#
#   cd /opt/ark-scan && ./apply.sh

set -e
cd "$(dirname "$0")"

python3 tools/check.py
docker compose restart > /dev/null
echo "已生效"
