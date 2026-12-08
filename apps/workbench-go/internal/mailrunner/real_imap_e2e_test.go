package mailrunner

import (
	"bytes"
	"context"
	"crypto/x509"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/mail"
	"knowflick.local/workbench-go/internal/mailsync"
)

// TestRealIMAPAccountEndToEnd 针对一个装有测试邮件的独立文件夹运行。
// 可选用例使用系统根证书，只在明确设置 KF_IMAP_E2E=1 后联网。
func TestRealIMAPAccountEndToEnd(t *testing.T) {
	if os.Getenv("KF_IMAP_E2E") != "1" {
		t.Skip("设置 KF_IMAP_E2E=1，使用专用测试邮箱运行真实 IMAP 验收")
	}
	config := mail.Config{
		Host:     strings.TrimSpace(os.Getenv("KF_IMAP_HOST")),
		Username: strings.TrimSpace(os.Getenv("KF_IMAP_USER")),
		Email:    strings.TrimSpace(os.Getenv("KF_IMAP_EMAIL")),
		Folder:   strings.TrimSpace(os.Getenv("KF_IMAP_FOLDER")),
		Port:     993,
	}
	password := os.Getenv("KF_IMAP_PASSWORD")
	if config.Host == "" || config.Username == "" || config.Folder == "" || password == "" {
		t.Fatal("请设置 KF_IMAP_HOST、KF_IMAP_USER、KF_IMAP_FOLDER 和 KF_IMAP_PASSWORD")
	}
	if config.Email == "" {
		config.Email = config.Username
	}
	if raw := strings.TrimSpace(os.Getenv("KF_IMAP_PORT")); raw != "" {
		port, err := strconv.ParseUint(raw, 10, 16)
		if err != nil || port == 0 {
			t.Fatal("KF_IMAP_PORT 必须是 1 到 65535 的数字")
		}
		config.Port = uint16(port)
	}
	verifyIMAPImport(t, config, password, nil)
}

func TestIMAPAcceptanceWithTLSFixture(t *testing.T) {
	server := startFakeImap(t, 7, []uint32{3}, map[uint32]string{
		3: "From: author@example.org\r\nDate: Tue, 08 Dec 2026 12:00:00 +0000\r\n" +
			mailBody("验证邮件", "<acceptance@example.org>", "用于验证的邮件正文"),
	})
	verifyIMAPImport(t, mail.Config{
		Host: "127.0.0.1", Port: server.port(), Username: "fixture@example.org",
		Email: "fixture@example.org", Folder: "INBOX",
	}, "knowflick-acceptance-fixture-password", server.roots)
}

func verifyIMAPImport(t *testing.T, config mail.Config, password string, roots *x509.CertPool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	lib, err := library.Create(ctx, path)
	if err != nil {
		t.Fatalf("创建隔离资料库失败：%v", err)
	}
	if err := lib.Close(); err != nil {
		t.Fatalf("关闭建库连接失败：%v", err)
	}
	db, err := mail.OpenExisting(ctx, path)
	if err != nil {
		t.Fatalf("打开邮箱验收库失败：%v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	config.ID = "302e7743-5cf8-42b3-9b24-f091fb50c6dd"
	config.Name = "IMAP 验收"
	config.SyncLimit = 10
	if _, err := mail.SaveAccountIn(db, dir, config, password); err != nil {
		t.Fatalf("保存测试邮箱账号失败：%v", err)
	}
	first, err := SyncAccount(ctx, db, dir, config.ID, mailsync.ModeNew, nil, roots)
	if err != nil {
		t.Fatalf("首次同步失败：%v", err)
	}
	if first.Imported == 0 {
		t.Fatalf("首次同步没有邮件落库：请在测试文件夹准备一封普通邮件（跳过 %d、拒收 %d）", first.Skipped, first.Rejected)
	}

	var materials int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM materials WHERE source_type = 'email'").Scan(&materials); err != nil {
		t.Fatalf("统计邮件素材失败：%v", err)
	}
	if materials != first.Imported {
		t.Fatalf("同步报告导入 %d 封，素材表只有 %d 条", first.Imported, materials)
	}
	// 溯源字段逐个核对（缺一个就红），见 assertMaterialMetadata 的说明。
	assertMaterialMetadata(t, db, config.ID)

	second, err := SyncAccount(ctx, db, dir, config.ID, mailsync.ModeNew, nil, roots)
	if err != nil {
		t.Fatalf("重复同步失败：%v", err)
	}
	var after int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM materials WHERE source_type = 'email'").Scan(&after); err != nil {
		t.Fatalf("复核邮件素材条数失败：%v", err)
	}
	if second.Imported != 0 || after != materials {
		t.Fatalf("重复同步新增 %d 封，素材 %d → %d。请使用验收期间无新邮件的独立测试文件夹", second.Imported, materials, after)
	}
	// 空轮是**合法**结果：游标已越过最新 UID 时 PlanSync 给出空计划，三个计数都可能是 0。
	// 所以「没有新增」不能靠计数证明它跑过，要看**这一轮确实落了盘**：LastSyncAt 必须在首次之后。
	if second.LastSyncAt == 0 || first.LastSyncAt == 0 {
		t.Fatalf("同步回执缺少 lastSyncAt：完成标记没有落盘（first=%d second=%d）", first.LastSyncAt, second.LastSyncAt)
	}
	var lastAttempt int64
	if err := db.QueryRowContext(ctx, "SELECT coalesce(last_attempt_at,0) FROM mail_sync_state WHERE account_id = ?", config.ID).Scan(&lastAttempt); err != nil {
		t.Fatalf("读取第二轮尝试时间失败：%v", err)
	}
	if lastAttempt == 0 {
		t.Fatalf("第二轮没有记下尝试时间：它没有真正进入同步")
	}

	if err := db.Close(); err != nil {
		t.Fatalf("关闭邮箱验收库失败：%v", err)
	}
	for _, name := range []string{path, path + "-wal"} {
		raw, err := os.ReadFile(name)
		if name != path && os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatalf("读取验收库文件失败：%v", err)
		}
		if bytes.Contains(raw, []byte(password)) {
			t.Fatal("邮箱授权码出现在 SQLite 文件中")
		}
	}
	t.Logf("TLS 同步导入 %d 封、拒收 %d 封、跳过 %d 封，重复同步新增 0 封", first.Imported, first.Rejected, first.Skipped)
}

// assertMaterialMetadata 逐字段核对落库素材的溯源信息。
//
// 为什么不用「满足条件的行数 = N」这种写法：那样只证明**有一行**符合，缺一个字段时
// 只要别的行补上就仍然绿（实测删掉一条条件照样通过）。这里直接把字段读出来看内容。
func assertMaterialMetadata(t *testing.T, db *sql.DB, accountID string) {
	t.Helper()
	var from, date, accountIDField, folder string
	var uid int
	err := db.QueryRow(
		"SELECT coalesce(json_extract(m.metadata_json,'$.from'),''),"+
			" coalesce(json_extract(m.metadata_json,'$.date'),''),"+
			" coalesce(json_extract(m.metadata_json,'$.mailAccountId'),''),"+
			" coalesce(json_extract(m.metadata_json,'$.folder'),''),"+
			" coalesce(json_extract(m.metadata_json,'$.uid'),0)"+
			" FROM mail_imports mi JOIN materials m ON m.id = mi.material_id"+
			" WHERE mi.account_id = ? LIMIT 1", accountID).Scan(&from, &date, &accountIDField, &folder, &uid)
	if err != nil {
		t.Fatalf("读取落库素材的溯源字段失败：%v", err)
	}
	if strings.TrimSpace(from) == "" {
		t.Fatal("落库素材缺 from：回复归组与摘要溯源都会失准")
	}
	if strings.TrimSpace(date) == "" {
		t.Fatal("落库素材缺 date：收件箱时间线会错位")
	}
	if accountIDField != accountID {
		t.Fatalf("落库素材的 mailAccountId 与账号不一致：%q", accountIDField)
	}
	if uid <= 0 {
		t.Fatalf("落库素材的 uid 无效：%d", uid)
	}
}
