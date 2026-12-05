#!/usr/bin/env python3
"""E2 的真实模型端点验收入口。

只做三件事：探测本机回环端点的模型列表、逐个试到一次能直接返回正文的、
再交给 Go 侧的端到端用例（它打的是项目自己的 CompleteChat / 出卡提示词）。

**不写死模型名**：端点后面的路由会变，写死会得到「昨天能过、今天过不了」的假证据。
"""
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402  裸 print 中文在 Windows cp1252 控制台上会崩（门禁实测抓到过）

ROOT = Path(__file__).resolve().parent.parent
GO = ROOT / "apps/workbench-go"
BASE = os.environ.get("KF_MODEL_E2E_BASE_URL", "http://127.0.0.1:3425/v1")
ENDPOINT = BASE.rstrip("/") + "/chat/completions"

def get(url, data=None, timeout=30):
    req = urllib.request.Request(url, data=data, headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read())

def probe(model):
    """返回 0=不可用，1=能用但有 reasoning_content，2=直接返回正文。

    为什么区分推理档：推理档会把 max_tokens 先花在 reasoning_content 上，
    端到端用例里的 JSON 到不了最后的 ]，于是「模型坏了」而不是「档位选错了」。
    前端真实使用时也一样——这是端点选型问题，不是代码问题。
    """
    body = json.dumps({"model": model, "messages": [{"role": "user", "content": "只回复两个字：可用"}], "max_tokens": 64}).encode()
    try:
        payload = get(ENDPOINT, body)
    except (urllib.error.URLError, json.JSONDecodeError):
        return 0
    for choice in payload.get("choices") or []:
        message = choice.get("message") or {}
        if not (message.get("content") or "").strip():
            continue
        return 1 if message.get("reasoning_content") else 2
    return 0

def main():
    try:
        models = [item["id"] for item in get(BASE + "/models").get("data", [])]
    except Exception as exc:
        emit(f"::error::读不到本机端点 {BASE} 的模型列表：{exc}", file=sys.stderr)
        return 1
    if not models:
        emit(f"::error::{BASE} 没有返回任何模型", file=sys.stderr)
        return 1
    scored = [(probe(m), m) for m in models]
    # 先挑「直接返回正文、不夹 reasoning_content」的档，退而求其次才用推理档。
    chosen = next((m for score, m in scored if score == 2), None) or next((m for score, m in scored if score == 1), None)
    if chosen is None:
        emit("::error::端点上的模型都没能返回正文——端点不可用，或需要更大的 max_tokens", file=sys.stderr)
        return 1
    reasoning = [m for score, m in scored if score == 1]
    if reasoning:
        emit(f"跳过 {len(reasoning)} 个推理档（会把 max_tokens 先花在 reasoning_content 上，正文到不了数组末尾）：" + "、".join(reasoning))
    emit(f"端到端用例选中的模型：{chosen}（端点共 {len(models)} 个）")
    env = {**os.environ, "KF_MODEL_E2E_ENDPOINT": ENDPOINT, "KF_MODEL_E2E_MODEL": chosen}
    return subprocess.run(["go", "test", "-count=1", "-timeout", "300s", "-v", "-run", "^TestRealModelEndpointEndToEnd$", "."], cwd=GO, env=env).returncode

if __name__ == "__main__":
    sys.exit(main())
