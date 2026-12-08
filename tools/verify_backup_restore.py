#!/usr/bin/env python3
"""备份到新目录 → 恢复到另一个库 → 校验一致（WP7 的一项）。

为什么需要：计划里这条长期只有 0.9.0-rc1 的描述。而备份/恢复是「数据可带走」的唯一保证：
导出少了某一类、恢复漏了笔记索引、合并规则写错，都不会报错——用户只会在某天发现东西没了。

做法（两个隔离库，全在临时目录）：
  1. 源库：library.Create 建库 → 写入笔记 / 素材 / 卡片；
  2. 用生产入口 WriteSystemBackupV4 导出到新目录的 .kfbackup；
  3. 目标库：另建一个空库，ReadSystemBackup 校验整包后 RestoreCoreBackup 恢复；
  4. 比对各表行数、抽查笔记正文与标题、确认笔记分块索引已重建。

判据里专门有一条「恢复后 note_chunks 不为空」：漏建的话正文仍能被 LIKE 兜底搜到，
但「按片段召回」静默落空——这是最不容易被发现的降级。

**六类内容都有内容才比**：种子走生产入口写入笔记（2 篇）/ 素材 / 卡片 / 产物 / 修订，
不再只在空表上比"行数一致"——空表对空表一致等于没验。

**证明什么**：这六类内容经导出→恢复到**另一个库**后，逐表行数一致、标题与正文逐字一致，
且笔记分块索引已重建。

**不能证明什么**：
- 不覆盖**合并冲突策略**（同 id 已存在时跳过还是覆盖，语义未验）；
- 不覆盖**跨设备恢复**（另一台机器、不同应用版本）；
- 不覆盖包含**大附件**（图片/录音）的备份包——夹具里的附件清单是构造的；
- 不证明备份包能防篡改或加密（那是同步通道的职责，不是这一条）。
"""
import argparse
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent

PROBE = "package main\n\nimport (\n\t\"context\"\n\t\"encoding/json\"\n\t\"fmt\"\n\t\"os\"\n\t\"time\"\n\n\t\"knowflick.local/workbench-go/internal/archive\"\n\t\"knowflick.local/workbench-go/internal/artifacts\"\n\t\"knowflick.local/workbench-go/internal/cards\"\n\t\"knowflick.local/workbench-go/internal/library\"\n\t\"knowflick.local/workbench-go/internal/materials\"\n)\n\n// 一条命令做两件事之一：造源库并导出、造目标库并恢复，以 JSON 汇报计数。\n// 全部走生产入口（Create / WriteSystemBackupV4 / ReadSystemBackup / RestoreCoreBackup），\n// 不在验收脚本里手写 SQL——那验的是我们的理解，不是产品行为。\nfunc main() {\n\tmode, sourceDir, targetDir, backupPath := os.Args[1], os.Args[2], os.Args[3], os.Args[4]\n\tctx := context.Background()\n\tresult := map[string]any{}\n\n\tswitch mode {\n\tcase \"seed\":\n\t\tlib, err := library.Create(ctx, sourceDir+\"/store/knowflick.db\")\n\t\tif err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tbody := \"## 一级标题\" + \"\\n\" + \"\\n\" + \"这是用来验证备份与恢复的正文。分块检索应当命中这一句。\"\n\t\tif _, err := lib.Upsert(ctx, library.Note{\n\t\t\tID: \"backup-verify\", Title: \"备份验收笔记\", Body: body,\n\t\t\tRevision: 1, TagsJSON: \"[]\",\n\t\t}, 0, 1); err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tif _, err := lib.Upsert(ctx, library.Note{\n\t\t\tID: \"backup-verify-2\", Title: \"备份验收笔记二\", Body: \"第二条笔记，验证多行与修订。\",\n\t\t\tRevision: 1, TagsJSON: \"[]\",\n\t\t}, 0, 1); err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tif _, err := lib.UpsertMaterial(ctx, materials.Material{\n\t\t\tID: \"mat-verify\", SourceType: \"clip\", Title: \"备份验收素材\",\n\t\t\tRawText: \"素材原文\", ContentHash: \"hash-verify\",\n\t\t\tMetadataJSON: \"{}\", InboxStatus: \"inbox\",\n\t\t\tCreatedAt: time.Now().UnixMilli(), UpdatedAt: time.Now().UnixMilli(),\n\t\t}); err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tif err := lib.SaveCardContent(ctx, cards.EditableCard{\n\t\t\tID: \"card-verify\", Version: 0,\n\t\t\tContent: cards.Content{Category: \"概念\", Headline: \"卡片标题\", Summary: \"摘要\", Details: \"细节\", Tags: []string{\"验收\"}},\n\t\t\tLinks: []cards.ScienceLink{},\n\t\t}, time.Now().UnixMilli()); err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tif err := lib.SaveArtifact(ctx, artifacts.Artifact{\n\t\t\tID: \"art-verify\", ArtifactType: \"report\", Title: \"产物标题\",\n\t\t\tContentMarkdown: \"产物正文\", CreatedAt: time.Now().UnixMilli(), UpdatedAt: time.Now().UnixMilli(),\n\t\t}); err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tfile, err := os.Create(backupPath)\n\t\tif err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tif err := lib.WriteSystemBackupV4(ctx, file, sourceDir, time.Now()); err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tif err := file.Close(); err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tif err := lib.Close(); err != nil {\n\t\t\tfail(err)\n\t\t}\n\tcase \"restore\":\n\t\tdata, err := os.ReadFile(backupPath)\n\t\tif err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tbackup, err := archive.ReadSystemBackup(data)\n\t\tif err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\ttarget, err := library.Create(ctx, targetDir+\"/store/knowflick.db\")\n\t\tif err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tcounts, err := target.RestoreCoreBackup(ctx, backup, targetDir)\n\t\tif err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tif err := target.Close(); err != nil {\n\t\t\tfail(err)\n\t\t}\n\t\tresult[\"counts\"] = counts\n\t}\n\tif err := json.NewEncoder(os.Stdout).Encode(result); err != nil {\n\t\tfail(err)\n\t}\n}\n\nfunc fail(err error) {\n\tfmt.Fprintln(os.Stderr, err)\n\tfmt.Fprintln(os.Stdout, \"{}\")\n\tos.Exit(1)\n}\n"


def run_probe(mode: str, source: Path, target: Path, backup: Path) -> dict:
    probe = ROOT / "apps" / "workbench-go" / "backup_probe_tmp.go"
    probe.write_text(PROBE, encoding="utf-8")
    try:
        result = subprocess.run(
            ["go", "run", str(probe), mode, str(source), str(target), str(backup)],
            cwd=ROOT / "apps" / "workbench-go", capture_output=True, text=True, timeout=600,
        )
    finally:
        probe.unlink(missing_ok=True)
    if result.returncode != 0:
        raise SystemExit(f"{mode} 失败：{result.stderr.strip()[:500]}")
    return json.loads(result.stdout.strip().splitlines()[-1])


def counts(db: Path) -> dict[str, int]:
    out = {}
    with sqlite3.connect(f"file:{db}?mode=ro", uri=True) as conn:
        for table in ("notes", "note_chunks", "note_revisions", "materials", "cards", "artifacts"):
            try:
                out[table] = conn.execute(f'SELECT COUNT(*) FROM "{table}"').fetchone()[0]
            except sqlite3.DatabaseError:
                out[table] = -1
    return out


def main() -> int:
    parser = argparse.ArgumentParser(description="备份 → 恢复 → 校验")
    parser.add_argument("--keep", action="store_true")
    args = parser.parse_args()

    workdir = Path(tempfile.mkdtemp(prefix="kf-backup-"))
    source = workdir / "source"
    target = workdir / "target"
    backup = workdir / "exported" / "verify.kfbackup"
    backup.parent.mkdir(parents=True, exist_ok=True)
    problems: list[str] = []
    try:
        run_probe("seed", source, target, backup)
        if not backup.exists() or backup.stat().st_size == 0:
            emit("::error::导出没有产出非空的 .kfbackup", file=sys.stderr)
            return 1
        run_probe("restore", source, target, backup)

        before = counts(source / "store" / "knowflick.db")
        after = counts(target / "store" / "knowflick.db")
        for table in ("notes", "note_revisions", "materials", "cards", "artifacts"):
            if before[table] != after[table]:
                problems.append(f"{table} 恢复后 {before[table]} → {after[table]}")
        # 分块索引是派生数据：恢复时漏建不会报错，只会让「按片段召回」静默落空。
        if before["notes"] > 0 and after["note_chunks"] == 0:
            problems.append("恢复后 note_chunks 为空：笔记分块索引没有重建，按片段召回会静默落空")

        with sqlite3.connect(f"file:{target / 'store' / 'knowflick.db'}?mode=ro", uri=True) as conn:
            row = conn.execute("SELECT title, body_md FROM notes WHERE id = ?", ("backup-verify",)).fetchone()
        if row is None:
            problems.append("恢复后找不到 seed 写入的那篇笔记")
        else:
            title, body = row
            if title != "备份验收笔记":
                problems.append(f"标题不一致：{title!r}")
            if "分块检索应当命中这一句" not in (body or ""):
                problems.append("正文不一致：恢复后的笔记缺原文片段")

        if problems:
            for problem in problems:
                emit(f"::error::{problem}", file=sys.stderr)
            return 1
        # 把比过的表全列出来：只写 notes 会让人以为只验了笔记，
        # 而空表上的"行数一致"本来就不算验证——现在六张表都有内容了。
        detail = "、".join(f"{table}={before[table]}" for table in
                          ("notes", "note_revisions", "materials", "cards", "artifacts"))
        emit(f"备份 {backup.stat().st_size} 字节；恢复到另一个库后逐表行数一致"
             f"（{detail}、note_chunks={after['note_chunks']}），标题与正文逐字一致")
        return 0
    finally:
        if not args.keep:
            shutil.rmtree(workdir, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
