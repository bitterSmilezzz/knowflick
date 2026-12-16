package library

import (
	"context"
	"path/filepath"
	"testing"
)

func TestSearchNoteChunksVectorIndexed(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	provider, model := "test", "vec-4"
	now := int64(1000)

	if _, err := lib.Upsert(ctx, Note{ID: "n1", Title: "笔记一", Body: "第一段内容讲向量检索。"}, 0, now); err != nil {
		t.Fatalf("创建笔记一失败：%v", err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "n2", Title: "笔记二", Body: "第二段内容讲会议纪要。"}, 0, now+1); err != nil {
		t.Fatalf("创建笔记二失败：%v", err)
	}
	chunkOf := func(noteID string) NoteChunkText {
		t.Helper()
		var item NoteChunkText
		if err := lib.db.QueryRowContext(ctx,
			"SELECT note_id, chunk_index, content, content_revision FROM note_chunks WHERE note_id = ? ORDER BY chunk_index LIMIT 1",
			noteID).Scan(&item.NoteID, &item.ChunkIndex, &item.Content, &item.ContentRevision); err != nil {
			t.Fatalf("读取分块失败：%v", err)
		}
		return item
	}

	// 没有向量时返回空切片。
	if hits, err := lib.SearchNoteChunksVectorIndexed(ctx, []float32{1, 0, 0, 0}, provider, model, 5, 2); err != nil || len(hits) != 0 {
		t.Fatalf("空向量库应返回空：%+v %v", hits, err)
	}

	c1, c2 := chunkOf("n1"), chunkOf("n2")
	saved, err := lib.SaveNoteChunkEmbeddings(ctx, []NoteChunkEmbeddingItem{
		{NoteID: "n1", ChunkIndex: c1.ChunkIndex, ContentRevision: c1.ContentRevision, Embedding: []float32{1, 0, 0, 0}},
		{NoteID: "n2", ChunkIndex: c2.ChunkIndex, ContentRevision: c2.ContentRevision, Embedding: []float32{0, 1, 0, 0}},
	}, provider, model)
	if err != nil || saved != 2 {
		t.Fatalf("保存向量失败：saved=%d err=%v", saved, err)
	}

	hits, err := lib.SearchNoteChunksVectorIndexed(ctx, []float32{1, 0, 0, 0}, provider, model, 5, 2)
	if err != nil || len(hits) != 2 {
		t.Fatalf("检索失败：%+v %v", hits, err)
	}
	if hits[0].NoteID != "n1" || hits[0].NoteTitle != "笔记一" || hits[0].Content != c1.Content || hits[0].ChunkIndex != c1.ChunkIndex {
		t.Fatalf("首条命中不符：%+v", hits[0])
	}
	hits2, err := lib.SearchNoteChunksVectorIndexed(ctx, []float32{0, 1, 0, 0}, provider, model, 5, 2)
	if err != nil || len(hits2) != 2 || hits2[0].NoteID != "n2" {
		t.Fatalf("第二个查询命中不符：%+v %v", hits2, err)
	}

	// 更新笔记一正文（新修订 → 旧向量过期），索引指纹变化后自动重建，只剩笔记二。
	if _, err := lib.Upsert(ctx, Note{ID: "n1", Title: "笔记一", Body: "改写后的内容讲设计风格。"}, 1, now+2000); err != nil {
		t.Fatalf("更新笔记一失败：%v", err)
	}
	hits, err = lib.SearchNoteChunksVectorIndexed(ctx, []float32{1, 0, 0, 0}, provider, model, 5, 2)
	if err != nil || len(hits) != 1 || hits[0].NoteID != "n2" {
		t.Fatalf("过期向量应被过滤：%+v %v", hits, err)
	}
	// 写入新修订的向量后重新可检索，且内容是新正文。
	c1new := chunkOf("n1")
	if _, err := lib.SaveNoteChunkEmbeddings(ctx, []NoteChunkEmbeddingItem{
		{NoteID: "n1", ChunkIndex: c1new.ChunkIndex, ContentRevision: c1new.ContentRevision, Embedding: []float32{1, 0, 0, 0}},
	}, provider, model); err != nil {
		t.Fatalf("保存新向量失败：%v", err)
	}
	hits, err = lib.SearchNoteChunksVectorIndexed(ctx, []float32{1, 0, 0, 0}, provider, model, 5, 2)
	if err != nil || len(hits) != 2 || hits[0].NoteID != "n1" || hits[0].Content != c1new.Content {
		t.Fatalf("新向量检索不符：%+v %v", hits, err)
	}

	// 软删除笔记二后不再出现。
	if _, err := lib.Delete(ctx, "n2", now+3000); err != nil {
		t.Fatalf("删除笔记二失败：%v", err)
	}
	hits, err = lib.SearchNoteChunksVectorIndexed(ctx, []float32{0, 1, 0, 0}, provider, model, 5, 2)
	if err != nil || len(hits) != 1 || hits[0].NoteID != "n1" {
		t.Fatalf("软删除笔记不应返回：%+v %v", hits, err)
	}

	// 参数与维度边界。
	if out, err := lib.SearchNoteChunksVectorIndexed(ctx, nil, provider, model, 5, 2); err != nil || len(out) != 0 {
		t.Fatalf("空查询应返回空：%+v %v", out, err)
	}
	if out, err := lib.SearchNoteChunksVectorIndexed(ctx, []float32{1, 0}, provider, model, 5, 2); err != nil || len(out) != 0 {
		t.Fatalf("维度不匹配应返回空：%+v %v", out, err)
	}
}
