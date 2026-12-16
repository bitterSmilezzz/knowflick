package library

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"knowflick.local/workbench-go/internal/vectorindex"
)

type chunkEmbeddingKey struct {
	NoteID     string
	ChunkIndex int64
}

type chunkVectorCache struct {
	key   string
	index *vectorindex.Index
	keys  []chunkEmbeddingKey
}

// SearchNoteChunksVectorIndexed 用 IVF 索引做笔记分块向量召回（WP-04 PoC 接入）。
// 首次查询或索引指纹（行数/修订和/更新时间）变化时重建并缓存索引；命中后按 (note_id, chunk_index) 取回块内容。
// 没有向量数据时返回空切片。
func (l *Library) SearchNoteChunksVectorIndexed(ctx context.Context, query []float32, provider, model string, limit, nprobe int) ([]ChunkHit, error) {
	if len(query) == 0 || limit <= 0 {
		return []ChunkHit{}, nil
	}
	l.chunkIndexMu.Lock()
	defer l.chunkIndexMu.Unlock()

	const filterSQL = " FROM note_chunk_embeddings e " +
		"JOIN note_chunks n ON n.note_id = e.note_id AND n.chunk_index = e.chunk_index " +
		"JOIN notes n2 ON n2.id = e.note_id " +
		"WHERE n2.is_deleted = 0 AND e.dim = ? AND e.provider = ? AND e.model = ? " +
		"AND e.content_revision = n.content_revision"
	var count, revSum, maxUpdated int64
	if err := l.db.QueryRowContext(ctx,
		"SELECT COUNT(*), COALESCE(SUM(e.content_revision),0), COALESCE(MAX(e.updated_at),0)"+filterSQL,
		len(query), provider, model).Scan(&count, &revSum, &maxUpdated); err != nil {
		return nil, err
	}
	if count == 0 {
		l.chunkIndex = nil
		return []ChunkHit{}, nil
	}
	key := fmt.Sprintf("%s|%s|%d|%d|%d|%d", provider, model, len(query), count, revSum, maxUpdated)
	if l.chunkIndex == nil || l.chunkIndex.key != key || l.chunkIndex.index == nil || l.chunkIndex.index.Len() != int(count) {
		rows, err := l.db.QueryContext(ctx,
			"SELECT e.note_id, e.chunk_index, e.embedding"+filterSQL+" ORDER BY e.note_id ASC, e.chunk_index ASC",
			len(query), provider, model)
		if err != nil {
			return nil, err
		}
		vectors := make([][]float32, 0, count)
		keys := make([]chunkEmbeddingKey, 0, count)
		for rows.Next() {
			var item chunkEmbeddingKey
			var raw []byte
			if err := rows.Scan(&item.NoteID, &item.ChunkIndex, &raw); err != nil {
				rows.Close()
				return nil, err
			}
			vector := make([]float32, len(query))
			if len(raw) == len(query)*4 {
				for i := range vector {
					vector[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
				}
			}
			vectors = append(vectors, vector)
			keys = append(keys, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		idx, err := vectorindex.BuildWithContext(ctx, vectors, vectorindex.Options{Seed: 1, NProbe: nprobe}, nil)
		if err != nil {
			return nil, err
		}
		l.chunkIndex = &chunkVectorCache{key: key, index: idx, keys: keys}
	}
	if nprobe > 0 {
		l.chunkIndex.index.SetNProbe(nprobe)
	}
	hits, err := l.chunkIndex.index.Search(query, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ChunkHit, 0, len(hits))
	for _, hit := range hits {
		if hit.Index < 0 || hit.Index >= len(l.chunkIndex.keys) {
			continue
		}
		meta := l.chunkIndex.keys[hit.Index]
		var item ChunkHit
		item.NoteID = meta.NoteID
		item.ChunkIndex = meta.ChunkIndex
		err := l.db.QueryRowContext(ctx,
			`SELECT n.content, n.char_start, n.char_end, n2.title
			 FROM note_chunks n JOIN notes n2 ON n2.id = n.note_id
			 WHERE n.note_id = ? AND n.chunk_index = ? AND n2.is_deleted = 0`,
			meta.NoteID, meta.ChunkIndex).Scan(&item.Content, &item.CharStart, &item.CharEnd, &item.NoteTitle)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}
