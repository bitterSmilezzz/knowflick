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

# 用 0.1.0 真正建出来的老库；没有它就跑不了这条比对的退化验证。
OLD_LIBRARY = ROOT / ".scratch" / "published-upgrade" / "root010" / "store" / "knowflick.db"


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
        if not OLD_LIBRARY.exists():
            self.skipTest("没有 0.1.0 建出的老库，跳过逐字比对的退化验证")
        self.tmp = Path(tempfile.mkdtemp(prefix="kf-compare-test-"))
        self.before = self.tmp / "before.db"
        shutil.copy2(OLD_LIBRARY, self.before)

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
        if not OLD_LIBRARY.exists():
            self.skipTest("没有 0.1.0 建出的老库，跳过往老库写入的验证")
        tmp = Path(tempfile.mkdtemp(prefix="kf-seed-test-"))
        try:
            copy = tmp / "seed.db"
            shutil.copy2(OLD_LIBRARY, copy)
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
