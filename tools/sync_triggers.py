#!/usr/bin/env python3
"""把 triggers.yaml 里还没出现的干员追加到文件末尾的"待补"区，写成空的方括号。

用法:
    python3 tools/sync_triggers.py [数据目录]      # 默认是 data/

只会在文件末尾追加新行，已经写好的内容一个字都不动，重复跑也不会重复追加。
自动更新脚本每天会跑它，所以游戏出了新干员，这里会自动多出一行等着填。
追加了谁会打印出来，没有要追加的就什么都不打印。
"""
import json
import re
import sys
from pathlib import Path

DATA = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).resolve().parent.parent / "data"

TODO_HEADER = """
# ---- 待补 ----
# 下面是还没有专属触发词的干员，往方括号里填词就行，例如  闪灵: [某样东西, 另一样东西]
# 注释里是星级、职业、种族。标了"靠种族也扫不到"的，在填词之前完全无法获得。
# 填好以后想挪到上面的分组里可以挪，不挪也一样生效。改完运行 ./apply.sh
"""


def keys_of(path):
    """取出文件里每一行冒号前面的名字，以及它方括号里是否有内容。"""
    keys = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        m = re.match(r"(.+?):\s*\[(.*?)\]", line.split("#")[0].strip())
        if m:
            keys[m.group(1).strip()] = bool(m.group(2).strip())
    return keys


def main():
    operators = json.loads((DATA / "operators.json").read_text(encoding="utf-8"))
    triggers_path = DATA / "triggers.yaml"
    text = triggers_path.read_text(encoding="utf-8")
    written = keys_of(triggers_path)
    races_with_words = {race for race, has_words in keys_of(DATA / "races.yaml").items() if has_words}

    missing = [o for o in operators if o["name"] not in written]
    if not missing:
        return

    lines = []
    for o in missing:
        note = "%d星 %s %s" % (o["star"], o["profession"], o["race"] or "无种族")
        if o["race"] not in races_with_words:
            note += "（靠种族也扫不到）"
        lines.append("%s: []    # %s" % (o["name"], note))

    if "# ---- 待补 ----" not in text:
        text = text.rstrip("\n") + "\n" + TODO_HEADER
    triggers_path.write_text(text.rstrip("\n") + "\n" + "\n".join(lines) + "\n", encoding="utf-8")

    print("triggers.yaml 新增 %d 个待补干员: %s" % (len(missing), "、".join(o["name"] for o in missing)))


if __name__ == "__main__":
    main()
