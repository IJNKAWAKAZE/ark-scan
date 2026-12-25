#!/bin/sh
# 自动更新干员数据，在服务器上由定时任务每天跑一次。
#
# 做的事：下载最新的游戏数据 -> 重新生成干员表和档案 -> 和现在的不一样才换上去并重启。
# 然后把新干员追加到 triggers.yaml 的"待补"区。
# 任何一步出错都直接退出，现有数据原样不动。
#
# 手动跑：  /opt/ark-scan/update.sh
# 看记录：  /opt/ark-scan/update.log

set -e
cd "$(dirname "$0")"

SOURCE=https://raw.githubusercontent.com/Kengxxiao/ArknightsGameData/master/zh_CN/gamedata/excel
FILES="character_table.json handbook_info_table.json charword_table.json char_patch_table.json"
# 测试时可以用环境变量换掉重启命令
RESTART=${RESTART:-docker compose restart}

log() { echo "$(date '+%Y-%m-%d %H:%M:%S') $*"; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/gamedata" "$work/data"

for file in $FILES; do
    curl -sfL --retry 3 -o "$work/gamedata/$file" "$SOURCE/$file" || { log "下载 $file 失败，这次不更新"; exit 1; }
done

python3 tools/gen_operators.py "$work/gamedata" "$work/data" > /dev/null || { log "生成数据失败，这次不更新"; exit 1; }

if cmp -s "$work/data/operators.json" data/operators.json && cmp -s "$work/data/profiles.json" data/profiles.json; then
    log "数据没有变化"
else
    # 换上去之前，拿新数据和手写的触发词一起检查一遍。
    # 比如游戏给干员改了名，triggers.yaml 里的旧名字就对不上了，这时不能换，否则后端会启动不了。
    cp data/races.yaml data/triggers.yaml "$work/data/"
    python3 tools/check.py "$work/data" > "$work/check.txt" || { log "新数据没通过检查，这次不更新:"; cat "$work/check.txt"; exit 1; }

    before=$(grep -c '"id"' data/operators.json)
    after=$(grep -c '"id"' "$work/data/operators.json")

    mkdir -p backup
    cp data/operators.json "backup/operators-$(date +%Y%m%d-%H%M%S).json"
    cp "$work/data/operators.json" "$work/data/profiles.json" data/

    $RESTART > /dev/null
    log "数据已更新，干员 $before -> $after 个"
    grep '提醒' "$work/check.txt" || true
fi

# 新干员在 triggers.yaml 里还没有，追加一行空的等着填。空的不影响运行，所以不用重启。
added=$(python3 tools/sync_triggers.py)
if [ -n "$added" ]; then
    log "$added"
fi
