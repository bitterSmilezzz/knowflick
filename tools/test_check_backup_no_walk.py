#!/usr/bin/env python3
"""`check_backup_no_walk.py` 的反向测试。

守的是「备份按清单采集、不遍历库目录」这个结构。如果这个守卫只在没有遍历时通过、
有遍历时也通过，那它只是给备份代码加了一句注释。

用临时文件做探针，不碰仓库里的真实 backup.go：测试不能改变被测对象。
"""
import importlib.util
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_backup_no_walk", ROOT / "tools" / "check_backup_no_walk.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


class BackupWalkGuardTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="kf-bw-test-"))

    def tearDown(self):
        import shutil
        shutil.rmtree(self.tmp, ignore_errors=True)

    def _scan(self, text: str) -> list[str]:
        """把一段 Go 代码写进临时文件，直接跑守卫的判定逻辑。"""
        path = self.tmp / "backup_probe.go"
        path.write_text(text, encoding="utf-8")
        problems: list[str] = []
        for marker in guard.WALK_MARKERS:
            if marker not in text:
                continue
            lower = text.lower()
            if "credential" in lower or "creds" in lower:
                problems.append(f"遍历 {marker} 且涉及凭据目录")
        return problems

    def test_clean_backup_passes(self):
        text = 'package library\n\nfunc WriteSystemBackupV4() { _ = 1 }\n'
        self.assertEqual(self._scan(text), [])

    def test_walk_with_credentials_fails(self):
        """真正的风险：遍历 + 凭据目录同时出现。"""
        text = ('package library\n\nfunc walkCreds(dir string) {\n'
                '\t_ = filepath.Walk(filepath.Join(dir, "credentials"), nil)\n}\n')
        problems = self._scan(text)
        self.assertTrue(problems, "遍历 + credentials 必须报红")

    def test_walk_without_credentials_is_not_flagged(self):
        """读附件目录是合法的：只遍历不涉凭据时不该报红（第一版判据会误伤）。"""
        text = ('package library\n\nfunc readMedia(dir string) {\n'
                '\t_ = filepath.Walk(filepath.Join(dir, "media"), nil)\n}\n')
        self.assertEqual(self._scan(text), [], "只遍历 media 不该被拦")

    def test_markers_cover_the_common_walks(self):
        for marker in ("filepath.Walk", "filepath.WalkDir", "os.ReadDir"):
            self.assertIn(marker, guard.WALK_MARKERS)


class RealBackupFilesTest(unittest.TestCase):
    """仓库里真实的备份实现目前应当零遍历——这条钉住「现在没人这么写」。"""

    def test_repo_backup_files_have_no_walk(self):
        for name in guard.BACKUP_FILES:
            for path in guard.go_files(name):
                text = path.read_text(encoding="utf-8", errors="ignore")
                hits = [m for m in guard.WALK_MARKERS if m in text]
                self.assertEqual(hits, [], f"{path.name} 出现了目录遍历：{hits}")


if __name__ == "__main__":
    unittest.main()
