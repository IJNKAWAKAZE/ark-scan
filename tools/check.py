#!/usr/bin/env python3
"""检查 races.yaml 和 triggers.yaml，并统计覆盖情况。

用法:
    python3 tools/check.py              # 只看汇总
    python3 tools/check.py -v           # 另外列出还没有任何触发词的干员、完整词表
    python3 tools/check.py <数据目录>    # 检查别的目录里的数据，默认是 data/

triggers.yaml 里写了不存在的干员算错误（后端会因此启动不了），退出码非 0。
races.yaml 里缺种族只是提醒：那个种族的干员暂时靠种族扫不到，不影响运行。
"""
import json
import re
import sys
from collections import Counter
from pathlib import Path

DATA = Path(__file__).resolve().parent.parent / "data"
for arg in sys.argv[1:]:
    if not arg.startswith("-"):
        DATA = Path(arg)


def load_mapping(path):
    """读 `名字: [词1, 词2]` 这种一行一条的文件，返回 {名字: [词...]}。"""
    mapping = {}
    for n, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = line.split("#")[0].strip()
        if not line:
            continue
        m = re.fullmatch(r"(.+?):\s*\[(.*)\]", line)
        if not m:
            sys.exit("%s 第 %d 行格式不对: %s" % (path.name, n, line))
        key = m.group(1).strip()
        if key in mapping:
            sys.exit("%s 第 %d 行重复了: %s" % (path.name, n, key))
        mapping[key] = [w.strip() for w in m.group(2).split(",") if w.strip()]
    return mapping


def main():
    verbose = "-v" in sys.argv
    operators = json.loads((DATA / "operators.json").read_text(encoding="utf-8"))
    races = load_mapping(DATA / "races.yaml")
    triggers = load_mapping(DATA / "triggers.yaml")

    names = {o["name"] for o in operators}
    ok = True

    for name in triggers:
        if name not in names:
            print("triggers.yaml 里的干员不存在:", name)
            ok = False
    if not ok:
        sys.exit(1)
    for race in sorted({o["race"] for o in operators if o["race"]}):
        if race not in races:
            print("提醒: races.yaml 缺少种族", race)

    only_race, nothing = [], []
    words = Counter()
    for o in operators:
        own = triggers.get(o["name"], [])
        by_race = races.get(o["race"], [])
        words.update(own)
        if own:
            continue
        if by_race:
            only_race.append(o)
        else:
            nothing.append(o)
    for w in races.values():
        words.update(w)

    print("干员总数        %d" % len(operators))
    print("有专属触发词    %d" % (len(operators) - len(only_race) - len(nothing)))
    print("只能靠种族      %d" % len(only_race))
    print("完全扫不到      %d" % len(nothing))
    print("触发词总数      %d" % len(words))

    if verbose:
        print("\n完全扫不到的干员:")
        for o in nothing:
            print("  %d星 %s（%s）" % (o["star"], o["name"], o["race"] or "无种族"))
        print("\n词表:")
        print("  " + " ".join(sorted(words)))


if __name__ == "__main__":
    main()
