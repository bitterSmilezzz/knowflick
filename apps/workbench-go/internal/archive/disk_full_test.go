package archive

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// failingWriter 模拟磁盘写满：写入若干字节后返回 ENOSPC 类错误。
type failingWriter struct {
	remaining int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.remaining <= 0 {
		return 0, errors.New("no space left on device")
	}
	if len(p) <= w.remaining {
		w.remaining -= len(p)
		return len(p), nil
	}
	n := w.remaining
	w.remaining = 0
	return n, errors.New("no space left on device")
}

// 备份包写到一半遇到磁盘满时，WriteSystemBackupV4 必须返回错误而不是吞掉/panic。
func TestWriteSystemBackupV4PropagatesDiskFull(t *testing.T) {
	empty := json.RawMessage("[]")
	snapshot := SystemSnapshotV4{
		Cards: empty, Materials: empty, Artifacts: empty, Notes: empty,
		KnowledgeBases: empty, Settings: "{}", NoteRevisions: empty, R4: empty,
		Subscriptions: empty, Mail: empty, ReviewHistory: empty, SearchHistory: empty,
		DeletedRecords: empty, Snapshots: empty, OCRCorrections: empty,
		NoteProperties: empty, NoteMeta: empty, DisplacedRevisions: empty,
		Media: map[string][]byte{"media/image/a.png": make([]byte, 4096)},
	}
	for _, limit := range []int{1, 64, 4096} {
		writer := &failingWriter{remaining: limit}
		if err := WriteSystemBackupV4(writer, snapshot, time.UnixMilli(1000)); err == nil {
			t.Fatalf("limit=%d 时写入应返回磁盘满错误", limit)
		}
	}
}
