package cards

// 说明：这条探针原本拿 Rust 手写的产物做「Go 读 Rust 输出」的对照。
// Rust 壳已随 ADR-0042 删除，且 Rust 版从未对外发布（首个 workbench 版本
// workbench-v0.1.0 已经是 Go 版），参照物永远拿不到了——留着只会永远跳过，
// 等于给一段根本不存在的覆盖背书。对应的格式契约改由本包自己的用例守住。

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE cards (
  id TEXT PRIMARY KEY, material_id TEXT, category TEXT NOT NULL, headline TEXT NOT NULL,
  summary TEXT NOT NULL, details TEXT NOT NULL, links_json TEXT NOT NULL, tags_json TEXT NOT NULL,
  source TEXT NOT NULL, seen_at INTEGER, swiped TEXT, is_favorite INTEGER NOT NULL,
  favorited_at INTEGER, review_count INTEGER NOT NULL, mastery_level INTEGER NOT NULL,
  last_reviewed_at INTEGER, repetition INTEGER NOT NULL, interval_days REAL NOT NULL,
  ease_factor REAL NOT NULL, stability REAL NOT NULL, difficulty REAL NOT NULL,
  subject TEXT, branch TEXT, level INTEGER, track TEXT, order_key TEXT,
  prereq_json TEXT NOT NULL, created_at INTEGER NOT NULL, edited_at INTEGER,
  is_deleted INTEGER NOT NULL DEFAULT 0, deleted_at INTEGER
);
`

func openCards(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func insertCard(t *testing.T, db *sql.DB, id string, createdAt int64, headline string) {
	t.Helper()
	statement := "INSERT INTO cards (id, material_id, category, headline, summary, details, links_json, tags_json, source, seen_at, swiped, is_favorite, favorited_at, review_count, mastery_level, last_reviewed_at, repetition, interval_days, ease_factor, stability, difficulty, subject, branch, level, track, order_key, prereq_json, created_at, edited_at, is_deleted) " +
		"VALUES (?1, NULL, '', ?2, '', '', '', '', 'imported', NULL, NULL, 0, NULL, 0, 0, NULL, 0, 0, 2.5, 0, 0, NULL, NULL, NULL, NULL, NULL, '', ?3, NULL, 0)"
	if _, err := db.Exec(statement, id, headline, createdAt); err != nil {
		t.Fatal(err)
	}
}

func TestListOrdersByCreatedAtDescending(t *testing.T) {
	db := openCards(t)
	insertCard(t, db, "old", 100, "旧卡片")
	insertCard(t, db, "new", 300, "新卡片")
	insertCard(t, db, "mid", 200, "中间卡片")
	// 删除的不该出现。
	statement := "UPDATE cards SET is_deleted=1 WHERE id='mid'"
	if _, err := db.Exec(statement); err != nil {
		t.Fatal(err)
	}
	list, err := List(context.Background(), db, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "new" || list[1].ID != "old" {
		t.Fatalf("order/filter: %+v", list)
	}
	// limit < 0 表示不限（Rust 的 LIMIT -1 分支）。
	all, err := List(context.Background(), db, -1, 0)
	if err != nil || len(all) != 2 {
		t.Fatalf("unlimited: %d %v", len(all), err)
	}
	page, err := List(context.Background(), db, 1, 1)
	if err != nil || len(page) != 1 || page[0].ID != "old" {
		t.Fatalf("offset: %+v %v", page, err)
	}
}

func TestListMapsNullsAndLenientJSON(t *testing.T) {
	db := openCards(t)
	insertCard(t, db, "a", 100, "带空值")
	// 三个 JSON 列故意写坏：宽容解析必须给出空数组而不是报错。
	statement := "UPDATE cards SET links_json='{bad', tags_json='[oops', prereq_json='not-json' WHERE id='a'"
	if _, err := db.Exec(statement); err != nil {
		t.Fatal(err)
	}
	list, err := List(context.Background(), db, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("cards: %+v", list)
	}
	card := list[0]
	if card.MaterialID != nil || card.SeenAt != nil || card.Subject != nil || card.EditedAt != nil {
		t.Fatalf("nulls should be nil pointers: %+v", card)
	}
	if card.Links == nil || card.Tags == nil || card.Prereq == nil {
		t.Fatalf("broken json must yield empty slices, not nil: %+v %+v %+v", card.Links, card.Tags, card.Prereq)
	}
	if len(card.Links) != 0 || len(card.Tags) != 0 || len(card.Prereq) != 0 {
		t.Fatalf("broken json should be empty: %+v", card)
	}
	if card.IsFavorite || card.EaseFactor != 2.5 {
		t.Fatalf("defaults: %+v", card)
	}
}

// TestListWorkspaceCarriesStudyState 守「桌面读卡必须带学习状态」这条契约。
//
// 2026-12-11 实测：桌面走的是 BrowseCards（编辑摘要，只有 id/version/正文），
// 于是测验页四档评分全显示 NaN、点完评分也写不进库（state 非法被拒）。
// 换到 ListWorkspace 之后四档是 1/1/3/8 天，评分落库并在重启后仍在。
// 这条用例钉住的是「坏掉时的具体症状」，不是实现细节。
func TestListWorkspaceCarriesStudyState(t *testing.T) {
	// 用带 version 的独立库：共享夹具故意不含这一列（编辑用例自己加），
	// 而生产 schema 有它。桌面读卡要带上版本，所以这条用例按生产形态建库。
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "workspace.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(schema + "ALTER TABLE cards ADD COLUMN version INTEGER NOT NULL DEFAULT 1;"); err != nil {
		t.Fatal(err)
	}
	insertCard(t, db, "study", 100, "学习卡")
	statement := "UPDATE cards SET review_count=2, repetition=2, interval_days=3.5, ease_factor=2.4, stability=3.1, difficulty=4, version=7 WHERE id='study'"
	if _, err := db.Exec(statement); err != nil {
		t.Fatal(err)
	}
	items, err2 := ListWorkspace(context.Background(), db, 10, 0)
	if err2 != nil || len(items) != 1 {
		t.Fatalf("workspace: %+v %v", items, err)
	}
	item := items[0]
	if item.Version != 7 || item.ReviewCount != 2 || item.Repetition != 2 || item.IntervalDays != 3.5 ||
		item.EaseFactor != 2.4 || item.Stability != 3.1 || item.Difficulty != 4 || item.CreatedAt != 100 {
		t.Fatalf("workspace study state: %+v", item)
	}
	// 编辑摘要那条路径**不该**被改成携带学习状态：它按内容版本做冲突检测，两者语义不同。
	browse, err3 := Browse(context.Background(), db, "", 10, 0)
	if err3 != nil || len(browse) != 1 || browse[0].Version != 7 {
		t.Fatalf("browse: %+v %v", browse, err)
	}
}

// TestListWorkspaceHonoursRequestedPageSize 守分页契约：前端按「返回条数 < 请求条数」
// 判断还有没有下一页，所以**后端不能偷偷截断**。
//
// 2026-12-11 实测：旧路径 BrowseCards 把页固定截到 PageSize(60)，
// 而前端每次要 200——拿到 60 就以为没有下一页，超过 60 张卡的库从第 61 张起
// 在桌面里根本读不到（侧栏计数会停在 60）。换成 ListWorkspace 后 150 张全读到。
func TestListWorkspaceHonoursRequestedPageSize(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "paging.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(schema + "ALTER TABLE cards ADD COLUMN version INTEGER NOT NULL DEFAULT 1;"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 150; i++ {
		insertCard(t, db, fmt.Sprintf("bulk-%04d", i), int64(1000-i), "批量")
	}
	first, err2 := ListWorkspace(context.Background(), db, 200, 0)
	if err2 != nil || len(first) != 150 {
		t.Fatalf("page size must not be capped below the request: %d %v", len(first), err2)
	}
	second, err3 := ListWorkspace(context.Background(), db, 200, 200)
	if err3 != nil || len(second) != 0 {
		t.Fatalf("offset past the end: %d %v", len(second), err3)
	}
	tail, err4 := ListWorkspace(context.Background(), db, 10, 140)
	if err4 != nil || len(tail) != 10 {
		t.Fatalf("last partial page: %d %v", len(tail), err4)
	}
}

func TestToJSONEmitsCamelCaseAndNulls(t *testing.T) {
	db := openCards(t)
	insertCard(t, db, "a", 100, "标题")
	list, err := List(context.Background(), db, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := ToJSON(list)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"id"`, `"materialId"`, `"isFavorite"`, `"createdAt"`, `"intervalDays"`, `"easeFactor"`, `"prereq"`} {
		if !strings.Contains(encoded, key) {
			t.Fatalf("missing key %s in %s", key, encoded)
		}
	}
	// 可空字段必须显式为 null，不能省略——Android 共享的线格式要求字段齐全。
	if !strings.Contains(encoded, `"materialId":null`) {
		t.Fatalf("null field omitted: %s", encoded)
	}
	var back []Card
	err = json.Unmarshal([]byte(encoded), &back)
	if err != nil || len(back) != 1 || back[0].ID != "a" {
		t.Fatalf("round trip: %+v %v", back, err)
	}
}

// TestExportCardsJSON 从真实库导出 Go 的卡片 JSON，供 Rust 读回对拍。
func TestExportCardsJSON(t *testing.T) {
	source := os.Getenv("KF_CARDS_DB")
	target := os.Getenv("KF_GO_CARDS_JSON")
	if source == "" || target == "" {
		t.Skip("set KF_CARDS_DB and KF_GO_CARDS_JSON")
	}
	db, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	encoded, err := ReadJSON(context.Background(), db, filepath.Dir(source))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(encoded), 0644); err != nil {
		t.Fatal(err)
	}
}

// TestReadRustCardsJSON 比较两侧：同一个库，Rust 的导出与 Go 的导出必须语义相同。

func TestReadJSONUsesLiveCardsThenLegacyFile(t *testing.T) {
	ctx := context.Background()
	db := openCards(t)
	dir := t.TempDir()
	assertExport := func(want string) {
		t.Helper()
		got, err := ReadJSON(ctx, db, dir)
		if err != nil || got != want {
			t.Fatalf("export = %q, %v, want %q", got, err, want)
		}
	}
	assertExport("[]")
	legacy := "[ {\"id\":\"legacy\"} ]\n"
	if err := os.WriteFile(filepath.Join(dir, "cards.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	assertExport(legacy)
	insertCard(t, db, "active", 1_700_000_000_000, "数据库卡片")
	got, err := ReadJSON(ctx, db, dir)
	if err != nil {
		t.Fatal(err)
	}
	var result []Card
	if err := json.Unmarshal([]byte(got), &result); err != nil || len(result) != 1 || result[0].ID != "active" {
		t.Fatalf("export = %q, %v", got, err)
	}
	if _, err := db.Exec("UPDATE cards SET is_deleted = 1"); err != nil {
		t.Fatal(err)
	}
	assertExport(legacy)
	if _, err := db.Exec("DROP TABLE cards"); err != nil {
		t.Fatal(err)
	}
	assertExport(legacy)
	if _, err := db.Exec("CREATE TABLE cards (id TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJSON(ctx, db, dir); err == nil {
		t.Fatal("invalid SQLite schema fell back to the legacy file")
	}
}
