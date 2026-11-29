#!/usr/bin/env python3
"""反向验证 check_doc_paths.py 真的在守东西。

为什么要有这个：断言「绿」不等于「在守东西」——把实现改回缺陷状态，它可能照样绿。
这一份把守卫逐个改坏，确认它会报红。

对应仓库里既有的同类做法（见 tools/destructive_confirm_reverse_test.py）。
"""

from __future__ import annotations

import importlib.util
import sys
import tempfile
import unittest
from pathlib import Path

TOOLS = Path(__file__).resolve().parent
sys.path.insert(0, str(TOOLS))

spec = importlib.util.spec_from_file_location("check_doc_paths", TOOLS / "check_doc_paths.py")
cdp = importlib.util.module_from_spec(spec)
assert spec.loader is not None
spec.loader.exec_module(cdp)


def problems_for(body: str) -> list[str]:
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / "sample.md"
        path.write_text(body, encoding="utf-8")
        return [token for _, _, token in cdp.collect_problems([path])]


class DocPathGuardReverseTest(unittest.TestCase):
    def test_missing_path_is_reported(self):
        """引用不存在的仓库文件必须报出来。"""
        found = problems_for("见 `apps/workbench/src/does_not_exist.ts` 的说明。")
        self.assertIn("apps/workbench/src/does_not_exist.ts", found)

    def test_existing_path_is_not_reported(self):
        """真实存在的路径不能误报——误报的守卫会被直接关掉。"""
        found = problems_for("见 `apps/workbench/src/domain/note.ts` 的说明。")
        self.assertEqual(found, [])

    def test_deleted_rust_path_is_reported(self):
        """Rust 壳已删（ADR-0042）：把它当现行证据引用必须报出来。"""
        found = problems_for("`src-tauri/src/db.rs` 已有素材、卡片与产物。")
        self.assertIn("src-tauri/src/db.rs", found)

    def test_bare_rust_file_name_is_reported(self):
        """裸文件名同样要抓得住——文档里常这么引。"""
        found = problems_for("`notes.rs` 的用例覆盖了往返修订。")
        self.assertIn("notes.rs", found)

    def test_stated_deleted_path_is_allowed(self):
        """明确声明「已删除」的引用不是错误——那是在讲历史。"""
        found = problems_for("`src-tauri/tauri.conf.json` 已随 ADR-0042 删除。")
        self.assertEqual(found, [])

    def test_relative_shorthand_is_not_checked(self):
        """相对简写与协议方法名口径不唯一，不查——不制造噪音。"""
        found = problems_for("见 `domain/note.ts` 与 `tools/list` 的说明。")
        self.assertEqual(found, [])

    def test_code_fence_is_ignored(self):
        """代码块里的命令示例不是证据引用。"""
        found = problems_for("```sh\ncat apps/workbench/src/nope.ts\n```")
        self.assertEqual(found, [])


if __name__ == "__main__":
    unittest.main()
