#!/usr/bin/env python3
"""从游戏数据生成 data/operators.json（干员列表）和 data/profiles.json（干员档案）。

用法:
    python3 tools/gen_operators.py <gamedata目录> [输出目录]

不写输出目录就写到 data/ 里。自动更新脚本会先写到临时目录，检查没问题再换上去。

<gamedata目录> 里需要有这四个文件:
    character_table.json  handbook_info_table.json  charword_table.json  char_patch_table.json
来源: https://github.com/Kengxxiao/ArknightsGameData 的 zh_CN/gamedata/excel/

游戏出新干员后重新下载这四个文件再跑一遍即可。
这两个 json 是生成出来的，不要手改；手写内容放在 races.yaml 和 triggers.yaml。
"""
import json
import re
import sys
from pathlib import Path

PROFESSIONS = {
    "PIONEER": "先锋",
    "WARRIOR": "近卫",
    "TANK": "重装",
    "SNIPER": "狙击",
    "CASTER": "术师",
    "MEDIC": "医疗",
    "SUPPORT": "辅助",
    "SPECIAL": "特种",
}


# 配音语种: 游戏数据里的代号 -> (显示名, 语音文件所在的目录)
# 顺序就是界面上的排列顺序。方言和小语种的文件都放在 voice_custom 下面。
VOICE_LANGS = {
    "JP": ("日语", "voice"),
    "CN_MANDARIN": ("中文", "voice_cn"),
    "EN": ("英语", "voice_en"),
    "KR": ("韩语", "voice_kr"),
    "CN_TOPOLECT": ("方言", "voice_custom"),
    "ITA": ("意大利语", "voice_custom"),
    "GER": ("德语", "voice_custom"),
    "RUS": ("俄语", "voice_custom"),
    "FRE": ("法语", "voice_custom"),
    "SPA": ("西班牙语", "voice_custom"),
    "LINKAGE": ("原声", "voice"),      # 联动干员只有这一种
}

# "干员报到"这句语音的文件名
RECRUIT_VOICE = "cn_011.mp3"


# 阿米娅有三个形态（术师、近卫、医疗），图鉴里拆成三个干员。
# 游戏数据里三个形态共用一份档案，一共 11 段，这里写明每个形态用其中哪几段（从 0 数）:
#   0-3  基础档案、综合体检测试、客观履历、临床诊断分析
#   4    升变档案一（讲近卫形态那把剑）
#   5-8  升变之后重新测的那四段
#   9    升变档案二（讲魔王）
#   10   ？？？
AMIYA = "char_002_amiya"
AMIYA_SECTIONS = {
    "char_002_amiya": [0, 1, 2, 3],
    "char_1001_amiya2": [0, 1, 2, 3, 4],
    "char_1037_amiya3": [5, 6, 7, 8, 9, 10],
}


def voices_of(voice_langs):
    """列出一个干员有哪些语种的"干员报到"语音。voice_langs 是 voiceLangDict 里这个干员的 dict。"""
    voices = []
    for lang, (name, folder) in VOICE_LANGS.items():
        if lang in voice_langs:
            wordkey = voice_langs[lang]["wordkey"].lower()
            voices.append({"lang": lang, "name": name, "path": "%s/%s/%s" % (folder, wordkey, RECRUIT_VOICE)})
    return voices


def gender_of(profile):
    """性别只分 男 / 女 / 其他（机器人、未公开的都算其他）。"""
    text = profile_field(profile, "性别")
    if text.startswith("男"):
        return "男"
    if text.startswith("女"):
        return "女"
    return "其他"


def profile_field(profile, field):
    """从基础档案文本里取一个字段，例如 【种族】菲林 -> 菲林。"""
    m = re.search(r"【%s】\s*(.+)" % field, profile)
    return m.group(1).strip() if m else ""


def build_operator(char_id, c, name, profile, voice_langs):
    """拼出 operators.json 里的一条。profile 是基础档案那一段的文字。"""
    return {
        "id": char_id,
        "name": name,
        "en": c["appellation"],
        "star": int(c["rarity"].replace("TIER_", "")),
        "profession": PROFESSIONS.get(c["profession"], c["profession"]),
        "gender": gender_of(profile),
        "race": profile_field(profile, "种族"),
        "birthplace": profile_field(profile, "出身地"),
        "intro": c.get("itemUsage") or "",
        "voices": voices_of(voice_langs.get(char_id, {}).get("dict", {})),
    }


def sections_of(handbook, char_id):
    """取出一个干员档案的每一段：标题 + 正文。"""
    return [
        {"title": s["storyTitle"], "text": "\n\n".join(x["storyText"].strip() for x in s["stories"])}
        for s in handbook.get(char_id, {}).get("storyTextAudio", [])
    ]


def main():
    src = Path(sys.argv[1])
    characters = json.loads((src / "character_table.json").read_text(encoding="utf-8"))
    handbook = json.loads((src / "handbook_info_table.json").read_text(encoding="utf-8"))["handbookDict"]
    voice_langs = json.loads((src / "charword_table.json").read_text(encoding="utf-8"))["voiceLangDict"]
    forms = json.loads((src / "char_patch_table.json").read_text(encoding="utf-8"))["patchChars"]

    operators = []
    profiles = {}
    for char_id, c in characters.items():
        # 只要能获得的干员，去掉召唤物、道具和敌方单位
        if not char_id.startswith("char_") or c.get("isNotObtainable"):
            continue
        sections = sections_of(handbook, char_id)
        basic = sections[0]["text"] if sections else ""
        operators.append(build_operator(char_id, c, c["name"], basic, voice_langs))
        profiles[char_id] = sections

    # 阿米娅的另外两个形态。名字按 PRTS 的叫法写成 阿米娅(近卫)、阿米娅(医疗)，
    # 它们在图床上只有精二立绘，所以单独指定立绘文件名。
    amiya_sections = profiles[AMIYA]
    if len(amiya_sections) != 11:
        sys.exit("阿米娅的档案不是 11 段了（现在 %d 段），需要重新核对 AMIYA_SECTIONS" % len(amiya_sections))
    for char_id, c in forms.items():
        name = "%s(%s)" % (c["name"], PROFESSIONS[c["profession"]])
        operator = build_operator(char_id, c, name, amiya_sections[0]["text"], voice_langs)
        operator["painting_file"] = "立绘_%s_2.png" % name
        operators.append(operator)
    for char_id, indexes in AMIYA_SECTIONS.items():
        profiles[char_id] = [amiya_sections[i] for i in indexes]

    operators.sort(key=lambda o: (-o["star"], o["id"]))

    if len(sys.argv) > 2:
        out_dir = Path(sys.argv[2])
    else:
        out_dir = Path(__file__).resolve().parent.parent / "data"
    out = out_dir / "operators.json"
    lines = [json.dumps(o, ensure_ascii=False) for o in operators]
    out.write_text("[\n" + ",\n".join(lines) + "\n]\n", encoding="utf-8")
    print("写入 %d 个干员 -> %s" % (len(operators), out))

    out = out.with_name("profiles.json")
    lines = ["%s: %s" % (json.dumps(k), json.dumps(v, ensure_ascii=False)) for k, v in profiles.items()]
    out.write_text("{\n" + ",\n".join(lines) + "\n}\n", encoding="utf-8")
    print("写入 %d 份档案 -> %s" % (len(profiles), out))


if __name__ == "__main__":
    main()
