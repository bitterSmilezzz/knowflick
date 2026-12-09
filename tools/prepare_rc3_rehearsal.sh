#!/usr/bin/env bash
# 在**隔离树**里把「版本对齐到 rc3」的每一步跑通，产出一份可复跑的步骤清单。
#
# 为什么要有这个：改版本号不是一个文件的事——package.json、草稿改名、
# workflow 两处 paths、守卫测试里写死的草稿路径、以及指向草稿的文档引用，
# 漏一处就会有东西报红或指向不存在的文件。2026-12-09 实测：
# 只改 package.json + 不动测试 → test_check_release_notes_sections 4 条全错。
#
# 用法：bash tools/prepare_rc3_rehearsal.sh <仓库根> <尚不存在的演练目录>
# 从仓库的 HEAD 提取副本，在演练目录中修改文件。
set -euo pipefail

src="${1:?用法: prepare_rc3_rehearsal.sh <仓库根> <尚不存在的演练目录>}"
work="${2:?用法: prepare_rc3_rehearsal.sh <仓库根> <尚不存在的演练目录>}"
version="${KF_RC_VERSION:-0.9.0-rc3}"
# 点必须转义：`[[ =~ ]]` 里未转义的 `.` 匹配任意字符，`0a9b0-rc3` 也能混过去。
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+-rc[0-9]+$ ]]; then
  echo "::error::无效的候选版本号：$version" >&2
  exit 2
fi
tag="workbench-v${version}"
draft="docs/workbench_RELEASE_${version}-DRAFT.md"
final="docs/workbench_RELEASE_${version}.md"

case "$work" in
  /*) ;;
  *) work="$PWD/$work" ;;
esac
cd -- "$src"
if [ -n "$(git status --porcelain)" ]; then
  echo "::error::工作树有未提交改动，演练基于 git archive HEAD。" >&2
  exit 1
fi
commit="$(git rev-parse --verify HEAD)"
# 不使用 mkdir -p 创建目标本身，以便原子拒绝已存在的目录、文件和符号链接。
mkdir -p -- "$(dirname -- "$work")"
if ! mkdir -- "$work"; then
  echo "::error::无法创建演练目录，请指定尚不存在的路径：$work" >&2
  exit 1
fi
printf "演练源提交：%s\n演练目录：%s\n" "$commit" "$work"
git archive "$commit" | tar -x -C "$work"
cd -- "$work"

echo "① package.json → $version"
python3 - "$version" <<'PY'
import json, pathlib, sys
version = sys.argv[1]
p = pathlib.Path("apps/workbench/package.json")
d = json.loads(p.read_text(encoding="utf-8"))
d["version"] = version
p.write_text(json.dumps(d, ensure_ascii=False, indent=2) + chr(10), encoding="utf-8")
print("   ->", json.loads(p.read_text(encoding="utf-8"))["version"])
PY

echo "② 在演练副本中将草稿转为正式文案"
mv "$draft" "$final"
python3 - "$final" <<'PY'
import pathlib
import re
import sys

path = pathlib.Path(sys.argv[1])
text = path.read_text(encoding="utf-8")
text = text.replace("（草稿，未发布）", "", 1)
# 草稿顶部的状态块包含分支与版本准备信息，三段安装提示在下一块。
text = re.sub(r"^> \*\*Status: not released\.\*\*[^\n]*(?:\n>[^\n]*)*\n\n", "", text, count=1, flags=re.M)
path.write_text(text, encoding="utf-8")
PY
echo "   -> $final"

echo "③ 守卫测试里写死的草稿路径"
python3 - "$draft" "$final" <<'PY'
import pathlib, sys
draft, final = sys.argv[1], sys.argv[2]
# 测试里写的是 ROOT / "docs" / "<文件名>"——路径拆成两段，
# 所以只替换文件名；第一次拿整条相对路径去匹配，一处都没换到。
draft_name = pathlib.PurePath(draft).name
final_name = pathlib.PurePath(final).name
p = pathlib.Path("tools/test_check_release_notes_sections.py")
s = p.read_text(encoding="utf-8")
n = s.count(draft_name)
assert n >= 1, "测试里没找到草稿文件名，先核对写法"
p.write_text(s.replace(draft_name, final_name), encoding="utf-8")
print(f"   -> {n} 处")
PY

echo "④ workflow 的 paths（push 与 pull_request 各一处）"
python3 - "$draft" "$final" <<'PY'
import pathlib, sys
draft, final = sys.argv[1], sys.argv[2]
p = pathlib.Path(".github/workflows/workbench.yml")
s = p.read_text(encoding="utf-8")
old = f"      - '{draft}'\n"
new = f"      - '{final}'\n"
n = s.count(old)
assert n == 2, f"期望两处 paths，实际 {n}"
p.write_text(s.replace(old, new), encoding="utf-8")
print(f"   -> {n} 处")
PY

echo "⑤ 指向草稿的文档引用"
python3 - "$draft" "$final" <<'PY'
import pathlib, sys
draft, final = sys.argv[1], sys.argv[2]
live = [
    pathlib.Path("docs/README.md"),
    pathlib.Path("docs/MACOS_RELEASE_GAP_2026-12-09.md"),
    pathlib.Path(final),
]
for p in live:
    s = p.read_text(encoding="utf-8")
    n = s.count(draft)
    if n:
        p.write_text(s.replace(draft, final), encoding="utf-8")
        print(f"   {p}: {n} 处")

# 历史评审文档：那一行记录的是「当时新建了草稿」。改成正式名并标注改名，
# 不改写结论。守卫按**同一行上下文**判断「是否已声明该文件没了」，所以标记要在该行里。
hist = pathlib.Path("docs/product/PROJECT_REVIEW_2026-12-03.md")
s = hist.read_text(encoding="utf-8")
old_row = f"| `{draft}`（新增） |"
new_row = f"| `{final}`（原 rc3-DRAFT，已随 rc3 发布准备改名） |"
if old_row in s:
    hist.write_text(s.replace(old_row, new_row, 1), encoding="utf-8")
    print("   PROJECT_REVIEW: 该行改为正式名并标注已随改名")
PY

echo "⑥ 相关守卫"
bash -n tools/verify_workbench.sh
python3 tools/check_release_matrix.py
python3 tools/check_release_notes_present.py
python3 tools/check_release_notes_sections.py
python3 -m unittest discover -s tools -p test_check_release_notes_sections.py
python3 -m unittest discover -s tools -p test_check_release_notes_present.py
python3 tools/check_doc_paths.py
python3 tools/check_doc_consistency.py
python3 tools/check_gate_paths_coverage.py

echo "⑦ 核对组装脚本的版本与发布说明"
selection="$(bash tools/assemble_workbench_release.sh --tag "$tag" --print-notes)"
printf "%s\n" "$selection"
selected="${selection##*$'\n'}"
if [ "$selected" != "${final##*/}" ]; then
  echo "::error::组装未选中正式文件 ${final##*/}，实际选择：$selected" >&2
  exit 1
fi
python3 tools/check_release_note_is_final.py --tag "$tag" --require-sections
echo "版本与发布说明校验通过。实际 DMG 组装另行验证。"
