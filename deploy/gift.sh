#!/bin/sh
# 送扫描次数。服务不用停，送完立刻生效；送的次数不过期，每天的次数用完后才扣。
#
#   ./gift.sh list              列出玩家和各自的ID
#   ./gift.sh all 10            给所有玩过的人每人送 10 次
#   ./gift.sh 123456789 5       给一个玩家送 5 次
#   ./gift.sh 123456789 -5      写负数是扣回去，最少扣到 0

cd "$(dirname "$0")"
docker compose exec -T ark-scan /app/ark-scan -config /app/config.yaml gift "$@"
