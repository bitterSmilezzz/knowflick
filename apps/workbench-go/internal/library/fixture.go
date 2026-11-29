package library

// 资料库测试夹具（仅供测试使用）。
//
// 为什么需要它：Rust 壳在 ADR-0042 删除后，它造出来的库夹具也一起没了。
// 那一批 Go 用例（附件、产物、卡片、MCP 授权、笔记转换、画像、录音、设置……）
// 原本靠 KF_SYSTEM_BACKUP_DB_FIXTURE_DIR 指向那个夹具；夹具没了，用例就**永远跳过**——
// 看起来在守服务层，实际一行都没跑过。夹具改由 Go 自己造，用例才真的能跑。
//
// 固定标识是这批用例的契约，改名会让十几处断言同时失效：
//   - material-active  素材（笔记的来源，附件路径挂在它身上）
//   - card-active      知识卡
//   - note-active      笔记（source_material_id 指向 material-active）
//   - artifact-active  认知产物
//   - project-1        项目（成员是 note-active）
//   - goal-1           目标（归属 project-1）
//   - claim-1          画像断言（scope 为空，不进全局问答记忆）
//
// 数量也是契约：首屏统计、附件清单、恢复回执都按这里的条数断言，
// 多一条或少一条都会让对应用例报红。

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/mail"

	_ "modernc.org/sqlite"
)

// BuildFixtureLibrary 在 path 处建一个结构完整、带样本数据的资料库。
// 库文件是自包含的（不依赖 WAL 边车），复制单个 .db 文件即可带走全部数据。
func BuildFixtureLibrary(ctx context.Context, path string) error {
	lib, err := Create(ctx, path)
	if err != nil {
		return errtext.Wrap("建夹具库失败", err)
	}
	if err := lib.Close(); err != nil {
		return errtext.Wrap("关闭夹具库失败", err)
	}

	db, err := sql.Open("sqlite", uriFor(path))
	if err != nil {
		return errtext.Wrap("打开夹具库失败", err)
	}
	defer db.Close()

	for _, statement := range seedStatements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return errtext.Wrap("播种夹具失败（"+firstLine(statement)+"）", err)
		}
	}
	if err := mail.EnsureSchema(ctx, db); err != nil {
		return errtext.Wrap("建邮箱夹具表失败", err)
	}
	if err := seedMailFixture(ctx, db); err != nil {
		return errtext.Wrap("播种邮件夹具失败", err)
	}
	return nil
}

// uriFor 造 file: URI。与 library 内部的做法一致：绝对路径 + 正斜杠。
func uriFor(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		absolute = path
	}
	slash := filepath.ToSlash(absolute)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{Scheme: "file", Path: slash}).String()
}

func firstLine(statement string) string {
	line := strings.TrimSpace(statement)
	if index := strings.IndexByte(line, '\n'); index >= 0 {
		line = line[:index]
	}
	if len(line) > 60 {
		line = line[:60] + "…"
	}
	return line
}

var seedStatements = []string{
	// 素材：夹具里只有这一条**未删除**素材。首屏统计（素材总数 / 收件箱数）与
	// 附件清单都按它算——多一条就会让这批用例的数字对不上。
	`INSERT INTO materials (id,source_type,title,source_url,raw_text,cleaned_markdown,content_hash,metadata_json,inbox_status,media_path,media_size_bytes,created_at,updated_at,version)
	 VALUES ('material-active','image','素材附件','https://example.com/active','素材正文 zebra','素材正文 zebra','hash-material-active','{}','inbox','media/image/material.png',4,1700000000000,1700000000000,1)`,
	`INSERT INTO fts_materials (material_id,title,raw_text,source_url)
	 VALUES ('material-active','素材附件','素材正文 zebra','https://example.com/active')`,
	// 回收站素材：验证「删除态不计入统计，但随备份迁移」。
	`INSERT INTO materials (id,source_type,title,source_url,raw_text,cleaned_markdown,content_hash,metadata_json,inbox_status,created_at,updated_at,version,is_deleted,deleted_at)
	 VALUES ('material-deleted','web','已删除素材','https://example.com/deleted','删除正文','删除正文','hash-material-deleted','{}','inbox',1700000000000,1700000000000,1,1,1700000001000)`,
	// 卡片：链接必须是对象数组（严格备份解析要求 {title,url}）。
	`INSERT INTO cards (id,material_id,category,headline,summary,details,links_json,tags_json,source,created_at,updated_at,version)
	 VALUES ('card-active','material-active','通用','活动卡片','活动摘要','活动正文','[{"title":"示例链接","url":"https://example.com/card"}]','["标签"]','imported',1700000000000,1700000000000,1)`,
	`INSERT INTO fts_cards (card_id,headline,summary,details,category,tags)
	 VALUES ('card-active','活动卡片','活动摘要','活动正文','通用','标签')`,
	// 笔记：正文引用那条素材附件，附件清单与导出用例都靠它对齐。
	`INSERT INTO notes (id,title,body_md,tags_json,source_material_id,current_revision,created_at,updated_at)
	 VALUES ('note-active','当前笔记','笔记正文 note-active\n\n![素材附件](media/image/material.png)\n\n![手写](media/ink/note.json)','["活动"]','material-active',1,1700000000000,1700000000000)`,
	`INSERT INTO note_revisions (note_id,revision,title,body_md,saved_at)
	 VALUES ('note-active',1,'当前笔记','笔记正文 note-active\n\n![素材附件](media/image/material.png)\n\n![手写](media/ink/note.json)',1700000000000)`,
	`INSERT INTO fts_notes (note_id,title,body)
	 VALUES ('note-active','当前笔记','笔记正文 note-active\n\n![素材附件](media/image/material.png)')`,
	`INSERT INTO knowledge_bases (id,name,description,created_at,updated_at)
	 VALUES ('kb-default','默认知识库','夹具知识库',1700000000000,1700000000000)`,
	`INSERT INTO kb_membership (kb_id,note_id,added_at)
	 VALUES ('kb-default','note-active',1700000000000)`,
	// 项目：成员是 note-active；复习台的「素材 → 项目」映射靠这条链路。
	`INSERT INTO projects (id,name,description,created_at,updated_at)
	 VALUES ('project-1','夹具项目','项目说明',1700000000000,1700000000000)`,
	`INSERT INTO project_members (project_id,note_id,added_at)
	 VALUES ('project-1','note-active',1700000000000)`,
	// 目标：一条活跃目标，归属 project-1。
	`INSERT INTO goals (id,title,done_criteria,scope,created_at)
	 VALUES ('goal-1','夹具目标','完成条件','project-1',1700000000000)`,
	`INSERT INTO artifacts (id,artifact_type,title,content_markdown,source_card_ids,source_note_ids,created_at,updated_at)
	 VALUES ('artifact-active','note','活动产物','产物正文','["card-active"]','["note-active"]',1700000000000,1700000000000)`,
	// 画像断言：scope 为空——不属于全局问答记忆（画像用例明确要这条）。
	`INSERT INTO profile_claims (id,kind,content,evidence_json,scope,created_at,status)
	 VALUES ('claim-1','fact','夹具断言','["note-active"]','',1700000000000,'active')`,
	// 逐次复习事件：项目标识必须是 UUID，这里留空并标「归属不完整」。
	`INSERT INTO review_events (event_id,card_id,reviewed_at,rating,algorithm,project_ids_json,project_attribution_complete)
	 VALUES ('11111111-1111-4111-8111-111111111111','card-active',1700000000000,'good','sm2','[]',0)`,
	// 回收站卡片 / 产物：删除态必须随备份迁移，且恢复后不复活。
	`INSERT INTO cards (id,material_id,category,headline,summary,details,links_json,tags_json,source,created_at,updated_at,version,is_deleted,deleted_at)
	 VALUES ('card-deleted','material-active','通用','已删除卡片','删除摘要','删除正文','[]','[]','imported',1700000000000,1700000000000,1,1,1700000001000)`,
	`INSERT INTO artifacts (id,artifact_type,title,content_markdown,source_card_ids,source_note_ids,created_at,updated_at,is_deleted)
	 VALUES ('artifact-deleted','note','已删除产物','删除正文','[]','[]',1700000000000,1700000000000,1)`,
	// 删除态笔记随 notes.json 迁移（不进回收站批次）。
	`INSERT INTO notes (id,title,body_md,tags_json,current_revision,created_at,updated_at,is_deleted,deleted_at)
	 VALUES ('note-deleted','已删除笔记','删除的笔记正文（改）','[]',2,1700000000000,1700000000000,1,1700000001000)`,
	`INSERT INTO note_revisions (note_id,revision,title,body_md,saved_at)
	 VALUES ('note-deleted',1,'已删除笔记','删除的笔记正文',1700000000000),
	        ('note-deleted',2,'已删除笔记','删除的笔记正文（改）',1700000000500)`,
	`INSERT INTO kb_membership (kb_id,note_id,added_at)
	 VALUES ('kb-default','note-deleted',1700000000000)`,
	// 订阅：两条（启用/停用各一）。
	`INSERT INTO subscriptions (id,type,title,target_url,interval_minutes,is_active,created_at)
	 VALUES ('sub-1','rss','订阅一','https://example.com/feed.xml',360,1,1700000000000),
	         ('sub-2','rss','订阅二','https://example.com/feed2.xml',360,0,1700000000000)`,
	// 目标证据：目标与笔记的关联。
	`INSERT INTO goal_evidence (goal_id,evidence_id,kind,linked_at)
	 VALUES ('goal-1','note-active','note',1700000000000)`,
}

// 邮件数据表由 internal/mail 的建表语句创建；这里只补样本行。
// 账号 id 必须是标准 UUID（mail.ValidID 的口径）。
func seedMailFixture(ctx context.Context, db *sql.DB) error {
	for _, statement := range []string{
		`INSERT INTO mail_accounts (id,config_json,created_at,uid_validity,last_uid)
		 VALUES ('6f1a5b3e-2c4d-4a8f-9e1b-7c5d2a9f0e33','{"id":"6f1a5b3e-2c4d-4a8f-9e1b-7c5d2a9f0e33","name":"演示邮箱","email":"demo@example.com","host":"imap.example.com","port":993,"username":"demo@example.com","folder":"INBOX","syncLimit":50,"syncIntervalMinutes":60}',1700000000000,1000,7)`,
		`INSERT INTO mail_imports (account_id,folder,uid_validity,uid,message_id,material_id)
		 VALUES ('6f1a5b3e-2c4d-4a8f-9e1b-7c5d2a9f0e33','INBOX',1000,7,'<demo@example.com/1>','material-active')`,
		`INSERT INTO mail_rejected (account_id,folder,uid_validity,uid,reason,rejected_at)
		 VALUES ('6f1a5b3e-2c4d-4a8f-9e1b-7c5d2a9f0e33','INBOX',1000,8,'邮件大小超过导入上限',1700000000000)`,
		`INSERT INTO mail_sync_state (account_id,history_before,history_complete,last_attempt_at)
		 VALUES ('6f1a5b3e-2c4d-4a8f-9e1b-7c5d2a9f0e33',7,1,1700000000000)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
