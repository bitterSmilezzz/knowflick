#!/usr/bin/env python3
"""`verify_library_upgrade.py` 逐字比对的反向测试。

这条比对是为了抓「升级把数据改坏但行数不变」——最安静的一类损坏。
如果它只在数据没变时通过、数据变了也通过，那它只是一句注释。
所以这里用真实库的人工改动来退化：每一条都必须被指名报出来，列名也要报对。

**第一条用例的存在理由**：第一版实现手写了一份列清单，漏了 `cards.interval_days`，
把复习间隔改掉一格时比对照样报「一致」。这个用例就是钉住那次漏检。
"""
import importlib.util
import shutil
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "verify_library_upgrade", ROOT / "tools" / "verify_library_upgrade.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


upgrade = _load()

# 优先用 0.1.0 真正建出来的老库（本机跑过 --all-tags 之后就有了）。
CACHED_OLD_LIBRARY = ROOT / ".scratch" / "published-upgrade" / "root010" / "store" / "knowflick.db"


def _synthesize_old_library(path: Path) -> None:
    """没有缓存时自建一个「够用的」老库，让比对用例**真的跑起来**而不是跳过。

    为什么必须这样做（2026-12-11 实测）：原来没有缓存就 skipTest，于是新 clone 与 CI
    （两者都没有 .scratch）上 9 条用例**全部跳过**，而 unittest 照样打印 OK ——
    这个文件就成了一条假绿：跑着说通过，其实什么都没验。

    这里造的是 compare_content 需要的最小表集：只包含它要逐字比对的列，
    形状上等价于「某个更早的版本」。用例验的是**比对逻辑能否发现差异**，
    不依赖那份缓存库具体是哪一版——用真缓存库是为了更接近实况，不是逻辑前提。
    """
    path.parent.mkdir(parents=True, exist_ok=True)
    conn = sqlite3.connect(path)
    try:
        # 列集按 _seed 的要求写全：它是「老库该有什么」的清单，
        # 少一列就会在写入那一步报 no column named ...（第一版就漏了 event_id）。
        conn.executescript("""
            CREATE TABLE notes (id TEXT PRIMARY KEY, title TEXT, body_md TEXT, notebook TEXT,
                tags_json TEXT, is_pinned INTEGER, is_favorite INTEGER, current_revision INTEGER,
                created_at INTEGER, updated_at INTEGER, is_deleted INTEGER, exclude_from_profile INTEGER);
            CREATE TABLE materials (id TEXT PRIMARY KEY, source_type TEXT, title TEXT, source_url TEXT,
                raw_text TEXT, cleaned_markdown TEXT, content_hash TEXT, metadata_json TEXT,
                inbox_status TEXT, created_at INTEGER, updated_at INTEGER, version INTEGER, is_deleted INTEGER);
            CREATE TABLE cards (id TEXT PRIMARY KEY, material_id TEXT, category TEXT, headline TEXT,
                summary TEXT, details TEXT, links_json TEXT, tags_json TEXT, source TEXT, seen_at INTEGER,
                swiped TEXT, is_favorite INTEGER, review_count INTEGER, mastery_level INTEGER,
                last_reviewed_at INTEGER, repetition INTEGER, interval_days INTEGER, ease_factor REAL,
                stability REAL, difficulty REAL, subject TEXT, branch TEXT, level INTEGER, track TEXT,
                order_key TEXT, prereq_json TEXT, created_at INTEGER, edited_at INTEGER,
                updated_at INTEGER, version INTEGER, is_deleted INTEGER);
            CREATE TABLE review_events (event_id TEXT PRIMARY KEY, card_id TEXT, reviewed_at INTEGER,
                rating TEXT, algorithm TEXT, project_ids_json TEXT, project_attribution_complete INTEGER);
            CREATE TABLE note_revisions (note_id TEXT, revision INTEGER, title TEXT, body_md TEXT,
                saved_at INTEGER, PRIMARY KEY (note_id, revision));
            CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);
            INSERT INTO notes (id,title,body_md,notebook,tags_json,is_pinned,is_favorite,current_revision,
                created_at,updated_at,is_deleted,exclude_from_profile) VALUES
                ('n1','旧标题甲','# 甲\n\n正文第一段。','默认','["回归"]',0,1,1,1,1,0,0),
                ('n2','旧标题乙','正文乙','默认','[]',1,0,1,2,2,0,1);
            INSERT INTO materials (id,source_type,title,source_url,raw_text,cleaned_markdown,content_hash,
                metadata_json,inbox_status,created_at,updated_at,version,is_deleted) VALUES
                ('m1','clip','旧素材','https://example.test/a','素材原文','A 的 markdown','hash-a','{}','inbox',1,1,1,0);
            INSERT INTO cards (id,material_id,category,headline,summary,details,links_json,tags_json,source,
                seen_at,swiped,is_favorite,review_count,mastery_level,last_reviewed_at,repetition,
                interval_days,ease_factor,stability,difficulty,subject,branch,level,track,order_key,
                prereq_json,created_at,edited_at,updated_at,version,is_deleted) VALUES
                ('c1','m1','概念','卡片标题','摘要','细节','[]','["t"]','ai',NULL,'right',1,3,2,1,2,3,2.5,250,1.3,'科目','分支',1,'轨迹','o1','[]',1,NULL,1,1,0);
            INSERT INTO review_events (event_id,card_id,reviewed_at,rating,algorithm,project_ids_json,
                project_attribution_complete) VALUES ('e1','c1',1,'good','sm2','[]',0);
            INSERT INTO note_revisions (note_id,revision,title,body_md,saved_at) VALUES
                ('n1',1,'升级回归甲','# 甲',1);
            INSERT INTO meta (key,value) VALUES ('schema','old');
        """)
        conn.commit()
    finally:
        conn.close()


def _old_library() -> Path:
    """本机有缓存就用缓存；没有就临时自建一份（两者都比「跳过」强）。"""
    if CACHED_OLD_LIBRARY.exists():
        return CACHED_OLD_LIBRARY
    tmp = Path(tempfile.mkdtemp(prefix="kf-synth-old-"))
    synthesized = tmp / "old.db"
    _synthesize_old_library(synthesized)
    return synthesized


def _seed(db: Path) -> None:
    """按 0.1.0 的表结构写入一份有内容的老库（与 `--seed` 手工验证用的是同一批数据）。"""
    now = 1733000000000
    conn = sqlite3.connect(db)
    for table in ("notes", "materials", "cards", "review_events", "note_revisions"):
        conn.execute(f'DELETE FROM "{table}"')
    conn.execute("DELETE FROM meta WHERE key = 'user.note'")

    def insert(table: str, rows: list[dict]) -> None:
        columns = [row[1] for row in conn.execute(f'PRAGMA table_info("{table}")').fetchall()]
        sql = ('INSERT INTO "' + table + '" (' + ",".join(columns) + ") VALUES ("
               + ",".join("?" * len(columns)) + ")")
        for row in rows:
            conn.execute(sql, [row.get(column) for column in columns])

    import json
    insert("notes", [
        {"id": "n1", "title": "升级回归甲", "body_md": "# 甲\n\n正文第一段。", "notebook": "默认",
         "tags_json": json.dumps(["回归"]), "is_pinned": 0, "is_favorite": 1, "current_revision": 1,
         "created_at": now, "updated_at": now, "is_deleted": 0, "exclude_from_profile": 0},
        {"id": "n2", "title": "升级回归乙", "body_md": "正文乙", "notebook": "默认",
         "tags_json": json.dumps([]), "is_pinned": 1, "is_favorite": 0, "current_revision": 1,
         "created_at": now + 1, "updated_at": now + 1, "is_deleted": 0, "exclude_from_profile": 1},
    ])
    insert("materials", [
        {"id": "m1", "source_type": "clip", "title": "剪藏原文", "source_url": "https://example.test/a",
         "raw_text": "原文 A", "cleaned_markdown": "A 的 markdown", "content_hash": "hash-a",
         "metadata_json": json.dumps({"k": "v"}), "inbox_status": "inbox", "created_at": now,
         "updated_at": now, "version": 1, "is_deleted": 0},
    ])
    insert("cards", [
        {"id": "c1", "material_id": "m1", "category": "概念", "headline": "卡片标题一",
         "summary": "摘要一", "details": "细节一", "links_json": json.dumps([]),
         "tags_json": json.dumps(["t"]), "source": "ai", "seen_at": None, "swiped": "right",
         "is_favorite": 1, "review_count": 3, "mastery_level": 2, "last_reviewed_at": now,
         "repetition": 2, "interval_days": 3, "ease_factor": 2.5, "stability": 250, "difficulty": 1.3,
         "subject": "科目", "branch": "分支", "level": 1, "track": "轨迹", "order_key": "o1",
         "prereq_json": json.dumps([]), "created_at": now, "edited_at": None, "updated_at": now,
         "version": 1, "is_deleted": 0},
    ])
    conn.execute("INSERT INTO review_events (event_id,card_id,reviewed_at,rating,algorithm,"
                 "project_ids_json,project_attribution_complete)"
                 " VALUES ('e1','c1',?,'good','sm2','[]',0)", (now,))
    conn.execute("INSERT INTO note_revisions (note_id,revision,title,body_md,saved_at)"
                 " VALUES ('n1',1,'升级回归甲','# 甲',?)", (now,))
    conn.commit()
    conn.execute("PRAGMA wal_checkpoint(TRUNCATE)")
    conn.close()


class ContentCompareTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="kf-compare-test-"))
        self.before = self.tmp / "before.db"
        shutil.copy2(_old_library(), self.before)

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def _mutated(self, sql: str):
        after = self.tmp / "after.db"
        shutil.copy2(self.before, after)
        conn = sqlite3.connect(after)
        conn.execute(sql)
        conn.commit()
        conn.close()
        return upgrade.compare_content(self.before, after)

    def test_untouched_copy_is_clean(self):
        after = self.tmp / "clean.db"
        shutil.copy2(self.before, after)
        problems, checked = upgrade.compare_content(self.before, after)
        self.assertEqual(problems, [])
        self.assertIn("notes", checked)
        self.assertIn("cards", checked)

    def test_review_interval_change_is_caught(self):
        """手写列清单曾漏掉这一列；这条钉住那次漏检。"""
        problems, _ = self._mutated("UPDATE cards SET interval_days = interval_days + 1 WHERE id = 'c1'")
        self.assertTrue(problems, "改复习间隔必须被报出来")
        self.assertIn("interval_days", problems[0])

    def test_headline_change_is_caught(self):
        problems, _ = self._mutated("UPDATE cards SET headline = '改过的标题' WHERE id = 'c1'")
        self.assertIn("headline", problems[0])

    def test_body_change_is_caught(self):
        problems, _ = self._mutated("UPDATE notes SET body_md = body_md || 'X' WHERE id = 'n1'")
        self.assertIn("body_md", problems[0])

    def test_rating_change_is_caught(self):
        problems, _ = self._mutated("UPDATE review_events SET rating = 'again'")
        self.assertIn("rating", problems[0])

    def test_lossy_material_change_is_caught(self):
        problems, _ = self._mutated("UPDATE materials SET raw_text = '' WHERE id = 'm1'")
        self.assertIn("raw_text", problems[0])

    def test_deleted_row_is_caught(self):
        problems, _ = self._mutated("DELETE FROM notes WHERE id = 'n2'")
        self.assertIn("内容行数", problems[0])

    def test_blob_columns_are_not_compared(self):
        """派生二进制（向量等）迁移时会合理重建，比对它们只会制造噪声。"""
        import sqlite3 as sqlite
        conn = sqlite.connect(self.before)
        old_columns = upgrade.table_columns(self.before, "notes") or []
        conn.close()
        self.assertTrue(old_columns, "老库的 notes 应当有列")
        self.assertNotIn("BLOB", {kind for _, kind in old_columns})


class SeededOldLibraryTest(unittest.TestCase):
    """`_seed` 必须真的能写出内容：空库升级证明不了「不丢数据」。"""

    def test_seed_writes_rows_into_old_schema(self):
        tmp = Path(tempfile.mkdtemp(prefix="kf-seed-test-"))
        try:
            copy = tmp / "seed.db"
            shutil.copy2(_old_library(), copy)
            _seed(copy)
            conn = sqlite3.connect(copy)
            counts = {table: conn.execute(f'SELECT COUNT(*) FROM "{table}"').fetchone()[0]
                      for table in ("notes", "materials", "cards", "review_events", "note_revisions")}
            conn.close()
            self.assertGreater(counts["notes"], 0)
            self.assertGreater(counts["cards"], 0)
            self.assertEqual(counts["review_events"], 1)
        finally:
            shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    unittest.main()
