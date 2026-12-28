#!/usr/bin/env python3
"""回归：不可撤销删除的守卫要真的抓得住缺确认的写法。

守卫：`tools/check_destructive_confirm.py`。

它守的是「删除订阅」与「清空手写笔迹」这两处**曾经没有二次确认**的入口。
判据的难点在**接线**：破坏性调用可能写在处理器里，也可能写在它调用的
本地函数里（删除产物的点击调 `remove(artifact)`，确认在 `remove` 里）。
所以这些用例覆盖两种位置。
"""
from __future__ import annotations

import contextlib
import io
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import check_destructive_confirm as checker


class RestoreScopeTest(unittest.TestCase):
    """恢复类入口也必须被看见——此前 DESTRUCTIVE 名单里没有 restore，完全在视野外。

    2026-12-10 实测：`restoreFromBackup` 有 3 个界面入口（拖放、设置页、文件选择器），
    全都没有二次确认。这条守的是「新出现的无确认恢复入口会被点名」，
    而不是「已登记的那个要报红」。
    """

    def test_restore_patterns_are_recognised(self):
        for name in ("restoreFromBackup", "restoreKfBackup", "onRestore"):
            self.assertTrue(checker.RESTORE.search(name), name)

    def test_purge_patterns_are_recognised(self):
        """清空记录类也必须被看见。

        2026-12-10 实测：`onClearSearchHistory` 的实现在 `useSearchHistory.clear` 里
        直接 `persist([])`，无确认无撤销；而原 DESTRUCTIVE 只认 `clearList`/`clearAll`，
        这种具体的 `clear*History` 完全在视野外。
        """
        for name in ("onClearSearchHistory", "clearSearchHistory", "onClearRecentHistory"):
            self.assertTrue(checker.PURGE.search(name), name)

    def test_known_unconfirmed_has_reason(self):
        for name, reason in checker.KNOWN_UNCONFIRMED.items():
            self.assertTrue(reason.strip(), f"{name} 的登记理由不能为空")

    def test_braced_identifier_form_is_detected(self):
        """`onClick={onRestoreKfBackup}` 的处理器体是 **带花括号的** `{onRestoreKfBackup}`。

        第一版只按裸标识符匹配，设置页那个恢复按钮因此完全不在视野里
        （实测 found=0，清空登记也不报红）——这条用例钉住剥花括号这一步。
        """
        for body in ("{onRestoreKfBackup}", "onRestoreKfBackup",
                     "{() => void restoreFromBackup(p)}"):
            stripped = body.strip()
            if stripped.startswith("{") and stripped.endswith("}"):
                stripped = stripped[1:-1].strip()
            has_restore = bool(checker.RESTORE.search(stripped))
            self.assertTrue(has_restore, body)

    def test_known_unconfirmed_entries_actually_exist(self):
        """登记的入口若已改名或删除，这条登记就是过期噪声，必须报错。"""
        root = checker.ROOT
        text = ""
        for pattern in ("apps/workbench/src/**/*.ts", "apps/workbench/src/**/*.tsx"):
            for path in root.glob(pattern):
                if path.name.endswith((".test.ts", ".test.tsx")):
                    continue
                text += path.read_text(encoding="utf-8", errors="ignore")
        for name in checker.KNOWN_UNCONFIRMED:
            self.assertIn(name, text, f"{name} 在源码里找不到——登记已过期")


class DestructiveConfirmGuardTest(unittest.TestCase):
    def test_repository_has_no_unguarded_destructive_action(self):
        problems = self._problems_for(checker.UI)
        self.assertEqual(problems, [], "有不可撤销的操作缺确认：\n" + "\n".join(problems))

    def _guard_with(self, filename: str, source: str) -> list[str]:
        """把一段源码放进临时目录，跑守卫，返回它报出的问题。"""
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            ui = root / "ui"
            ui.mkdir()
            (ui / filename).write_text(source, encoding="utf-8")
            buf = io.StringIO()
            with patch.object(checker, "UI", ui):
                with contextlib.redirect_stdout(buf):
                    code = checker.main()
            text = buf.getvalue()
            problems = [
                line.strip()
                for line in text.splitlines()
                if line.strip().startswith("-")
            ]
            if problems:
                self.assertEqual(code, 1, f"有问题时退出码必须是 1：{text}")
            else:
                self.assertEqual(code, 0, f"没问题时退出码必须是 0：{text}")
            return problems

    def test_direct_delete_without_confirm_is_reported(self):
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ onDelete }: { onDelete: () => void }) {
              return <button onClick={() => onDelete()}>删除</button>;
            }
            """,
        )
        self.assertTrue(problems, "直接删除且无确认，应被报出")

    def test_delete_through_a_local_function_is_reported(self):
        # 删除产物就是这种形状：点击调 `remove(artifact)`，破坏性在 `remove` 里。
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ artifact }: { artifact: { id: string } }) {
              const remove = async (item: { id: string }) => {
                await dbDeleteArtifact(item.id);
              };
              return <button onClick={() => void remove(artifact)}>删除</button>;
            }
            """,
        )
        self.assertTrue(problems, "经由本地函数的删除且无确认，应被报出")

    def test_confirmed_delete_is_allowed(self):
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ onDelete }: { onDelete: () => void }) {
              const confirm = useDeleteConfirm(() => onDelete());
              return <button onClick={() => confirm.request("x")}>删除</button>;
            }
            """,
        )
        self.assertEqual(problems, [], "有二次确认就不该被报")

    def test_restore_without_confirm_anywhere_is_reported(self):
        # 本轮放宽判据（确认也可以写在被调函数体里）之后，必须证明它**仍然**抓得住漏检。
        # 形状取自设置页「回退到此快照」：onClick 只传一个参数，处理器在别处。
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ snapshots }: { snapshots: string[] }) {
              const restoreMergeSnapshot = async (path: string) => {
                await syncRestoreMergeSnapshot(path, dir);
              };
              return <ul>{snapshots.map((p) => (
                <li key={p}><button onClick={() => void restoreMergeSnapshot(p)}>回退到此快照</button></li>
              ))}</ul>;
            }
            """,
        )
        self.assertTrue(problems, "恢复入口在处理器与被调函数里都没有确认，应被报出")

    def test_restore_confirmed_inside_callee_is_allowed(self):
        # 与上一条同形，只在被调函数首行补一句 window.confirm —— 必须从"报红"变成"通过"。
        # 这正是仓库里 restoreMergeSnapshot 的真实形状。
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ snapshots }: { snapshots: string[] }) {
              const restoreMergeSnapshot = async (path: string) => {
                if (!window.confirm(`用快照「${path}」覆盖本库？`)) return;
                await syncRestoreMergeSnapshot(path, dir);
              };
              return <ul>{snapshots.map((p) => (
                <li key={p}><button onClick={() => void restoreMergeSnapshot(p)}>回退到此快照</button></li>
              ))}</ul>;
            }
            """,
        )
        self.assertEqual(problems, [], "确认写在被调函数体内，应算已确认")

    def test_clear_history_without_confirm_is_reported(self):
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ onClearSearchHistory }: { onClearSearchHistory: () => void }) {
              return <button onClick={onClearSearchHistory}>清空</button>;
            }
            """,
        )
        self.assertTrue(problems, "清空记录且无确认，应被报出")

    def test_window_confirm_counts_as_confirmation(self):
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ artifact }: { artifact: { id: string } }) {
              const remove = async () => {
                if (!window.confirm("删除？")) return;
                await dbDeleteArtifact(artifact.id);
              };
              return <button onClick={() => void remove()}>删除</button>;
            }
            """,
        )
        self.assertEqual(problems, [], "window.confirm 应算确认")

    def test_in_app_confirm_dialog_counts_as_confirmation(self):
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ onClearSearchHistory }: { onClearSearchHistory: () => void }) {
              return (
                <button
                  onClick={() => {
                    void (async () => {
                      if (!(await confirmDialog({
                        title: "清空最近搜索？",
                        message: "清空后无法恢复。",
                        destructive: true,
                      }))) return;
                      onClearSearchHistory();
                    })();
                  }}
                >清空</button>
              );
            }
            """,
        )
        self.assertEqual(problems, [], "嵌套花括号内的 confirmDialog 应算确认")

    def test_nested_braced_destructive_without_confirm_is_reported(self):
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ onClearSearchHistory }: { onClearSearchHistory: () => void }) {
              return (
                <button
                  onClick={() => {
                    void (async () => {
                      const opts = { reason: "user" };
                      if (opts.reason) onClearSearchHistory();
                    })();
                  }}
                >清空</button>
              );
            }
            """,
        )
        self.assertTrue(problems, "嵌套花括号内的无确认清空仍应被抓出来")

    def test_non_destructive_click_is_not_reported(self):
        problems = self._guard_with(
            "Sample.tsx",
            """
            export function Sample({ onSave }: { onSave: () => void }) {
              return <button onClick={() => onSave()}>保存</button>;
            }
            """,
        )
        self.assertEqual(problems, [], "普通点击不该被报")

    def _problems_for(self, directory: Path) -> list[str]:
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            checker.main()
        text = buf.getvalue()
        if "缺二次确认" in text:
            return [line.strip() for line in text.splitlines() if line.strip().startswith("-")]
        return []


if __name__ == "__main__":
    unittest.main()
