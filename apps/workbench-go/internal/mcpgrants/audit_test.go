package mcpgrants

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

const auditSchemaAddon = `
CREATE TABLE IF NOT EXISTS mcp_audit (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    grant_id TEXT NOT NULL REFERENCES mcp_grants(id),
    occurred_at INTEGER NOT NULL,
    operation TEXT NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('allowed', 'denied'))
);`

func openGrantsWithAudit(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "lib.db")+"?mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(mcpSchema); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(auditSchemaAddon); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO projects (id,name,created_at,updated_at) VALUES ('p1','项目',1,1)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// 写入后必须裁到一万条——设置页已对用户承诺此上限。
func TestAuditPruneKeepsRetentionLimit(t *testing.T) {
	db := openGrantsWithAudit(t)
	ctx := context.Background()
	created, err := Create(ctx, db, projectRequest(), 1)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10002; i++ {
		if err := recordAudit(ctx, db, created.Grant.ID, int64(i), OpLibraryRead, "allowed"); err != nil {
			t.Fatal(err)
		}
	}
	var total int
	if err := db.QueryRow("SELECT COUNT(*) FROM mcp_audit").Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != AuditRetention {
		t.Fatalf("应只留 %d 条，得到 %d", AuditRetention, total)
	}
	var oldest int64
	if err := db.QueryRow("SELECT MIN(id) FROM mcp_audit").Scan(&oldest); err != nil {
		t.Fatal(err)
	}
	if oldest < 3 {
		t.Fatalf("最旧的审计应被裁掉，min id=%d", oldest)
	}
}

func TestListAuditJoinsClientLabel(t *testing.T) {
	db := openGrantsWithAudit(t)
	ctx := context.Background()
	created, err := Create(ctx, db, projectRequest(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := recordAudit(ctx, db, created.Grant.ID, 100, OpCardWrite, "denied"); err != nil {
		t.Fatal(err)
	}
	items, err := ListAudit(ctx, db, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ClientLabel != "客户端" || items[0].Outcome != "denied" {
		t.Fatalf("审计应带连接名: %+v", items)
	}
}
