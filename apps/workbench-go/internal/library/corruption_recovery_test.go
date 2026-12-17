package library

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/archive"
)

// TestCorruptedDatabaseFileIsDetectedAndRecoverableFromBackup 做「文件系统损坏级」注入：
// 先导出一份备份，再把数据库文件按三种真实损坏形态改坏（截断、中间页清零、页头写垃圾），
// 每种都必须被检出（打不开或 quick_check 非 ok，绝不能是 ok），最后用备份把内容恢复回来。
//
// 这仍不等于物理掉电验证，但把「损坏 → 检出 → 从备份恢复」这条闭环自动化了，可在 CI 复跑。
func TestCorruptedDatabaseFileIsDetectedAndRecoverableFromBackup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	lib, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	const noteCount = 40
	for i := 0; i < noteCount; i++ {
		if _, err := lib.Upsert(ctx, Note{
			ID:    "n" + string(rune('a'+i%26)) + string(rune('0'+i/26)),
			Title: "笔记 " + strings.Repeat("内容", i+1),
			Body:  strings.Repeat("正文段落 ", 200+i),
		}, 0, int64(1000+i)); err != nil {
			t.Fatalf("写入第 %d 篇失败：%v", i, err)
		}
	}
	var backup bytes.Buffer
	if err := lib.WriteSystemBackupV4(ctx, &backup, dir, time.UnixMilli(5000)); err != nil {
		t.Fatalf("导出备份失败：%v", err)
	}
	backupBytes := backup.Bytes()
	if err := lib.Close(); err != nil {
		t.Fatalf("关闭失败：%v", err)
	}
	// 关闭后 WAL 应已归并；留着它会让「改了主库文件却读到 WAL」的假阴性出现。
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(path + suffix); err == nil {
			t.Fatalf("关闭后仍存在 %s，损坏注入会读到旧内容：%s", suffix, path+suffix)
		}
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取原库失败：%v", err)
	}
	if len(original) < 8*4096 {
		t.Fatalf("库文件太小，测不到中间页：%d 字节", len(original))
	}

	corruptions := []struct {
		name  string
		apply func(data []byte) []byte
	}{
		{
			name: "截断",
			apply: func(data []byte) []byte {
				return append([]byte(nil), data[:len(data)*3/5]...)
			},
		},
		{
			name: "中间页清零",
			apply: func(data []byte) []byte {
				out := append([]byte(nil), data...)
				start := (len(out) / 4096 / 2) * 4096
				for i := start; i < start+4096 && i < len(out); i++ {
					out[i] = 0
				}
				return out
			},
		},
		{
			name: "页头写垃圾",
			apply: func(data []byte) []byte {
				out := append([]byte(nil), data...)
				for i := 100; i < 500 && i < len(out); i++ {
					out[i] = 0xA5
				}
				return out
			},
		},
	}

	for _, corruption := range corruptions {
		t.Run(corruption.name, func(t *testing.T) {
			if err := os.WriteFile(path, corruption.apply(original), 0o600); err != nil {
				t.Fatalf("写入损坏文件失败：%v", err)
			}
			if detected := corruptionDetected(ctx, path); !detected {
				t.Fatalf("损坏「%s」没有被检出：库被判成健康", corruption.name)
			}
			// 恢复闭环：损坏库不要了，用损坏前导出的备份把内容装进新库。
			parsed, err := archive.ReadSystemBackup(backupBytes)
			if err != nil {
				t.Fatalf("备份包读不出来：%v", err)
			}
			target, targetDir := emptyTargetLibrary(t)
			if _, err := target.RestoreCoreBackup(ctx, parsed, targetDir); err != nil {
				t.Fatalf("从备份恢复失败：%v", err)
			}
			var count int
			if err := target.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes").Scan(&count); err != nil {
				t.Fatalf("统计恢复后的笔记失败：%v", err)
			}
			if count != noteCount {
				t.Fatalf("恢复后笔记数=%d，期望 %d", count, noteCount)
			}
			if quick, err := target.QuickCheck(ctx); err != nil || quick != "ok" {
				t.Fatalf("恢复后 quick_check=%q err=%v", quick, err)
			}
		})
	}

	// 备份包本身被改坏时必须拒绝，而不是「恢复出一半数据」。
	tampered := append([]byte(nil), backupBytes...)
	for i := len(tampered) / 2; i < len(tampered)/2+64 && i < len(tampered); i++ {
		tampered[i] ^= 0xFF
	}
	if _, err := archive.ReadSystemBackup(tampered); err == nil {
		t.Fatal("被篡改的备份包不该被接受")
	}
}

// corruptionDetected 返回这份库是否被认出损坏：打不开或 quick_check 非 ok 都算检出。
func corruptionDetected(ctx context.Context, path string) bool {
	lib, err := Open(ctx, path)
	if err != nil {
		return true
	}
	defer func() { _ = lib.Close() }()
	quick, err := lib.QuickCheck(ctx)
	if err != nil {
		return true
	}
	return quick != "ok"
}
