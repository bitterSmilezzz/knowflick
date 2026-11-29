package media

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 网页快照用的 media 接口：写入/读取/统计/删除都走既有路径纪律，
// 但 media/snapshot/ 下的文件**不能**出现在笔记附件列表里（那不是可插入的附件）。

func TestStoresAndRemovesSnapshotFiles(t *testing.T) {
	dir := t.TempDir()
	html, err := Save(dir, "snapshot", "text/html; charset=utf-8", []byte("<p>正文</p>"))
	if err != nil {
		t.Fatalf("保存快照正文: %v", err)
	}
	if !strings.HasPrefix(html, "media/snapshot/") || !strings.HasSuffix(html, ".html") {
		t.Fatalf("快照路径不符: %s", html)
	}
	text, err := Save(dir, "snapshot", "text/plain; charset=utf-8", []byte("正文"))
	if err != nil {
		t.Fatalf("保存快照文本: %v", err)
	}
	if !strings.HasSuffix(text, ".txt") {
		t.Fatalf("快照文本路径不符: %s", text)
	}
	body, err := Read(dir, html)
	if err != nil || string(body) != "<p>正文</p>" {
		t.Fatalf("读回快照正文: %q, %v", body, err)
	}
	size, found, err := Stat(dir, html)
	if err != nil || !found || size != int64(len("<p>正文</p>")) {
		t.Fatalf("统计快照正文: %d, %v, %v", size, found, err)
	}
	if _, found, err := Stat(dir, "media/snapshot/missing.html"); err != nil || found {
		t.Fatalf("不存在的快照应为未找到: %v, %v", found, err)
	}

	freed, err := Remove(dir, html)
	if err != nil || freed != int64(len("<p>正文</p>")) {
		t.Fatalf("删除快照正文: %d, %v", freed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(html))); !os.IsNotExist(err) {
		t.Fatalf("快照文件应已删除: %v", err)
	}
	// 重复删除幂等：返回 0 字节而不是报错。
	if freed, err := Remove(dir, html); err != nil || freed != 0 {
		t.Fatalf("重复删除: %d, %v", freed, err)
	}
}

func TestSnapshotFilesStayOutOfAttachmentList(t *testing.T) {
	dir := t.TempDir()
	if _, err := Save(dir, "snapshot", "text/html; charset=utf-8", []byte("<p>正文</p>")); err != nil {
		t.Fatalf("保存快照正文: %v", err)
	}
	if _, err := Save(dir, "image", "image/png", []byte{0x89, 0x50, 0x4e, 0x47}); err != nil {
		t.Fatalf("保存图片附件: %v", err)
	}
	items, err := List(dir)
	if err != nil {
		t.Fatalf("列出附件: %v", err)
	}
	if len(items) != 1 || !strings.HasPrefix(items[0].Path, "media/image/") {
		t.Fatalf("附件列表只应有图片，得到 %+v", items)
	}
}

// 路径越界一律拒绝：快照不是绕过 media 路径纪律的后门。
func TestSnapshotRejectsEscapingPaths(t *testing.T) {
	dir := t.TempDir()
	if _, err := Save(dir, "snapshot", "text/html; charset=utf-8", []byte("<p>正文</p>")); err != nil {
		t.Fatalf("保存快照正文: %v", err)
	}
	for _, path := range []string{
		"media/snapshot/../../knowflick.db",
		"/media/snapshot/x.html",
		"media/snapshot",
		"media/snapshot/./x.html",
	} {
		if _, err := Read(dir, path); err == nil {
			t.Fatalf("读越界路径应被拒绝: %s", path)
		}
		if _, _, err := Stat(dir, path); err == nil {
			t.Fatalf("统计越界路径应被拒绝: %s", path)
		}
		if _, err := Remove(dir, path); err == nil {
			t.Fatalf("删除越界路径应被拒绝: %s", path)
		}
	}
}
