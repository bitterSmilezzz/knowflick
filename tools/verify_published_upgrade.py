#!/usr/bin/env python3
"""真跑一次「已发布的老版本 → 当前版本」的升级回归，并逐字比对内容。

`verify_library_upgrade.py` 用当前源码迁移老库，再用指定二进制只读回读，
但它要人自己准备老库。计划里「0.1.0 → 0.9 升级不丢库」这一项长期标着「未验」，
原因是**手上没有那些版本的安装包**——其实有：Release 页上就有。

这条工具把缺的那一步补上：下载已发布的 DMG → 用**那个版本自己的二进制**建库
（这样表结构一定是那个版本的，不是我照文档仿的）→ 按该版本的表结构写入真实内容
→ 用当前源码的可写入口迁移 → 逐字比对并用当前产物的只读 CLI 回读。

**这条工具证明什么**：老版产物建出的隔离库经当前源码迁移后，用户可见内容保留，
指定的当前产物可以通过只读 CLI 读回迁移后的库。

**不能证明什么**：
- 只覆盖 `--from-tag` 指定的那一版；
- 不证明升级失败后的回退（那靠升级前字节快照，见 `internal/library/upgrade_snapshot.go`）；
- 老版产物通过启动建库，当前版通过 `go run` 执行 `OpenForWrite`，不验当前安装包首启。

用法：
  python3 tools/verify_published_upgrade.py --from-tag workbench-v0.1.0 \\
    --new-binary apps/workbench-go/bin/knowflick
"""
import argparse
import hashlib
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
import verify_library_upgrade as upgrade  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
REPO = "bitterSmilezzz/knowflick"


def download(dmg: Path, tag: str, timeout: int) -> None:
    """从 Release 拉 macOS arm64 的 DMG；失败时给出真实原因而不是空文件。"""
    dmg.parent.mkdir(parents=True, exist_ok=True)
    result = subprocess.run(
        ["gh", "release", "download", tag, "--repo", REPO, "--pattern", "*macos-arm64.dmg",
         "--dir", str(dmg.parent), "--clobber"],
        capture_output=True, text=True, timeout=timeout,
    )
    if result.returncode != 0:
        raise RuntimeError(f"下载 {tag} 失败：{result.stderr.strip()[:400]}")
    found = list(dmg.parent.glob("*macos-arm64.dmg"))
    if not found:
        raise RuntimeError(f"下载 {tag} 后没找到 macOS arm64 DMG")
    if found[0] != dmg:
        shutil.move(str(found[0]), str(dmg))


def extract_app(dmg: Path, workdir: Path) -> Path:
    """挂载 DMG 取出 .app；不写入 /Applications（本验收只碰临时目录）。"""
    mount = workdir / "mount"
    mount.mkdir(parents=True, exist_ok=True)
    attach = subprocess.run(["hdiutil", "attach", "-nobrowse", "-readonly",
                             "-mountpoint", str(mount), str(dmg)],
                            capture_output=True, text=True)
    if attach.returncode != 0:
        raise RuntimeError(f"挂载失败：{attach.stderr.strip()[:300]}")
    try:
        apps = sorted(p for p in mount.glob("*.app"))
        if not apps:
            raise RuntimeError("DMG 里没有 .app")
        target = workdir / apps[0].name
        if target.exists():
            shutil.rmtree(target)
        shutil.copytree(apps[0], target, symlinks=True)
    finally:
        subprocess.run(["hdiutil", "detach", str(mount)], capture_output=True, text=True)
    return target


def binary_of(app: Path) -> Path:
    name = (app / "Contents" / "Info.plist")
    executable = app.name.removesuffix(".app")
    plist = subprocess.run(["/usr/libexec/PlistBuddy", "-c", "Print :CFBundleExecutable", str(name)],
                           capture_output=True, text=True)
    if plist.returncode == 0 and plist.stdout.strip():
        executable = plist.stdout.strip()
    return app / "Contents" / "MacOS" / executable


def build_old_library(binary: Path, data_root: Path, timeout: int) -> Path:
    """用老版本自己的二进制建库（隔离数据根，绝不碰用户库）。"""
    data_root.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(data_root))
    process = subprocess.Popen([str(binary)], env=env,
                               stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    db = data_root / "store" / "knowflick.db"
    # 等库出现：老版本首启会自己建库，但 GUI 起得比建库慢也说不定，两边都等。
    for _ in range(timeout * 4):
        if db.exists() and db.stat().st_size > 0:
            break
        if process.poll() is not None:
            break
        subprocess.run(["sleep", "0.25"], check=False)
    process.terminate()
    try:
        process.wait(timeout=15)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait(timeout=10)
    if not db.exists() or db.stat().st_size == 0:
        raise RuntimeError("老版本二进制没有建出资料库（可能它只在首次打开界面时才建库）")
    # WAL 里可能还压着内容；交给 sqlite 自己收尾，否则后续拷贝会漏数据。
    with sqlite3.connect(db) as conn:
        conn.execute("PRAGMA wal_checkpoint(TRUNCATE)")
    return db


def seed(db: Path) -> dict[str, int]:
    """按**这个老库自己的表结构**写入内容：不猜列名，缺列就跳过。

    空库升级证明不了「不丢数据」——这正是原先那条验收的软肋。
    """
    import json as jsonlib
    now = 1733000000000
    conn = sqlite3.connect(db)
    counts: dict[str, int] = {}
    try:
        for table in upgrade.CONTENT_TABLES:
            conn.execute(f'DELETE FROM "{table}"')
        columns = {table: [row[1] for row in conn.execute(f'PRAGMA table_info("{table}")').fetchall()]
                   for table in upgrade.CONTENT_TABLES}

        def insert(table: str, rows: list[dict]) -> None:
            cols = columns.get(table) or []
            if not cols:
                return
            sql = ('INSERT INTO "' + table + '" (' + ",".join(cols) + ") VALUES ("
                   + ",".join("?" * len(cols)) + ")")
            for row in rows:
                conn.execute(sql, [row.get(column) for column in cols])

        def dumps(value) -> str:
            return jsonlib.dumps(value, ensure_ascii=False)

        insert("notes", [
            {"id": "n1", "title": "升级回归甲", "body_md": "# 甲\n\n正文第一段，含「引号」与 emoji 🧪。\n\n- 条目一\n- 条目二",
             "notebook": "默认", "tags_json": dumps(["回归"]), "is_pinned": 0, "is_favorite": 1,
             "current_revision": 1, "created_at": now, "updated_at": now, "is_deleted": 0,
             "exclude_from_profile": 0},
            {"id": "n2", "title": "升级回归乙", "body_md": "正文乙：标点测试；句号。问号？叹号！",
             "notebook": "默认", "tags_json": dumps([]), "is_pinned": 1, "is_favorite": 0,
             "current_revision": 1, "created_at": now + 1, "updated_at": now + 1, "is_deleted": 0,
             "exclude_from_profile": 1},
            {"id": "n3", "title": "待删丙", "body_md": "被标记删除的笔记", "notebook": "默认",
             "tags_json": dumps([]), "is_pinned": 0, "is_favorite": 0, "archived_at": now + 5,
             "current_revision": 1, "created_at": now + 2, "updated_at": now + 2, "is_deleted": 1,
             "deleted_at": now + 9, "exclude_from_profile": 0},
        ])
        insert("materials", [
            {"id": "m1", "source_type": "clip", "title": "剪藏原文", "source_url": "https://example.test/a",
             "raw_text": "原文 A", "cleaned_markdown": "A 的 markdown", "content_hash": "hash-a",
             "metadata_json": dumps({"k": "v"}), "inbox_status": "inbox", "created_at": now,
             "updated_at": now, "version": 1, "is_deleted": 0},
            {"id": "m2", "source_type": "import", "title": "导入笔记", "source_url": "", "raw_text": "",
             "cleaned_markdown": "导入的 markdown 正文", "content_hash": "hash-b",
             "metadata_json": dumps({}), "inbox_status": "filed", "created_at": now,
             "updated_at": now, "version": 1, "is_deleted": 0},
        ])
        insert("cards", [
            {"id": "c1", "material_id": "m1", "category": "概念", "headline": "卡片标题一", "summary": "摘要一",
             "details": "细节一", "links_json": dumps([]), "tags_json": dumps(["t"]), "source": "ai",
             "swiped": "right", "is_favorite": 1, "favorited_at": now, "review_count": 3,
             "mastery_level": 2, "last_reviewed_at": now, "repetition": 2, "interval_days": 3,
             "ease_factor": 2.5, "stability": 250, "difficulty": 1.3, "subject": "科目", "branch": "分支",
             "level": 1, "track": "轨迹", "order_key": "o1", "prereq_json": dumps([]), "created_at": now,
             "updated_at": now, "version": 1, "is_deleted": 0},
            {"id": "c2", "material_id": "m2", "category": "事实", "headline": "卡片标题二", "summary": "摘要二",
             "details": "细节二", "links_json": dumps([]), "tags_json": dumps([]), "source": "manual",
             "seen_at": now, "swiped": "left", "is_favorite": 0, "review_count": 0, "mastery_level": 0,
             "repetition": 0, "interval_days": 0, "ease_factor": 2.5, "stability": 250, "difficulty": 1.3,
             "subject": "科目", "branch": "分支", "level": 1, "track": "轨迹", "order_key": "o2",
             "prereq_json": dumps([]), "created_at": now, "edited_at": now, "updated_at": now,
             "version": 1, "is_deleted": 0},
        ])
        if "review_events" in columns and columns["review_events"]:
            insert("review_events", [
                {"event_id": "e1", "card_id": "c1", "reviewed_at": now, "rating": "good",
                 "algorithm": "sm2", "project_ids_json": dumps([]), "project_attribution_complete": 0},
            ])
        if "note_revisions" in columns and columns["note_revisions"]:
            insert("note_revisions", [
                {"note_id": "n1", "revision": 1, "title": "升级回归甲", "body_md": "# 甲", "saved_at": now},
            ])
        meta_cols = [row[1] for row in conn.execute('PRAGMA table_info("meta")').fetchall()]
        if meta_cols:
            conn.execute('DELETE FROM meta WHERE key = ?', ("acceptance.seed",))
            conn.execute('INSERT INTO meta (key,value) VALUES (?,?)', ("acceptance.seed", "旧版写入"))
        conn.commit()
        for table in upgrade.CONTENT_TABLES:
            if columns.get(table):
                counts[table] = conn.execute(f'SELECT COUNT(*) FROM "{table}"').fetchone()[0]
        conn.execute("PRAGMA wal_checkpoint(TRUNCATE)")
    finally:
        conn.close()
    return counts


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def main() -> int:
    parser = argparse.ArgumentParser(description="从已发布版本升级到当前版本的回归")
    parser.add_argument("--from-tag", default="workbench-v0.1.0", help="已发布的老版本 tag")
    parser.add_argument("--new-binary", required=True, help="当前发布产物的二进制")
    parser.add_argument("--cache", default=str(ROOT / ".scratch" / "published-upgrade"),
                        help="DMG 与解包缓存目录（可重复使用）")
    parser.add_argument("--keep", action="store_true", help="保留临时库与解包产物")
    args = parser.parse_args()

    new_binary = Path(os.path.expanduser(args.new_binary)).resolve()
    if not os.access(new_binary, os.X_OK):
        emit(f"::error::当前二进制不可执行：{new_binary}", file=sys.stderr)
        return 1

    cache = Path(os.path.expanduser(args.cache))
    dmg = cache / f"{args.from_tag}-macos-arm64.dmg"
    if not dmg.exists():
        emit(f"下载已发布产物 {args.from_tag} …")
        try:
            download(dmg, args.from_tag, timeout=600)
        except RuntimeError as error:
            emit(f"::error::{error}", file=sys.stderr)
            return 1
    emit(f"已发布产物：{dmg.name}（{dmg.stat().st_size} 字节，SHA-256 {sha256(dmg)[:16]}…）")

    workdir = Path(tempfile.mkdtemp(prefix="kf-published-"))
    try:
        app = extract_app(dmg, workdir)
        old_binary = binary_of(app)
        if not os.access(old_binary, os.X_OK):
            emit(f"::error::老版本二进制不可执行：{old_binary}", file=sys.stderr)
            return 1
        lipo = subprocess.run(["lipo", "-info", str(old_binary)], capture_output=True, text=True)
        if "arm64" not in lipo.stdout:
            emit(f"::error::老版本产物不是 arm64：{lipo.stdout.strip()}", file=sys.stderr)
            return 1

        old_root = workdir / "old-data"
        old_db = build_old_library(old_binary, old_root, timeout=60)
        old_version = upgrade.user_version(old_db)
        old_tables = upgrade.tables(old_db)
        emit(f"用 {args.from_tag} 自己的二进制建库：user_version={old_version}，{len(old_tables)} 张表")

        seeded = seed(old_db)
        if not seeded or not seeded.get("notes"):
            emit("::error::没能在老库里写入内容——空库升级证明不了「不丢数据」", file=sys.stderr)
            return 1
        emit("已按该版本表结构写入：" + "、".join(f"{k}={v}" for k, v in seeded.items()))
        source_digest = sha256(old_db)

        # 拷贝之后才升级：无论结果如何，刚建出来的老库都不该被当前版本改写。
        copy_db = workdir / "upgrade.db"
        shutil.copy2(old_db, copy_db)
        upgraded, checked = upgrade.compare_content(old_db, copy_db)
        if upgraded:
            emit(f"::error::拷贝后尚未升级就出现差异（验收自身有问题）：{upgraded[0]}", file=sys.stderr)
            return 1
        if sha256(old_db) != source_digest:
            emit("::error::老库副本的源文件被改动", file=sys.stderr)
            return 1

        report_path = workdir / "upgrade-report.json"
        result = subprocess.run(
            [sys.executable, str(ROOT / "tools" / "verify_library_upgrade.py"),
             "--library", str(copy_db), "--binary", str(new_binary),
             "--json-out", str(report_path)],
            capture_output=True, text=True, timeout=900,
        )
        emit(result.stdout.strip())
        if result.returncode != 0:
            emit(result.stderr.strip()[:800], file=sys.stderr)
            emit("::error::升级回归未通过", file=sys.stderr)
            return 1
        if not report_path.exists():
            emit("::error::内层验收没有写出结构化结果，无法确认版本推进", file=sys.stderr)
            return 1
        report = json.loads(report_path.read_text(encoding="utf-8"))
        new_version = int(report.get("new_version", -1))
        if new_version <= old_version:
            emit(f"::error::升级没有推进 schema 版本（{report.get('old_version')} → {new_version}）",
                 file=sys.stderr)
            return 1
        checked_after = report.get("content_checked") or []
        emit(f"逐字比对通过（{len(checked_after)} 张表）：{', '.join(checked_after)}")
        emit(f"结论：{args.from_tag} 建出的库经当前源码迁移 {old_version} → {new_version}，"
             f"{report.get('tables_before')} → {report.get('tables_after')} 张表，"
             f"用户可见内容逐字一致；当前产物的只读 CLI 三条读路径都通："
             f"notes={report.get('notes_read')}、cards={report.get('cards_read')}、"
             f"stats(totalCards={report.get('stats_total_cards')}, "
             f"totalMaterials={report.get('stats_total_materials')})")
    finally:
        if args.keep:
            emit(f"临时目录保留：{workdir}")
        else:
            shutil.rmtree(workdir, ignore_errors=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
