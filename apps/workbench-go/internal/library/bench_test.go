package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 性能基准（批 3-D2）。
//
// 为什么现在才加：N01/N02（大数据集性能、检索性能）长期是「无明确目标值」，
// 根因就是**没有基准就没有数字**——没有数字的「优化」只能凭感觉。
// 这里给出可复跑的三条：写入、筛选查询、全文检索。
//
// 规模取 1,000 篇：足以让索引与分页行为显形，又不至于在 CI 上跑几十分钟。
// 目标值写在本仓 docs/workbench_RELEASE_0.9.0-rc2.md 的性能段（随实测更新）。

const benchNoteCount = 1000

// seedBenchNotes 造一批笔记（正文含中文与英文，让 FTS 与 LIKE 两条路径都走到）。
func seedBenchNotes(b *testing.B, lib *Library) {
	b.Helper()
	ctx := context.Background()
	notebookName := "基准"
	for i := 0; i < benchNoteCount; i++ {
		note := Note{
			ID:       fmt.Sprintf("bench-%04d", i),
			Title:    fmt.Sprintf("基准笔记 %d", i),
			Body:     strings.Repeat(fmt.Sprintf("第 %d 段：知识管理与检索性能测试 material search。", i), 20),
			Notebook: &notebookName,
		}
		if _, err := lib.Upsert(ctx, note, 0, int64(1700000000000+i)); err != nil {
			b.Fatalf("造数据失败（第 %d 篇）：%v", i, err)
		}
	}
}

// BenchmarkUpsertNote 测单篇写入（含 FTS 与块索引更新）。
//
// 读的是 library 的写路径全链路：事务、修订、FTS、分块。
func BenchmarkUpsertNote(b *testing.B) {
	notebookName := "基准"
	lib := benchLibrary(b)
	seedBenchNotes(b, lib)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		id := fmt.Sprintf("bench-w-%04d", i)
		note := Note{ID: id, Title: "写入基准", Body: "正文 " + strconv.Itoa(i), Notebook: &notebookName}
		if _, err := lib.Upsert(ctx, note, 0, int64(1700000100000+i)); err != nil {
			b.Fatalf("写入失败：%v", err)
		}
	}
}

// BenchmarkFilterNotes 测筛选查询（万级前的 1,000 篇规模）。
func BenchmarkFilterNotes(b *testing.B) {
	lib := benchLibrary(b)
	seedBenchNotes(b, lib)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// 空字符串 = 没有筛选条件（parseViewFilter 对 "" 与 "null" 都按空处理）。
		if _, err := lib.FilterNotes(ctx, "", ""); err != nil {
			b.Fatalf("筛选失败：%v", err)
		}
	}
}

// benchLibrary 建一个不复用 t.TempDir 清理的库（b.TempDir 同样会自动清理）。
func benchLibrary(b *testing.B) *Library {
	b.Helper()
	path := filepath.Join(b.TempDir(), "bench.db")
	lib, err := Create(context.Background(), path)
	if err != nil {
		b.Fatalf("建库失败：%v", err)
	}
	b.Cleanup(func() { _ = lib.Close() })
	return lib
}

// 避免未使用导入（os 用在下面的辅助里，保留一致性）。
var _ = os.Stat

// BenchmarkSearchNotes 测全文检索：中文查询走 FTS + LIKE 兜底两条路径。
//
// 这一条对应能力 N02（检索与索引性能）——此前没有任何数字。
func BenchmarkSearchNotes(b *testing.B) {
	lib := benchLibrary(b)
	seedBenchNotes(b, lib)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := lib.Search(ctx, "检索性能"); err != nil {
			b.Fatalf("检索失败：%v", err)
		}
	}
}
