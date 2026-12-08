#!/usr/bin/env python3
"""E2 的真实模型端点验收入口。

只做三件事：探测本机回环端点的模型列表、逐个试到一次能直接返回正文的、
再交给 Go 侧的端到端用例（它打的是项目自己的 CompleteChat / 出卡提示词）。

默认自动选模型。设置 KF_MODEL_E2E_MODEL 可指定完整模型名，只验该模型。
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

def auto_select_model(models):
    scored = [(probe(model), model) for model in models]
    # 维持自动选型时的偏好，明确指定模型时直接跑端到端验收。
    return next((model for score, model in scored if score == 2), None) or next(
        (model for score, model in scored if score == 1), None
    )

def main():
    if not ENDPOINT.startswith("http://127.0.0.1:"):
        emit("::error::此验收入口需要本机回环端点（http://127.0.0.1:端口）", file=sys.stderr)
        return 1
    try:
        models = [item["id"] for item in get(BASE + "/models").get("data", [])]
    except Exception as exc:
        emit(f"::error::读不到本机端点 {BASE} 的模型列表：{exc}", file=sys.stderr)
        return 1
    if not models:
        emit(f"::error::{BASE} 没有返回任何模型", file=sys.stderr)
        return 1
    chosen = os.environ.get("KF_MODEL_E2E_MODEL", "").strip()
    if chosen:
        if chosen not in models:
            emit(f"::error::端点没有列出指定模型 {chosen}，请核对模型名称", file=sys.stderr)
            return 1
    else:
        chosen = auto_select_model(models)
    if chosen is None:
        emit("::error::端点上的模型都没能返回正文——端点不可用，或需要更大的 max_tokens", file=sys.stderr)
        return 1
    emit(f"端到端用例选中的模型：{chosen}（端点共 {len(models)} 个）")
    env = {**os.environ, "KF_MODEL_E2E_ENDPOINT": ENDPOINT, "KF_MODEL_E2E_MODEL": chosen}
    rc = subprocess.run(["go", "test", "-count=1", "-timeout", "300s", "-v", "-run", "^TestRealModelEndpointEndToEnd$", "."], cwd=GO, env=env).returncode
    if rc != 0:
        return rc
    # 能证明「真的出网」的只有上游自己的路由日志：本机端点通过不代表外部真的答了。
    # 这段是**尽力而为**：日志位置因环境而异，读不到就打一句「未核对」，不当成失败。
    route_dir = os.path.expanduser("~/.config/magpie/routing")
    latest = None
    try:
        files = sorted(Path(route_dir).glob("*.jsonl*"), reverse=True)
        if files:
            import gzip
            opener = gzip.open if files[0].suffix == ".gz" else open
            with opener(files[0], "rt", encoding="utf-8") as fh:
                for line in fh:
                    try:
                        record = json.loads(line)
                    except json.JSONDecodeError:
                        continue
                    if record.get("model") == chosen:
                        latest = record
    except Exception:
        latest = None
    if latest is None:
        emit("未核对上游路由日志（读不到或没有本模型的记录）——「真的出网」这条没有独立佐证", file=sys.stderr)
        return 0
    provider = latest.get("provider")
    status = latest.get("status")
    if status != 200:
        emit(f"::error::上游路由日志显示 status={status}（provider={provider}），请求没有成功", file=sys.stderr)
        return 1
    emit(f"上游路由日志核对：provider={provider} status={status} model={chosen}")
    return 0

if __name__ == "__main__":
    sys.exit(main())
