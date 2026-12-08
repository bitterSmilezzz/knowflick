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

def judge_message(message):
    """判定一条响应消息：0 不可用，1 正文出来了但带 reasoning_content，2 纯正文。

    **为什么保留这一档**：带推理的档会把 max_tokens 先花在 reasoning_content 上；
    64 token 的温和探测里正文很短，3200 token 的真实出卡才够。所以它们仍可作候选，
    只是排在纯正文档之后，并且**要打印出被排后的名字**——静默跳过会让
    「E2 用的是哪家」永远说不清（实测默认跑曾因此选中 codex，而真正要验的 OpenDesign 连试都没试）。
    """
    content = (message.get("content") or "").strip()
    if not content:
        return 0
    return 1 if (message.get("reasoning_content") or "").strip() else 2

def probe(model):
    """探测一个模型能否返回正文，返回 judge_message 的判定结果。"""
    body = json.dumps({"model": model, "messages": [{"role": "user", "content": "只回复两个字：可用"}], "max_tokens": 64}).encode()
    try:
        payload = get(ENDPOINT, body)
    except (urllib.error.URLError, TimeoutError, OSError, json.JSONDecodeError):
        # TimeoutError 不是 URLError 的子类（socket 层抛的），只捕 URLError 会让
        # 「中转一时慢」崩成 Traceback——2026-12-09 实测：门禁里的 test_windows_console
        # 会实跑本脚本，中转超时就让整条 web 门禁无故红掉。探测不到应当是 0 分，不是崩。
        return 0
    for choice in payload.get("choices") or []:
        score = judge_message(choice.get("message") or {})
        if score:
            return score
    return 0

def rank_models(scored):
    """按 (纯正文优先, 带推理次之) 排序，返回 (候选列表, 被排后的带推理档)。

    **纯函数**：不碰网络，便于被反向测试钉住（见 tools/test_verify_model_endpoint_e2e.py）。
    """
    plain = [model for score, model in scored if score == 2]
    reasoned = [model for score, model in scored if score == 1]
    return plain + reasoned, reasoned

def auto_select_model(models):
    scored = [(probe(model), model) for model in models]
    ordered, _ = rank_models(scored)
    return ordered[0] if ordered else None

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
        scored = [(probe(model), model) for model in models]
        ordered, reasoned = rank_models(scored)
        chosen = ordered[0] if ordered else None
        if reasoned:
            emit("以下档带 reasoning_content，排在纯正文档之后（探测只给 64 token，真实出卡用 3200）："
                 + "、".join(reasoned))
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
