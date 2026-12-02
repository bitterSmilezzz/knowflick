package library

import (
	"encoding/json"
	"testing"
)

func TestApplyShardPreservesLocalNoteOnDivergentTombstone(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	current, err := lib.get(ctx, "note-active")
	if err != nil || current == nil {
		t.Fatalf("读取夹具笔记：%+v, %v", current, err)
	}
	if _, err = lib.Upsert(ctx, Note{ID: current.ID, Title: current.Title, Body: "本地独立改动"}, current.Revision, 100); err != nil {
		t.Fatal(err)
	}
	deletedAt := int64(200)
	payload, err := json.Marshal(backupNote{
		ID: current.ID, Title: current.Title, BodyMD: current.Body, IsDeleted: true,
		DeletedAt: &deletedAt, CurrentRevision: current.Revision + 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	body := syncShardBody{Kind: "note", ID: current.ID, Revision: 4, DeletedAt: &deletedAt,
		OriginDevice: "device-peer", Base: shardDigest([]byte("双方分叉前的笔记")), Payload: payload}
	applied, conflict, err := lib.applyShard(ctx, "divergent-tombstone", body, 300, func() error { return nil })
	if err != nil || applied || !conflict {
		t.Fatalf("基线不符的删除应进入冲突：applied=%v conflict=%v err=%v", applied, conflict, err)
	}
	note, err := lib.get(ctx, current.ID)
	if err != nil || note == nil || note.Deleted || note.Body != "本地独立改动" {
		t.Fatalf("冲突应保留本地的活跃笔记和正文：%+v, %v", note, err)
	}
}

func TestApplyShardAcknowledgesUnseenMatchingMaterial(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	var id string
	if err := lib.db.QueryRowContext(ctx, "SELECT id FROM materials ORDER BY id LIMIT 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	tx, err := lib.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	payload, err := shardPayload(ctx, tx, "material", id)
	if err != nil || payload == nil {
		t.Fatalf("读取素材分片：%s, %v", payload, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	body := syncShardBody{Kind: "material", ID: id, Revision: 4, OriginDevice: "device-peer", Payload: payload}
	applied, conflict, err := lib.applyShard(ctx, "matching-material", body, 300, func() error { return nil })
	if err != nil || applied || conflict {
		t.Fatalf("内容相同应确认已同步：applied=%v conflict=%v err=%v", applied, conflict, err)
	}
	var revision int64
	var baseline string
	var dirty bool
	err = lib.db.QueryRowContext(ctx, "SELECT synced_revision, base_fingerprint, local_dirty FROM sync_state WHERE entity_kind='material' AND entity_id=?", id).Scan(&revision, &baseline, &dirty)
	if err != nil || revision != body.Revision || baseline != shardDigest(payload) || dirty {
		t.Fatalf("确认同步后应更新基线并清理脏标记：revision=%v baseline=%q dirty=%v err=%v", revision, baseline, dirty, err)
	}
}
