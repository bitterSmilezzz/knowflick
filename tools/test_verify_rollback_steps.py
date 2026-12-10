#!/usr/bin/env python3
"""在隔离库上运行实际回滚验收入口，确认缺失的复制步骤会报错。"""
import io
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from unittest.mock import patch

import verify_rollback_steps as checker


class RollbackStepsTest(unittest.TestCase):
    def run_checker(self):
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()) as error:
            status = checker.main()
        return status, error.getvalue()

    def test_restores_both_versions(self):
        status, error = self.run_checker()
        self.assertEqual(status, 0, error)

    def test_missing_snapshot_copy_is_reported(self):
        self.assert_missing_copy("backups", None, "未能读回原数据")

    def test_missing_preserved_wal_is_reported(self):
        self.assert_missing_copy("keep-upgraded", checker.DB_NAME + "-wal", "未能读回升级后的数据")

    def assert_missing_copy(self, directory, filename, expected_error):
        copy = checker.shutil.copy2

        def skip_copy(src, dst):
            source = Path(src)
            if source.parent.name != directory or (filename is not None and source.name != filename):
                return copy(src, dst)
            return dst

        with patch.object(checker.shutil, "copy2", side_effect=skip_copy):
            status, error = self.run_checker()
        self.assertEqual(status, 1, error)
        self.assertIn(expected_error, error)


if __name__ == "__main__":
    unittest.main()
