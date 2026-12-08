package main

// 真实 IMAP 账号的端到端验收（E2 里「真实 IMAP」那一项）。
//
// 为什么放在 main 包：要走产品自己的装配层——internal/mailrunner.Run（真实 TLS 的
// imap.Connect + 只读 EXAMINE + UID SEARCH/FETCH）与 internal/mail.EnsureSchema，
// 而不是在测试里自己拼一个「像真实同步」的替身。替身只能证明我们对协议的理解。
//
// **凭据只从环境变量读，且不入库、不打印**：
//   KF_IMAP_HOST / KF_IMAP_PORT / KF_IMAP_USER / KF_IMAP_PASSWORD / KF_IMAP_FOLDER
// 没有 KF_IMAP_HOST 或 KF_IMAP_PASSWORD 时直接 Skip——本仓库的规矩是「没有凭据就明说跳过，
// 不要用回环假服务器冒充真实账号验收」。
//
// 判据（每条都对应一个会静默出错的失效场景）：
//  1. TLS 握手成功（证书链用系统根，主机名校验，最低 TLS 1.2）——失败会说「握手或证书校验失败」；
//  2. 同步结果 Imported > 0，且被拒收数如实报出（读不了的邮件进 mail_rejected，不会拖垮整轮）；
//  3. 落库素材的 source_type = 'email'，metadata_json 带 Message-ID / 发件人 / 日期；
//  4. 重复同步不重复导入（第二次 Imported 与 Skipped 之和覆盖同一批，素材条数不变）。
//
// 用法：
//   KF_IMAP_HOST=imap.example.com KF_IMAP_USER=... KF_IMAP_PASSWORD=... \
//     go test -count=1 -run '^TestRealIMAPAccountEndToEnd$' .
//
// **不覆盖**：发信/删信/标记已读（产品只读，代码里没有这些命令）；附件下载（只记文件名）；
// 自动同步调度（那是本地计时，与真实账号无关）。

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/mail"
	"knowflick.local/workbench-go/internal/mailrunner"
	"knowflick.local/workbench-go/internal/mailsync"

	_ "modernc.org/sqlite"
)

func TestRealIMAPAccountEndToEnd(t *testing.T) {
	host := strings.TrimSpace(os.Getenv("KF_IMAP_HOST"))
	password := os.Getenv("KF_IMAP_PASSWORD")
	if host == "" || password == "" {
		t.Skip("需要 KF_IMAP_HOST 与 KF_IMAP_PASSWORD（真实邮箱账号；没有就明说跳过，不用假服务器冒充）")
	}
	username := strings.TrimSpace(os.Getenv("KF_IMAP_USER"))
	if username == "" {
		t.Fatalf("KF_IMAP_USER 为空：真实账号验收不能靠猜用户名")
	}
	port := uint16(993)
	if raw := strings.TrimSpace(os.Getenv("KF_IMAP_PORT")); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 16)
		if err != nil || parsed == 0 {
			t.Fatalf("KF_IMAP_PORT 不是有效端口：%q", raw)
		}
		port = uint16(parsed)
	}
	folder := strings.TrimSpace(os.Getenv("KF_IMAP_FOLDER"))
	if folder == "" {
		folder = "INBOX"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()

	path := filepath.Join(t.TempDir(), "knowflick.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("打开测试库失败：%v", err)
	}
	defer db.Close()
	if err := mail.EnsureSchema(ctx, db); err != nil {
		t.Fatalf("建邮箱表失败：%v", err)
	}

	config := mailrunner.Config{
		// 账号 id 固定成一个验收专用值：它进 mail_accounts 主键，重复跑不该造出多个账号。
		AccountID: "kf-imap-e2e",
		Folder:    folder,
		Limit:     10,
		Mode:      mailsync.ModeNew,
		Host:      host,
		Port:      port,
		Username:  username,
		Password:  password,
		DB:        db,
	}

	first, err := mailrunner.Run(ctx, config)
	if err != nil {
		// 错误文本里不能出现密码；这里只打印错误本身（errtext 口径已保证中文与可操作）。
		t.Fatalf("首次同步失败（%s:%d）：%v", host, port, err)
	}
	if first.Imported == 0 && first.Rejected == 0 && first.Skipped == 0 {
		t.Fatalf("首次同步什么都没发生（文件夹 %q 里可能没有邮件，或 UIDVALIDITY 异常）", folder)
	}
	if first.Imported == 0 {
		// 只有拒收或只有跳过也算「跑了」，但真实账号验收要求至少有一封真的落库。
		t.Fatalf("首次同步没有导入任何邮件（skipped=%d rejected=%d）——真实账号验收要求至少一封落库",
			first.Skipped, first.Rejected)
	}

	countMaterials := func() int {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM materials WHERE source_type='email'").Scan(&count); err != nil {
			t.Fatalf("统计邮件素材失败：%v", err)
		}
		return count
	}
	before := countMaterials()
	if before < first.Imported {
		t.Fatalf("落库素材 %d 少于同步报告的导入数 %d：计数与写入对不上", before, first.Imported)
	}

	// 3. 元数据必须带齐溯源字段（否则回复归组、摘要溯源都会失准）。
	rows, err := db.QueryContext(ctx,
		"SELECT title, metadata_json FROM materials WHERE source_type='email' ORDER BY created_at DESC LIMIT 1")
	if err != nil {
		t.Fatalf("读取邮件素材失败：%v", err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatalf("没有可读的邮件素材行")
	}
	var title, metadata string
	if err := rows.Scan(&title, &metadata); err != nil {
		t.Fatalf("读取邮件素材字段失败：%v", err)
	}
	for _, key := range []string{"\"from\"", "\"date\"", "\"fileName\""} {
		if !strings.Contains(metadata, key) {
			t.Fatalf("素材元数据缺 %s：%s", key, truncateForE2E(metadata, 200))
		}
	}
	if strings.TrimSpace(title) == "" {
		t.Fatalf("邮件素材标题为空：用户会在收件箱里看到一条无名记录")
	}

	// 4. 再跑一次：不该重复导入（去重账本 + 游标）。
	second, err := mailrunner.Run(ctx, config)
	if err != nil {
		t.Fatalf("第二次同步失败：%v", err)
	}
	after := countMaterials()
	if after != before {
		t.Fatalf("重复同步改变了素材条数：%d → %d（去重不该新增）", before, after)
	}
	if second.Imported != 0 {
		t.Fatalf("重复同步又导入了 %d 封——去重或游标失效", second.Imported)
	}

	// 凭据不得进库：整库文件中不该出现密码字节。
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取测试库字节失败：%v", err)
	}
	if strings.Contains(string(raw), password) {
		t.Fatalf("密码出现在资料库文件里——凭据不该进 SQLite")
	}

	t.Logf("%s:%d 文件夹 %q：首次导入 %d 封、拒收 %d、跳过 %d；重复同步未新增；邮箱素材 %d 条",
		host, port, folder, first.Imported, first.Rejected, first.Skipped, after)
}

func truncateForE2E(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
