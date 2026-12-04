#!/usr/bin/env python3
"""check_taxonomy.py 的反向测试：确认契约自洽与 Kotlin 表一致两条真的会报红。

做法：**不碰仓库文件**——守卫支持 --map 传路径，所以造一份临时契约副本、改坏它、再让守卫读那份。
比改盘安全得多：改盘一旦中途异常就污染仓库（本会话已在别处踩过）。

三条探针：
1. 删掉一个学科 → 报「学科数不一致」或「Kotlin 表里没有」；
2. 改掉一个学科 slug（与 Kotlin 表对不上）→ 报「与契约不一致」；
3. 造一份字段缺失的畸形契约（subjects 不是数组）→ 报结构非法。
"""

import json
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHECK = ROOT / "tools" / "check_taxonomy.py"
CONTRACT = ROOT / "shared" / "assets" / "taxonomy_map.json"


def run(map_path: Path | None = None) -> tuple[int, str]:
    cmd = [sys.executable, str(CHECK)]
    if map_path is not None:
        cmd += ["--map", str(map_path)]
    r = subprocess.run(cmd, capture_output=True, text=True, cwd=str(ROOT))
    return r.returncode, r.stdout + r.stderr


def expect_red(map_path: Path, needle: str, label: str) -> int:
    code, text = run(map_path)
    if code == 0:
        print(label + ": 契约坏了仍然通过——这条规则没在守：")
        print(text)
        return 1
    if needle not in text:
        print(label + ": 报红了但没点名（找 " + needle + "）：")
        print(text)
        return 1
    return 0


def main() -> int:
    base, out = run()
    if base != 0:
        print("仓库当前不该报红，实际：")
        print(out)
        return 1

    data = json.loads(CONTRACT.read_text(encoding="utf-8"))

    with tempfile.TemporaryDirectory(prefix="kf-taxonomy-") as tmp:
        probe = Path(tmp) / "map.json"

        # 探针 1：删掉一个学科。
        broken = json.loads(json.dumps(data))
        dropped = broken["subjects"].pop()
        probe.write_text(json.dumps(broken, ensure_ascii=False), encoding="utf-8")
        if expect_red(probe, "学科", "少一个学科") != 0:
            return 1
        print("  （被删掉的是 " + dropped["slug"] + "）")

        # 探针 2：改掉**最后**一个学科的 slug，使契约与 Kotlin 表对不上。
        # 为何不用第一个：改第一个会先撞上 legacyCategoryMap 的失效检查（实测），
        # 那样测到的是「分类指向未知学科」那条规则，不是「与 Kotlin 表不符」这条。
        broken = json.loads(json.dumps(data))
        last_slug = broken["subjects"][-1]["slug"]
        broken["subjects"][-1]["slug"] = last_slug + "-renamed-probe"
        probe.write_text(json.dumps(broken, ensure_ascii=False), encoding="utf-8")
        if expect_red(probe, last_slug, "slug 对不上 Kotlin 表") != 0:
            return 1
        print("  （被改的是 " + last_slug + "，避开 legacyCategoryMap 那条规则）")

        # 探针 3：畸形契约（subjects 不是数组）。
        probe.write_text(json.dumps({"subjects": "not-an-array"}, ensure_ascii=False), encoding="utf-8")
        if expect_red(probe, "subjects", "畸形契约") != 0:
            return 1

    code, text = run()
    if code != 0:
        print("恢复后仍然报红——有残留：")
        print(text)
        return 1
    print("反向测试通过：少学科 / slug 与 Kotlin 表不符 / 畸形契约，三条探针都报红并点名；仓库文件未被改动")
    return 0


if __name__ == "__main__":
    sys.exit(main())
