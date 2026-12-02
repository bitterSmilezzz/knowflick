package library

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/creds"
)

// 备份包**绝不能**带上凭据。
//
// 为什么值得一条回归：凭据当前落在 `<库父目录>/credentials/` 下（库名为 store 时），
// 而备份只打包库目录内的数据库与附件——结构上就不含它。但这条「结构性保证」
// 一旦被后来的人改路径规则破坏，泄露是静默的：用户把 .kfbackup 发给别人做
// 「帮我看下这个库」时，API key、邮箱密码、WebDAV 应用密码会一起出去。
//
// 所以这里**真的把凭据放到那个位置**，再导出整包并逐条目检查。
//
// 如实说明一条退化验证的结论（2026-12-02 实测）：把凭据文件挪到**库目录内**，
// 本用例**仍然通过**——因为备份是按数据库与附件清单采集的，不扫目录。
// 也就是说这条用例守的是「备份不按目录遍历」这个结构，
// 而**不是** creds.File 的路径规则本身。若将来备份改成「打包整个库目录」，
// 它会立刻红；若只是凭据路径规则变了，它不会红。两条断言不要混为一谈。
func TestSystemBackupExcludesCredentials(t *testing.T) {
	ctx := context.Background()
	lib, dir := newDocumentLibrary(t)
	// 夹具库里登记了附件引用，备份会去读它；缺文件会让导出直接失败。
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	// 模拟用户在应用里配过模型密钥、邮箱密码与 WebDAV 应用密码。
	for _, name := range []string{creds.APIKeyFile, "mail-abc", "webdav.credential"} {
		path := creds.File(dir, name)
		if err := creds.Write(dir, name, "SECRET-VALUE-"+name); err != nil {
			t.Fatalf("写凭据 %s: %v", name, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("凭据应落在 %s: %v", path, err)
		}
	}

	var buf bytes.Buffer
	if err := lib.WriteSystemBackupV4(ctx, &buf, dir, time.UnixMilli(1_700_000_000_000)); err != nil {
		t.Fatalf("导出备份: %v", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("读回备份包: %v", err)
	}
	for _, file := range reader.File {
		// 条目名或内容里都不该出现凭据路径或凭据值。
		if strings.Contains(file.Name, "credentials") {
			t.Fatalf("备份包里出现了凭据路径：%s", file.Name)
		}
		if !file.FileInfo().IsDir() {
			rc, err := file.Open()
			if err != nil {
				t.Fatalf("打开条目 %s: %v", file.Name, err)
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatalf("读条目 %s: %v", file.Name, err)
			}
			if bytes.Contains(data, []byte("SECRET-VALUE-")) {
				t.Fatalf("备份条目 %s 里出现了凭据内容", file.Name)
			}
		}
	}
}
