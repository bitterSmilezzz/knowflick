package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestPocFullTextSearch10kNotes100kChunks 是 NFR-PERF-04 / WP-04 的全尺寸基准（默认跳过）：
// 1 万篇笔记、每篇 10 个分块（共 10 万切片），测 FTS5 笔记搜索与分块搜索查询延迟。
// 运行方式：KF_POC_FTS=1 go test ./internal/library -run TestPocFullTextSearch10kNotes100kChunks -v -timeout 10m
func TestPocFullTextSearch10kNotes100kChunks(t *testing.T) {
	if os.Getenv("KF_POC_FTS") == "" {
		t.Skip("未设置 KF_POC_FTS，跳过 1 万笔记/10 万切片全文搜索基准")
	}
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	const (
		noteCount  = 10000
		chunksPer  = 10
		queries    = 40
		queryLimit = 10
	)
	genStart := time.Now()
	tx, err := lib.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("开始事务失败：%v", err)
	}
	noteStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO notes (id, title, body_md, notebook, tags_json, is_pinned, is_favorite, archived_at, source_material_id, current_revision, created_at, updated_at, is_deleted, deleted_at, exclude_from_profile)
		 VALUES (?,?,?,?,?,0,0,NULL,NULL,1,?,?,0,NULL,0)`)
	if err != nil {
		t.Fatalf("准备笔记写入失败：%v", err)
	}
	ftsNoteStmt, err := tx.PrepareContext(ctx, `INSERT INTO fts_notes (note_id, title, body) VALUES (?,?,?)`)
	if err != nil {
		t.Fatalf("准备笔记索引写入失败：%v", err)
	}
	chunkStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO note_chunks (note_id, chunk_index, content, char_start, char_end, content_revision) VALUES (?,?,?,?,?,1)`)
	if err != nil {
		t.Fatalf("准备分块写入失败：%v", err)
	}
	ftsChunkStmt, err := tx.PrepareContext(ctx, `INSERT INTO fts_note_chunks (note_id, chunk_index, content) VALUES (?,?,?)`)
	if err != nil {
		t.Fatalf("准备分块索引写入失败：%v", err)
	}
	for i := 0; i < noteCount; i++ {
		noteID := fmt.Sprintf("note-%05d", i)
		title := fmt.Sprintf("笔记 %05d 主题 concept%05d", i, i)
		var bodyBuilder strings.Builder
		var chunkTexts []string
		for c := 0; c < chunksPer; c++ {
			// 每块约 260 字符，含公共高频词 concept 与稀疏词 needle（每 10 篇 1 篇）和唯一词。
			chunkText := fmt.Sprintf("第%02d块 concept concept%05d chunk%02d 这是一段用于全文检索基准的中文正文内容，模拟真实笔记的分块长度与词项分布。", c, i, c)
			if i%10 == 0 {
				chunkText += " needle 稀有检索词"
			}
			chunkText += " 用于验证十万切片规模下的全文搜索性能与稳定性。"
			bodyBuilder.WriteString(chunkText)
			chunkTexts = append(chunkTexts, chunkText)
		}
		body := bodyBuilder.String()
		if _, err := noteStmt.ExecContext(ctx, noteID, title, body, "基准", "[]", 1000+int64(i), 1000+int64(i)); err != nil {
			t.Fatalf("写入笔记失败：%v", err)
		}
		if _, err := ftsNoteStmt.ExecContext(ctx, noteID, title, body); err != nil {
			t.Fatalf("写入笔记索引失败：%v", err)
		}
		for c, chunkText := range chunkTexts {
			if _, err := chunkStmt.ExecContext(ctx, noteID, c, chunkText, c*260, c*260+len(chunkText)); err != nil {
				t.Fatalf("写入分块失败：%v", err)
			}
			if _, err := ftsChunkStmt.ExecContext(ctx, noteID, c, chunkText); err != nil {
				t.Fatalf("写入分块索引失败：%v", err)
			}
		}
	}
	_ = noteStmt.Close()
	_ = ftsNoteStmt.Close()
	_ = chunkStmt.Close()
	_ = ftsChunkStmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatalf("提交基准数据失败：%v", err)
	}
	genElapsed := time.Since(genStart)
	var chunkTotal int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM note_chunks").Scan(&chunkTotal); err != nil {
		t.Fatalf("统计分块数失败：%v", err)
	}

	measure := func(name string, run func(index int) error) (time.Duration, time.Duration, time.Duration) {
		latencies := make([]time.Duration, 0, queries)
		for q := 0; q < queries; q++ {
			start := time.Now()
			if err := run(q); err != nil {
				t.Fatalf("%s 查询失败：%v", name, err)
			}
			latencies = append(latencies, time.Since(start))
		}
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		p50 := latencies[len(latencies)/2]
		p95 := latencies[int(float64(len(latencies))*0.95)-1]
		return p50, p95, latencies[len(latencies)-1]
	}
	noteP50, noteP95, noteMax := measure("笔记搜索", func(q int) error {
		_, err := lib.Search(ctx, "concept")
		return err
	})
	chunkP50, chunkP95, chunkMax := measure("分块搜索", func(q int) error {
		hits, err := lib.SearchChunks(ctx, "needle", queryLimit)
		if err != nil {
			return err
		}
		if len(hits) == 0 {
			return fmt.Errorf("需要命中至少一条分块")
		}
		return nil
	})
	t.Logf("NFR-PERF-04 基准 %d 篇笔记 / %d 切片：造数 %.2fs；笔记搜索(concept) p50=%s p95=%s max=%s；分块搜索(needle) p50=%s p95=%s max=%s",
		noteCount, chunkTotal, genElapsed.Seconds(),
		noteP50.Round(time.Millisecond), noteP95.Round(time.Millisecond), noteMax.Round(time.Millisecond),
		chunkP50.Round(time.Microsecond), chunkP95.Round(time.Microsecond), chunkMax.Round(time.Microsecond))
	if noteP95 > 300*time.Millisecond {
		t.Fatalf("笔记搜索 p95 %s 超过 NFR-PERF-04 目标 300ms", noteP95)
	}
	if chunkP95 > 300*time.Millisecond {
		t.Fatalf("分块搜索 p95 %s 超过 NFR-PERF-04 目标 300ms", chunkP95)
	}
}
