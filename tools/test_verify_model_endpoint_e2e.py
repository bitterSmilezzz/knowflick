#!/usr/bin/env python3
"""`verify_model_endpoint_e2e.py` 选型判据的反向测试。

守的是一条**实战教训**：这条判据原本是「响应里出现 reasoning_content 就标推理档、排到最后」，
而且**静默**——实测默认跑因此选中了 codex，而真正要验的 OpenDesign 连试都没试，
「E2 是通过了，但通过的是谁」说不清。

现在判据仍把带推理的档排在后面（64 token 的探测下它们正文很短），但**必须打印出来**，
并且纯正文档在前这条规则本身要有断言，不能靠人读代码。
"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SPEC = importlib.util.spec_from_file_location("verify_model_endpoint_e2e", ROOT / "tools/verify_model_endpoint_e2e.py")
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)

sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

judge = MODULE.judge_message
rank = MODULE.rank_models



class ProbeFailureModeTest(unittest.TestCase):
    """探测失败必须是 0 分，不能崩——门禁会实跑本脚本（test_windows_console）。

    2026-12-09 实测：中转一时变慢，probe 只捕 URLError，而 socket 层抛的是 TimeoutError
    （**不是** URLError 的子类），于是整条 web 门禁无故红掉。
    """

    def _with_get(self, fake):
        original = MODULE.get
        MODULE.get = fake
        try:
            return MODULE.probe("any/model")
        finally:
            MODULE.get = original

    def test_timeout_returns_zero(self):
        def boom(*args, **kwargs):
            raise TimeoutError("timed out")
        self.assertEqual(self._with_get(boom), 0)

    def test_oserror_returns_zero(self):
        def boom(*args, **kwargs):
            raise OSError("network down")
        self.assertEqual(self._with_get(boom), 0)

    def test_urlerror_returns_zero(self):
        import urllib.error

        def boom(*args, **kwargs):
            raise urllib.error.URLError("refused")
        self.assertEqual(self._with_get(boom), 0)

    def test_timeout_is_not_urlerror_subclass(self):
        # 钉住根因：以为「捕 URLError 就够了」时，这里点明两者无关。
        import urllib.error
        self.assertFalse(issubclass(TimeoutError, urllib.error.URLError))

class JudgeMessageTest(unittest.TestCase):
    def test_body_only_is_plain(self):
        self.assertEqual(judge({"content": "可用"}), 2)

    def test_body_with_reasoning_is_ranked_later(self):
        self.assertEqual(judge({"content": "可用", "reasoning_content": "想了一下"}), 1)

    def test_blank_content_is_unavailable(self):
        self.assertEqual(judge({"content": "   ", "reasoning_content": "想"}), 0)

    def test_empty_message_is_unavailable(self):
        self.assertEqual(judge({}), 0)

    def test_long_reasoning_with_short_body_still_counts_as_available(self):
        """实测 opendesign 就是这种形状：正文两个字、推理 39 字。

        **它不能被判成不可用**——带推理只影响排位，不影响「能不能用」。
        旧的「正文短于推理一半就降级」写法在这一条上会把它排后甚至丢掉。
        """
        self.assertEqual(judge({"content": "可用", "reasoning_content": "推" * 39}), 1)


class RankModelsTest(unittest.TestCase):
    def test_plain_models_come_before_reasoned(self):
        ordered, reasoned = rank([(1, "reasoned-a"), (2, "plain-b")])
        self.assertEqual(ordered, ["plain-b", "reasoned-a"])
        self.assertEqual(reasoned, ["reasoned-a"])

    def test_reasoned_models_stay_as_candidates(self):
        """带推理的档必须在候选里——否则端点只有这类档时会误报「都不可用」。"""
        ordered, reasoned = rank([(1, "only-reasoned")])
        self.assertEqual(ordered, ["only-reasoned"])
        self.assertEqual(reasoned, ["only-reasoned"])

    def test_unavailable_models_are_dropped(self):
        ordered, reasoned = rank([(0, "dead"), (2, "plain")])
        self.assertEqual(ordered, ["plain"])
        self.assertEqual(reasoned, [])

    def test_order_within_each_group_is_stable(self):
        ordered, _ = rank([(1, "r1"), (2, "p1"), (1, "r2"), (2, "p2")])
        self.assertEqual(ordered, ["p1", "p2", "r1", "r2"])

    def test_nothing_available(self):
        ordered, reasoned = rank([(0, "a"), (0, "b")])
        self.assertEqual(ordered, [])
        self.assertEqual(reasoned, [])


if __name__ == "__main__":
    unittest.main()
