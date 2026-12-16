package library

import (
	"context"
	"database/sql"
	"knowflick.local/workbench-go/internal/blobstore"
	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/fragments"
	"knowflick.local/workbench-go/internal/learning"
	"knowflick.local/workbench-go/internal/questions"
	"knowflick.local/workbench-go/internal/taskqueue"
	"knowflick.local/workbench-go/internal/transcripts"
	"os"
	"path/filepath"
	"time"
)

// SchemaSQL 是资料库的完整表结构，逐字移植自 Rust `db.rs::init_tables` 的
// `execute_batch` 文本（ADR-0042：Rust 后端移除后，建库与迁移改由 Go 持有）。
//
// 为什么保留原样的注释与表顺序：这份 DDL 是**已有用户库**的唯一权威描述，
// 迁移只在库上幂等执行。改表必须同时想清楚老库（见 ensureSchema 的列补齐），
// 不要把它当成「随便可以重排的建表脚本」。
const SchemaSQL = `
        CREATE TABLE IF NOT EXISTS meta (
            key                 TEXT PRIMARY KEY,
            value               TEXT NOT NULL
        );

        -- 逐次复习事实（R4/D09）。旧 review_count 只保留累计状态，不补造历史事件。
        -- 不设卡片外键：删除卡片不应抹掉已经发生的学习事件。
        CREATE TABLE IF NOT EXISTS review_events (
            event_id                    TEXT PRIMARY KEY,
            card_id                     TEXT NOT NULL,
            reviewed_at                 INTEGER NOT NULL CHECK (reviewed_at >= 0),
            rating                      TEXT NOT NULL CHECK (rating IN ('again','hard','good','easy')),
            algorithm                   TEXT NOT NULL CHECK (algorithm IN ('sm2','fsrs')),
            project_ids_json            TEXT NOT NULL DEFAULT '[]',
            project_attribution_complete INTEGER NOT NULL CHECK (project_attribution_complete IN (0,1))
        );
        CREATE INDEX IF NOT EXISTS idx_review_events_time ON review_events(reviewed_at,event_id);
        CREATE INDEX IF NOT EXISTS idx_review_events_card ON review_events(card_id,reviewed_at);

        CREATE TABLE IF NOT EXISTS materials (
            id                  TEXT PRIMARY KEY,
            source_type         TEXT NOT NULL,
            title               TEXT NOT NULL,
            source_url          TEXT,
            raw_text            TEXT NOT NULL,
            cleaned_markdown    TEXT,
            content_hash        TEXT NOT NULL,
            media_path          TEXT,
            media_size_bytes    INTEGER DEFAULT 0,
            metadata_json       TEXT NOT NULL DEFAULT '{}',
            inbox_status        TEXT NOT NULL DEFAULT 'inbox',
            created_at          INTEGER NOT NULL,
            updated_at          INTEGER NOT NULL,
            version             INTEGER NOT NULL DEFAULT 1,
            is_deleted          INTEGER NOT NULL DEFAULT 0,
            deleted_at          INTEGER
        );

        CREATE INDEX IF NOT EXISTS idx_materials_hash ON materials(content_hash);
        CREATE INDEX IF NOT EXISTS idx_materials_inbox ON materials(inbox_status, is_deleted);
        CREATE INDEX IF NOT EXISTS idx_materials_created ON materials(created_at DESC);

        CREATE TABLE IF NOT EXISTS cards (
            id                  TEXT PRIMARY KEY,
            material_id         TEXT REFERENCES materials(id) ON DELETE SET NULL,
            category            TEXT NOT NULL DEFAULT '未分类',
            headline            TEXT NOT NULL,
            summary             TEXT NOT NULL,
            details             TEXT NOT NULL,
            links_json          TEXT NOT NULL DEFAULT '[]',
            tags_json           TEXT NOT NULL DEFAULT '[]',
            source              TEXT NOT NULL DEFAULT 'imported',
            seen_at             INTEGER,
            swiped              TEXT,
            is_favorite         INTEGER NOT NULL DEFAULT 0,
            favorited_at        INTEGER,
            review_count        INTEGER NOT NULL DEFAULT 0,
            mastery_level       INTEGER NOT NULL DEFAULT 0,
            last_reviewed_at    INTEGER,
            repetition          INTEGER NOT NULL DEFAULT 0,
            interval_days       REAL NOT NULL DEFAULT 0.0,
            ease_factor         REAL NOT NULL DEFAULT 2.5,
            stability           REAL NOT NULL DEFAULT 0.0,
            difficulty          REAL NOT NULL DEFAULT 0.0,
            subject             TEXT,
            branch              TEXT,
            level               INTEGER,
            track               TEXT,
            order_key           TEXT,
            prereq_json         TEXT NOT NULL DEFAULT '[]',
            created_at          INTEGER NOT NULL,
            edited_at           INTEGER,
            updated_at          INTEGER NOT NULL,
            version             INTEGER NOT NULL DEFAULT 1,
            is_deleted          INTEGER NOT NULL DEFAULT 0,
            deleted_at          INTEGER
        );

        CREATE INDEX IF NOT EXISTS idx_cards_material ON cards(material_id);
        CREATE INDEX IF NOT EXISTS idx_cards_category ON cards(category, is_deleted);
        CREATE INDEX IF NOT EXISTS idx_cards_favorite ON cards(is_favorite, is_deleted);
        CREATE INDEX IF NOT EXISTS idx_cards_updated ON cards(updated_at DESC);

        CREATE VIRTUAL TABLE IF NOT EXISTS fts_cards USING fts5(
            card_id UNINDEXED,
            headline,
            summary,
            details,
            category,
            tags,
            tokenize = 'unicode61 remove_diacritics 2'
        );

        CREATE VIRTUAL TABLE IF NOT EXISTS fts_materials USING fts5(
            material_id UNINDEXED,
            title,
            raw_text,
            source_url,
            tokenize = 'unicode61 remove_diacritics 2'
        );

        -- 附件文本索引（P1-3）：导入 PDF/DOCX/PPTX 时按页/幻灯片/章节切分入库，
        -- 检索命中要能指回「哪个附件的第几处」。分段由前端解析后随导入一起传进来，
        -- 与素材、附件、素材索引在**同一个事务**里写（失败则一条都不可见）。
        -- position_kind 是分段口径（page|slide|section|paragraph|sheet），position_index
        -- 在该口径内从 1 开始；label 只用于界面展示，允许为空。
        -- content_revision 与素材 version 对齐：修订变了即过期，检索不再信任旧行。
        -- parser 是索引行身份（pdf-textlayer|docx|pptx），换解析器要连索引一起重建。
        CREATE TABLE IF NOT EXISTS attachment_texts (
            material_id         TEXT NOT NULL,
            relative_path       TEXT NOT NULL,
            position_kind       TEXT NOT NULL DEFAULT 'page'
                                CHECK (position_kind IN ('page','slide','section','paragraph','sheet')),
            position_index      INTEGER NOT NULL CHECK (position_index >= 0),
            label               TEXT NOT NULL DEFAULT '',
            text                TEXT NOT NULL,
            parser              TEXT NOT NULL,
            content_revision    INTEGER NOT NULL,
            updated_at          INTEGER NOT NULL,
            PRIMARY KEY (material_id, relative_path, position_index)
        );

        CREATE INDEX IF NOT EXISTS idx_attachment_texts_path ON attachment_texts(relative_path);

        -- FTS5 虚表没有主键约束，只能靠「先删后插」同步；行集合与 attachment_texts 一一对应。
        CREATE VIRTUAL TABLE IF NOT EXISTS fts_attachment_texts USING fts5(
            material_id UNINDEXED,
            relative_path UNINDEXED,
            position_index UNINDEXED,
            text,
            tokenize = 'unicode61 remove_diacritics 2'
        );

        CREATE TABLE IF NOT EXISTS ocr_texts (
            owner_kind      TEXT NOT NULL CHECK (owner_kind IN ('material','note')),
            owner_id        TEXT NOT NULL CHECK (length(trim(owner_id)) > 0),
            relative_path   TEXT NOT NULL CHECK (length(trim(relative_path)) > 0),
            page            INTEGER NOT NULL CHECK (page >= 1),
            text            TEXT NOT NULL,
            corrected_text  TEXT,
            provider        TEXT NOT NULL,
            confidence      REAL,
            status          TEXT NOT NULL CHECK (status IN ('queued','running','done','failed','cancelled')),
            error           TEXT,
            created_at      INTEGER NOT NULL,
            updated_at      INTEGER NOT NULL,
            PRIMARY KEY (owner_kind, owner_id, relative_path, page)
        );

        CREATE INDEX IF NOT EXISTS idx_ocr_texts_queue ON ocr_texts(status, created_at, owner_kind, owner_id, relative_path, page);

        CREATE VIRTUAL TABLE IF NOT EXISTS fts_ocr_texts USING fts5(
            owner_kind UNINDEXED, owner_id UNINDEXED, relative_path UNINDEXED, page UNINDEXED, text,
            tokenize = 'unicode61 remove_diacritics 2'
        );

        -- 素材进回收站只移除全文索引，人工纠错随素材保留。恢复时同步重建索引。
        CREATE TRIGGER IF NOT EXISTS sync_ocr_material_visibility AFTER UPDATE OF is_deleted ON materials
        WHEN OLD.is_deleted <> NEW.is_deleted AND EXISTS (
            SELECT 1 FROM ocr_texts WHERE owner_kind = 'material' AND owner_id = NEW.id
        ) BEGIN
            DELETE FROM fts_ocr_texts WHERE owner_kind = 'material' AND owner_id = NEW.id;
            INSERT INTO fts_ocr_texts (owner_kind, owner_id, relative_path, page, text)
            SELECT owner_kind, owner_id, relative_path, page, COALESCE(NULLIF(corrected_text, ''), text)
            FROM ocr_texts
            WHERE owner_kind = 'material' AND owner_id = NEW.id AND NEW.is_deleted = 0
              AND COALESCE(NULLIF(corrected_text, ''), text) <> '';
        END;

        -- 网页快照（P1-2）：剪藏当时的正文另存为文件，行里只留路径与指纹。
        -- 快照是**用户数据**（原页改版或消失后无法再生）：随 .kfbackup 迁移；
        -- 素材软删除时**不**连带删快照——恢复素材后「当时那份正文」还得在，
        -- 否则「来源不可复核」这句话就不诚实了（要么是快照在但页没了，
        -- 要么明说不能复核，不能删完再说看不到）。
        -- 大正文走文件（media/snapshot/*.html），库里只存相对路径；
        -- text_path 是提取文本（沿用同一目录纪律），没有文本时为 NULL。
        CREATE TABLE IF NOT EXISTS source_snapshots (
            source_id           TEXT NOT NULL,        -- materials.id（不建外键：素材进回收站/被清掉不该抹掉快照）
            captured_at         INTEGER NOT NULL,     -- 抓取时刻（毫秒）
            content_hash        TEXT NOT NULL,        -- 正文指纹，与素材去重同口径（sha256 hex）
            html_path           TEXT NOT NULL,        -- media/snapshot/*.html
            text_path           TEXT,                 -- media/snapshot/*.txt，可为空
            PRIMARY KEY (source_id, captured_at)
        );

        CREATE TABLE IF NOT EXISTS artifacts (
            id                  TEXT PRIMARY KEY,
            artifact_type       TEXT NOT NULL,
            title               TEXT NOT NULL,
            content_markdown    TEXT NOT NULL,
            source_card_ids     TEXT NOT NULL DEFAULT '[]',
            -- R4/D07 创作草稿的证据可能来自笔记（不只是卡片）——单列分开，
            -- 免得产物视图把笔记 id 当成卡片 id 去找（找不到就显示「已删除的卡片」）。
            source_note_ids     TEXT NOT NULL DEFAULT '[]',
            date_scope_start    INTEGER,
            date_scope_end      INTEGER,
            template            TEXT NOT NULL DEFAULT '',
            model               TEXT NOT NULL DEFAULT '',
            based_on            TEXT NOT NULL DEFAULT '',
            status              TEXT NOT NULL DEFAULT 'ready',
            generated_at        INTEGER NOT NULL DEFAULT 0,
            created_at          INTEGER NOT NULL,
            updated_at          INTEGER NOT NULL,
            is_deleted          INTEGER NOT NULL DEFAULT 0
        );

        CREATE TABLE IF NOT EXISTS card_embeddings (
            card_id             TEXT PRIMARY KEY REFERENCES cards(id) ON DELETE CASCADE,
            dim                 INTEGER NOT NULL,
            embedding           BLOB NOT NULL,
            updated_at          INTEGER NOT NULL,
            -- 向量空间身份（R2 版本化）：只比同 (provider, model, dim) 的向量。
            -- 旧库无这两列，由下方 ALTER 平滑补齐（默认 '' 表示未知来源，
            -- 换模型后按「过期」重算，不与已知身份混算）。
            provider            TEXT NOT NULL DEFAULT '',
            model               TEXT NOT NULL DEFAULT ''
        );

        CREATE TABLE IF NOT EXISTS subscriptions (
            id                  TEXT PRIMARY KEY,
            type                TEXT NOT NULL,
            title               TEXT NOT NULL,
            target_url          TEXT NOT NULL,
            interval_minutes    INTEGER NOT NULL DEFAULT 360,
            last_polled_at      INTEGER,
            is_active           INTEGER NOT NULL DEFAULT 1,
            created_at          INTEGER NOT NULL
        );

        -- 笔记与知识库（R1，契约见 docs/NOTES_MODEL.md）：全部增量添加，
        -- 既有 materials/cards 不动，老库打开即得新表。
        CREATE TABLE IF NOT EXISTS notes (
            id                  TEXT PRIMARY KEY,
            title               TEXT NOT NULL DEFAULT '',
            body_md             TEXT NOT NULL DEFAULT '',
            notebook            TEXT,
            tags_json           TEXT NOT NULL DEFAULT '[]',
            is_pinned           INTEGER NOT NULL DEFAULT 0,
            is_favorite         INTEGER NOT NULL DEFAULT 0,
            archived_at         INTEGER,
            source_material_id  TEXT REFERENCES materials(id) ON DELETE SET NULL,
            current_revision    INTEGER NOT NULL DEFAULT 1,
            created_at          INTEGER NOT NULL,
            updated_at          INTEGER NOT NULL,
            is_deleted          INTEGER NOT NULL DEFAULT 0,
            deleted_at          INTEGER,
            exclude_from_profile INTEGER NOT NULL DEFAULT 0
        );

        CREATE INDEX IF NOT EXISTS idx_notes_updated ON notes(updated_at DESC);
        CREATE INDEX IF NOT EXISTS idx_notes_deleted ON notes(is_deleted, deleted_at);

        CREATE TABLE IF NOT EXISTS note_revisions (
            note_id             TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            revision            INTEGER NOT NULL,
            title               TEXT NOT NULL DEFAULT '',
            body_md             TEXT NOT NULL DEFAULT '',
            saved_at            INTEGER NOT NULL,
            PRIMARY KEY (note_id, revision)
        );

        CREATE TABLE IF NOT EXISTS knowledge_bases (
            id                  TEXT PRIMARY KEY,
            name                TEXT NOT NULL,
            description         TEXT NOT NULL DEFAULT '',
            created_at          INTEGER NOT NULL,
            updated_at          INTEGER NOT NULL
        );

        CREATE TABLE IF NOT EXISTS kb_membership (
            kb_id               TEXT NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
            note_id             TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            added_at            INTEGER NOT NULL,
            PRIMARY KEY (kb_id, note_id)
        );

        CREATE VIRTUAL TABLE IF NOT EXISTS fts_notes USING fts5(
            note_id UNINDEXED,
            title,
            body,
            tokenize = 'unicode61 remove_diacritics 2'
        );

        -- 笔记正文分块（R2）：检索命中可以按块回原件（char_start/char_end）。
        -- content_revision 与 note_revisions 的修订号对齐——过期分块不写回索引。
        CREATE TABLE IF NOT EXISTS note_chunks (
            note_id            TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            chunk_index        INTEGER NOT NULL,
            content            TEXT NOT NULL,
            char_start         INTEGER NOT NULL,
            char_end           INTEGER NOT NULL,
            content_revision   INTEGER NOT NULL,
            PRIMARY KEY (note_id, chunk_index)
        );

        CREATE VIRTUAL TABLE IF NOT EXISTS fts_note_chunks USING fts5(
            note_id UNINDEXED,
            chunk_index UNINDEXED,
            content,
            tokenize = 'unicode61 remove_diacritics 2'
        );

        -- 分块向量（R2 向量化分块）：语义召回按块，身份三元组 + content_revision
        -- 防「过期嵌入写回索引」（LOCAL_DATA_AND_AI：索引任务携带目标修订号）。
        CREATE TABLE IF NOT EXISTS note_chunk_embeddings (
            note_id            TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            chunk_index        INTEGER NOT NULL,
            dim                INTEGER NOT NULL,
            embedding          BLOB NOT NULL,
            provider           TEXT NOT NULL DEFAULT '',
            model              TEXT NOT NULL DEFAULT '',
            content_revision   INTEGER NOT NULL,
            updated_at         INTEGER NOT NULL,
            PRIMARY KEY (note_id, chunk_index)
        );

        -- 笔记属性（P2-1）：字段定义与取值。字段是**用户数据**，随备份迁移。
        -- kind 建好后不可改：改类型会让已填的值含义漂移（日期变文本，排序立刻失真），
        -- 所以库里没有「改 kind」的写路径，只有新建字段再迁移值。
        CREATE TABLE IF NOT EXISTS note_properties (
            id           TEXT PRIMARY KEY,
            name         TEXT NOT NULL,
            kind         TEXT NOT NULL CHECK (kind IN
                         ('text','number','date','select','multiselect','relation','formula')),
            options_json TEXT NOT NULL DEFAULT '[]',
            formula_json TEXT,
            sort_order   INTEGER NOT NULL DEFAULT 0,
            created_at   INTEGER NOT NULL,
            updated_at   INTEGER NOT NULL
        );

        -- 取值：一条笔记一个字段最多一行；**空值不写行**——这也是「空值不占行」的落地方式，
        -- 否则每个笔记都会拖着全字段的空行，筛选与导出都要额外过滤。
        CREATE TABLE IF NOT EXISTS note_property_values (
            note_id     TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            property_id TEXT NOT NULL REFERENCES note_properties(id) ON DELETE CASCADE,
            value_json  TEXT NOT NULL,
            updated_at  INTEGER NOT NULL,
            PRIMARY KEY (note_id, property_id)
        );
        CREATE INDEX IF NOT EXISTS idx_property_values_prop ON note_property_values(property_id);

        -- 对象类型（P2-5）。**类型不拥有字段**：property_ids 只是引用，
        -- 删类型不删字段、不删已填的值——用户填的内容不是类型的附属品。
        CREATE TABLE IF NOT EXISTS note_types (
            id             TEXT PRIMARY KEY,
            name           TEXT NOT NULL,
            property_ids   TEXT NOT NULL DEFAULT '[]',
            default_view   TEXT REFERENCES note_views(id) ON DELETE SET NULL,
            created_at     INTEGER NOT NULL,
            updated_at     INTEGER NOT NULL
        );

        CREATE TABLE IF NOT EXISTS note_type_members (
            note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            type_id TEXT NOT NULL REFERENCES note_types(id) ON DELETE CASCADE,
            PRIMARY KEY (note_id, type_id)
        );

        -- 内容验证与过期（P2-7）。核实状态是**用户的判断**，不是系统判定：
        -- 过期不自动改状态、不自动删内容——那是系统替用户下判断。
        CREATE TABLE IF NOT EXISTS content_verifications (
            target_kind  TEXT NOT NULL CHECK (target_kind IN ('note','material')),
            target_id    TEXT NOT NULL,
            state        TEXT NOT NULL CHECK (state IN ('unverified','pending','verified')),
            owner        TEXT NOT NULL DEFAULT '',
            note         TEXT NOT NULL DEFAULT '',
            due_at       INTEGER,
            updated_at   INTEGER NOT NULL,
            PRIMARY KEY (target_kind, target_id)
        );

        -- 复核记录：**只增不改**。删了就无法回答「谁在何时确认过什么」。
        CREATE TABLE IF NOT EXISTS verification_log (
            id           TEXT PRIMARY KEY,
            target_kind  TEXT NOT NULL,
            target_id    TEXT NOT NULL,
            from_state   TEXT NOT NULL,
            to_state     TEXT NOT NULL,
            owner        TEXT NOT NULL DEFAULT '',
            note         TEXT NOT NULL DEFAULT '',
            changed_at   INTEGER NOT NULL
        );
        CREATE INDEX IF NOT EXISTS idx_verification_log_target
            ON verification_log(target_kind, target_id, changed_at);

        -- 保存的视图（P2-2）。**视图是投影，不是副本**：这一行只存「怎么显示」
        -- （类型、筛选、排序、分组字段、列配置），绝不存正文或取值快照。
        -- 存副本看起来更快，但一复制就永久分叉——改一处、处处更新才是这一批的要求。
        CREATE TABLE IF NOT EXISTS note_views (
            id             TEXT PRIMARY KEY,
            name           TEXT NOT NULL,
            kind           TEXT NOT NULL CHECK (kind IN ('table','kanban','calendar','gallery')),
            filter_json    TEXT NOT NULL DEFAULT '{"conditions":[]}',
            sort_json      TEXT NOT NULL DEFAULT '[]',
            group_property TEXT,
            date_property  TEXT,
            image_property TEXT,
            columns_json   TEXT NOT NULL DEFAULT '[]',
            created_at     INTEGER NOT NULL,
            updated_at     INTEGER NOT NULL
        );

        -- 笔记别名（P2-3）。别名与标题同权参与检索，但**标题仍唯一**，别名允许重名
        -- （重名时搜索返回多条，不静默取第一条）。
        -- 为什么单独建表而不是塞进 tags_json：别名要能反查「这个词命中哪些笔记」，
        -- 塞进 JSON 数组后每次检索都要全表扫；而且标签是分类、别名是名字，语义不同。
        CREATE TABLE IF NOT EXISTS note_aliases (
            note_id    TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            alias      TEXT NOT NULL,
            created_at INTEGER NOT NULL,
            PRIMARY KEY (note_id, alias)
        );
        CREATE INDEX IF NOT EXISTS idx_note_aliases_alias ON note_aliases(alias);

        -- 标签层级（P2-4）。标签成为独立实体：旧 notes.tags_json 里的扁平标签按 '/' 拆段
        -- 建层级，「工作/会议」与「生活/会议」是两个**不同**标签（靠完整路径区分，不是末段）。
        -- 改名是重写路径前缀，关联按 id 走，所以批量改名不丢笔记。
        CREATE TABLE IF NOT EXISTS tags (
            id         TEXT PRIMARY KEY,
            path       TEXT NOT NULL,
            parent_id  TEXT REFERENCES tags(id) ON DELETE CASCADE,
            created_at INTEGER NOT NULL,
            updated_at INTEGER NOT NULL,
            UNIQUE(path)
        );
        CREATE INDEX IF NOT EXISTS idx_tags_parent ON tags(parent_id);

        CREATE TABLE IF NOT EXISTS note_tags (
            note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            tag_id  TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
            PRIMARY KEY (note_id, tag_id)
        );

        -- 项目记忆（R4/D06 最小闭环）：项目 = 背景/决策/约束/未决问题的
        -- 容器，成员引用现有笔记（不复制正文）；archived_at 有值 = 封存，
        -- 封存的项目不再污染其它项目上下文（导出与检索都跳过）。
        CREATE TABLE IF NOT EXISTS projects (
            id                  TEXT PRIMARY KEY,
            name                TEXT NOT NULL,
            description         TEXT NOT NULL DEFAULT '',
            created_at          INTEGER NOT NULL,
            updated_at          INTEGER NOT NULL,
            archived_at         INTEGER
        );

        CREATE TABLE IF NOT EXISTS project_members (
            project_id          TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
            note_id             TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            added_at            INTEGER NOT NULL,
            PRIMARY KEY (project_id, note_id)
        );

        -- 外部连接授权：项目笔记只读和全库能力分开签发；令牌本身不存库。
        CREATE TABLE IF NOT EXISTS mcp_grants (
            id                  TEXT PRIMARY KEY,
            client_label        TEXT NOT NULL,
            scope               TEXT NOT NULL CHECK (scope IN ('project', 'library')),
            project_id          TEXT REFERENCES projects(id),
            token_hash          TEXT NOT NULL UNIQUE,
            library_read        INTEGER NOT NULL DEFAULT 0 CHECK (library_read IN (0, 1)),
            card_write          INTEGER NOT NULL DEFAULT 0 CHECK (card_write IN (0, 1)),
            material_write      INTEGER NOT NULL DEFAULT 0 CHECK (material_write IN (0, 1)),
            created_at          INTEGER NOT NULL,
            revoked_at          INTEGER,
            policy_version      INTEGER NOT NULL,
            CHECK ((scope = 'project' AND project_id IS NOT NULL AND library_read = 0 AND card_write = 0 AND material_write = 0)
                OR (scope = 'library' AND project_id IS NULL AND (library_read = 1 OR card_write = 1 OR material_write = 1)))
        );

        -- 审计只记录授权与动作，不包含查询、正文或令牌。
        CREATE TABLE IF NOT EXISTS mcp_audit (
            id                  INTEGER PRIMARY KEY AUTOINCREMENT,
            grant_id            TEXT NOT NULL REFERENCES mcp_grants(id),
            occurred_at         INTEGER NOT NULL,
            operation           TEXT NOT NULL,
            outcome             TEXT NOT NULL CHECK (outcome IN ('allowed', 'denied'))
        );

        -- 个人画像（R4/D05）：三类声明（用户填写/行为统计/AI 推测）+ 治理。
        -- confirmed_at 有值 = 用户确认的事实；denied = 用户否认；
        -- superseded_by 指向修正后的新声明（旧声明保留可追溯）。
        -- profile_denials 是「阻止同源自动重建」的关键：否认/删除留下
        -- 证据指纹，学习管线再遇到同一证据源时不得重新提出（路线图明确：
        -- 删除应生成阻止同源旧证据自动重建的标记，用户重新允许后才学习）。
        CREATE TABLE IF NOT EXISTS profile_claims (
            id                  TEXT PRIMARY KEY,
            kind                TEXT NOT NULL,             -- 'fact' | 'inference' | 'statistic'
            content             TEXT NOT NULL,
            evidence_json       TEXT NOT NULL DEFAULT '[]', -- 证据：素材/笔记 id 列表
            scope               TEXT NOT NULL DEFAULT 'global', -- 'global' | 项目 id
            created_at          INTEGER NOT NULL,
            confirmed_at        INTEGER,
            expires_at          INTEGER,
            denied_at           INTEGER,
            superseded_by       TEXT,
            status              TEXT NOT NULL DEFAULT 'active' -- 'active' | 'paused'
        );

        CREATE TABLE IF NOT EXISTS profile_denials (
            evidence_fingerprint TEXT PRIMARY KEY,           -- 证据集合的稳定指纹
            denied_at           INTEGER NOT NULL
        );

        -- 目标（R4/D04）：用户明确设定的目标与完成条件；进展**只靠证据关联**，
        -- 没有「缺勤扣分」——status 只有 active/achieved/abandoned 三种，
        -- 「缺少记录」不是第四种状态（路线图：不凭记录少就评价一个人）。
        CREATE TABLE IF NOT EXISTS goals (
            id                  TEXT PRIMARY KEY,
            title               TEXT NOT NULL,
            done_criteria       TEXT NOT NULL,              -- 用户写的完成条件
            scope               TEXT,                       -- 可关联项目（NULL=生活目标）
            created_at          INTEGER NOT NULL,
            achieved_at         INTEGER,                    -- 用户确认达成的时间
            abandoned_at        INTEGER,
            review_note         TEXT NOT NULL DEFAULT ''    -- 达成/放弃时的一句话回顾
        );

        -- 目标 ↔ 证据（素材/笔记 id）：进展的可追溯面。证据缺失 = 没有关联，
        -- 不产生任何负面状态——判定只看 done_criteria 是否被用户确认。
        CREATE TABLE IF NOT EXISTS goal_evidence (
            goal_id             TEXT NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
            evidence_id         TEXT NOT NULL,              -- 笔记或素材 id（不建 FK：两类表）
            kind                TEXT NOT NULL,              -- 'note' | 'material'
            linked_at           INTEGER NOT NULL,
            PRIMARY KEY (goal_id, evidence_id)
        );
        CREATE INDEX IF NOT EXISTS idx_goal_evidence_linked_at ON goal_evidence(linked_at);

        -- 同步状态（P3-1）。三张表与其余表一样用 IF NOT EXISTS 幂等建，
        -- 老库打开即补齐；同步状态本身**惰性填**（读到某实体才补一行），
        -- 避免「打开老库就全表扫一遍」。
        --
        -- 用 revision 递增而不是时间戳：本仓踩过 mtime 的坑（Linux 粗时钟约 4ms 粒度，
        -- 两次不同写入可能拿到同一个 mtime），时间不能当版本。
        -- revision 是**每个实体各自**的版本（判断「同不同步」用）；
        -- local_seq 是**全局单调计数器**（判断「自上次以来变了什么」用）。
        -- 两者缺一不可：只有各自版本时，单个游标无法表达增量集合；
        -- 只有全局序号时，又判断不出某实体是否是冲突。
        -- local_seq 由 AUTOINCREMENT 保证单调且不复用——SQLite 的 rowid 在删除后会复用，
        -- 复用会让「已同步过的序号」再出现，导致漏推。
        CREATE TABLE IF NOT EXISTS sync_state (
            local_seq     INTEGER PRIMARY KEY AUTOINCREMENT,
            entity_kind   TEXT NOT NULL,          -- material|card|artifact|note|tag|...
            entity_id     TEXT NOT NULL,
            revision      INTEGER NOT NULL,       -- 本端每实体递增，不是时间戳
            synced_revision INTEGER,            -- 旧分片的重放水位及最近确认的版本
            local_dirty   INTEGER NOT NULL DEFAULT 0,
            base_fingerprint TEXT NOT NULL DEFAULT '', -- 写入所基于的内容摘要
            deleted_at    INTEGER,                -- 墓碑：只标记不物理删
            origin_device TEXT NOT NULL,
            updated_at    INTEGER NOT NULL,
            UNIQUE(entity_kind, entity_id)
        );
        CREATE INDEX IF NOT EXISTS idx_sync_state_seq ON sync_state(local_seq);

        -- 被「采用远端」覆盖掉的本地历史行（挪走而不是删除，见 sync_engine 的说明）。
        -- 记录侧车：让 append-only 与「当前修订那一版必须与当前态一致」同时成立。
        CREATE TABLE IF NOT EXISTS sync_displaced_revisions (
            note_id  TEXT NOT NULL,
            revision INTEGER NOT NULL,
            title    TEXT NOT NULL,
            body_md  TEXT NOT NULL,
            saved_at INTEGER NOT NULL,
            -- 唯一键：同一篇同一版号只留**一份**被覆盖的内容。
            -- 不设唯一键的话，反复「采用远端」会让同一版号堆出多行，
            -- 事后无法判断哪一行才是用户当时真正丢掉的版本。
            -- 用 INSERT ... ON CONFLICT DO NOTHING：第一次丢掉的那份才是有意义的那份。
            UNIQUE (note_id, revision)
        );

        CREATE TABLE IF NOT EXISTS sync_seen_shards (
            name TEXT PRIMARY KEY
        );

        CREATE TABLE IF NOT EXISTS sync_devices (
            id           TEXT PRIMARY KEY,
            name         TEXT NOT NULL,
            last_seen_at INTEGER NOT NULL,
            last_cursor  TEXT,                    -- 不透明；由后端适配器解释，引擎不解析
            revoked_at   INTEGER                  -- 有值 = 已撤销，推拉都被拒
        );

        -- 冲突副本（P3-1.3）。放内存会在重启后丢，用户隔天回来发现冲突没了、
        -- 数据被静默选了一边——所以必须落库。
        CREATE TABLE IF NOT EXISTS sync_conflicts (
            id           TEXT PRIMARY KEY,
            entity_kind  TEXT NOT NULL,
            entity_id    TEXT NOT NULL,
            local_json   TEXT NOT NULL,
            remote_json  TEXT NOT NULL,
            local_rev    INTEGER NOT NULL,
            remote_rev   INTEGER NOT NULL,
            detected_at  INTEGER NOT NULL,
            resolved_at  INTEGER,                 -- 空 = 还没合并
            resolution   TEXT                     -- keep_local|keep_remote|merged
        );
        CREATE INDEX IF NOT EXISTS idx_sync_conflicts_open ON sync_conflicts(resolved_at);
`

// writePragma 是写连接（含新建）用的 URI 参数，与 Rust open_db 的三条 PRAGMA 对齐：
// WAL 便于并发读、foreign_keys 让外键真正生效、synchronous=NORMAL 平衡写入与安全。
const writePragma = "mode=rw&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)" +
	"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"

// createPragma 与 writePragma 相同，只是允许创建文件。
const createPragma = "mode=rwc&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)" +
	"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"

// Create 新建（或打开已有）资料库并补齐表结构。
//
// Rust 的 open_db 每次打开都会跑 init_tables：既建库也迁移老库。这里保持同一语义，
// 只是把「新建」与「只读打开」分成两个入口——只读入口仍然不写库。
func Create(ctx context.Context, path string) (*Library, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, errtext.Wrap("创建资料库目录失败", err)
	}
	return openWith(ctx, path, createPragma, true, true)
}

// ensureSchema 执行建表批次并补齐历史遗留的列（与 Rust init_tables 的迁移段逐条对齐）。
// 只在可写连接上调用；只读打开不会动库。
func ensureSchema(ctx context.Context, db *sql.DB) error {
	// 版本门槛（批 2-C4）：未来版本的库必须明确拒绝，不按老语义硬跑。
	// 以后某版可能改过列的语义（例如把 is_deleted 从 0/1 改成三态），
	// 按老语义写会静默写坏用户数据。
	if err := checkSchemaVersion(ctx, db); err != nil {
		return err
	}
	// **整段迁移在一个事务里跑**（2026-12-09 补）：此前每一步各自自动提交，
	// 中途任何一步失败（磁盘满、被锁、DDL 报错）都会留下「改了一半」的库，
	// 而 user_version 还没盖章——下次打开会从中间重跑，用户既不知道发生了什么，也退不回去。
	// 实测（sqlite3 内存库）：事务里 ALTER 成功后再执行一条必败的 DDL 并 ROLLBACK，
	// 表结构完整回到迁移前，说明这条路径能真正提供「失败即回退」。
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if err := migrateSchemaWithHook(ctx, tx); err != nil {
		return err
	}
	// 迁移完成后再盖章，且与迁移**同一个事务**：提交成功才算升级成功。
	current, err := schemaVersion(ctx, tx)
	if err != nil {
		return err
	}
	if current < schemaBaselineVersion {
		if err := stampSchemaVersion(ctx, tx, schemaBaselineVersion); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// execQuerier 让迁移步骤既能跑在 *sql.DB（测试与兼容调用）上，也能跑在事务里。
// 只有「整段在一个事务里」才能提供失败回退，所以生产路径一律传 *sql.Tx。
type execQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// migrationWrap 是测试注入点：生产恒为 nil（见 schema_migration_rollback_test.go）。
//
// **为什么做成「包装函数」而不是在包内引用测试类型**：一开始写的是 migrateSchemaWithHook 里
// 直接 new 一个 failingQuerier，而那个类型只定义在 _test.go 里——非测试构建编不过
// （go build 报 undefined: failingQuerier），CI 的竞态 job 当场红。
// 改成注入函数后，生产代码不引用任何测试符号。
var migrationWrap func(execQuerier) execQuerier

// migrateSchemaWithHook 走包装函数（若测试设置了它），否则就是 migrateSchema 本身。
func migrateSchemaWithHook(ctx context.Context, db execQuerier) error {
	if migrationWrap != nil {
		db = migrationWrap(db)
	}
	return migrateSchema(ctx, db)
}

// migrateSchema 是原先 ensureSchema 的主体：建表 + 逐列补齐 + 一次性的派生索引重建。
// 抽出来是为了让它能被包在事务里（见 ensureSchema）。
func migrateSchema(ctx context.Context, db execQuerier) error {
	if _, err := db.ExecContext(ctx, SchemaSQL); err != nil {
		return err
	}
	// 任务队列表与资料库同库同事务创建（ADR-0045）；单条 SchemaSQL 保持唯一来源。
	if _, err := db.ExecContext(ctx, taskqueue.SchemaSQL); err != nil {
		return err
	}
	// 碎片来源元数据（WP-01）：同样随资料库迁移事务创建，单表随 notes 级联删除。
	if _, err := db.ExecContext(ctx, fragments.SchemaSQL); err != nil {
		return err
	}
	// 转写分段与运行记录（WP-01 派生层）：随 notes 级联删除。
	if _, err := db.ExecContext(ctx, transcripts.SchemaSQL); err != nil {
		return err
	}
	// 学习域（WP-01/WP-08）：学习目标 → 大纲节点 → 资料覆盖映射。
	if _, err := db.ExecContext(ctx, learning.SchemaSQL); err != nil {
		return err
	}
	// 题库与作答（WP-01/WP-08）：题目不可变契约 + 作答事件（错题本为派生视图）。
	if _, err := db.ExecContext(ctx, questions.SchemaSQL); err != nil {
		return err
	}
	// 信息流（WP-01/WP-06）：来源配置（凭据仅存引用）+ 轻量条目与阅读状态。
	if _, err := db.ExecContext(ctx, feeds.SchemaSQL); err != nil {
		return err
	}
	// 媒体内容寻址元数据（WP-03）：blob 文件在 blobs/<sha前两位>/<sha256>，与库同事务建表。
	if _, err := db.ExecContext(ctx, blobstore.SchemaSQL); err != nil {
		return err
	}
	// 笔记级个人画像排除（D05）：老库默认不排除；升级失败必须中止，不能丢掉隐私设置。
	if err := ensureColumn(ctx, db, "notes", "exclude_from_profile",
		"ALTER TABLE notes ADD COLUMN exclude_from_profile INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// 旧库缺少共同基线时，拉取以当前内容为准，分歧保留为冲突。
	if err := ensureColumn(ctx, db, "sync_state", "synced_revision",
		"ALTER TABLE sync_state ADD COLUMN synced_revision INTEGER"); err != nil {
		return err
	}
	if err := ensureColumn(ctx, db, "sync_state", "local_dirty",
		"ALTER TABLE sync_state ADD COLUMN local_dirty INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := ensureColumn(ctx, db, "sync_state", "base_fingerprint",
		"ALTER TABLE sync_state ADD COLUMN base_fingerprint TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// First open establishes the boundary for trustworthy per-review history.
	// Legacy aggregate counters are intentionally not backfilled as events.
	if _, err := db.ExecContext(ctx,
		"INSERT OR IGNORE INTO meta (key,value) VALUES ('review_history_started_at',?)",
		time.Now().Unix()); err != nil {
		return err
	}
	// 旧 cards 表可能没有 edited_at（R4 编辑历史）。
	if err := ensureColumn(ctx, db, "cards", "edited_at",
		"ALTER TABLE cards ADD COLUMN edited_at INTEGER"); err != nil {
		return err
	}
	// 向量空间身份列（R2 版本化）。
	hadProvider, err := hasColumn(ctx, db, "card_embeddings", "provider")
	if err != nil {
		return err
	}
	if !hadProvider {
		// **不要丢弃这里的错误**（2026-12-14 改，独立审查发现）：原来写成
		// `_, _ = db.ExecContext(...)` 并注释「列已存在时失败属预期」——但上面已经
		// 用 hasColumn 判过 provider 不存在，所以「列已存在」不是预期分支。
		// SQLite 的错误不区分原因：磁盘满、库被锁、表被外部改坏都会走到同一个被丢弃
		// 的分支，迁移照常提交并盖章 user_version，症状随后出现在很远的地方
		// （某次写向量时 no such column provider），而迁移早已「成功」。
		// 与旁边的 ensureColumn 对齐：检查过不存在就无条件返回错误。
		if err := ensureColumn(ctx, db, "card_embeddings", "provider",
			"ALTER TABLE card_embeddings ADD COLUMN provider TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	// model 与 provider 成对出现：旧库可能只有其中一个（半迁移中断），所以单独判。
	if err := ensureColumn(ctx, db, "card_embeddings", "model",
		"ALTER TABLE card_embeddings ADD COLUMN model TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// 产物证据里的笔记 id 列（R4/D07）。
	if err := ensureColumn(ctx, db, "artifacts", "source_note_ids",
		"ALTER TABLE artifacts ADD COLUMN source_note_ids TEXT NOT NULL DEFAULT '[]'"); err != nil {
		return err
	}
	// 派生层溯源元数据（WP-01）：模板/模型/依据版本/状态/生成时间；老库平滑补列。
	for _, col := range []struct{ name, ddl string }{
		{"template", "ALTER TABLE artifacts ADD COLUMN template TEXT NOT NULL DEFAULT ''"},
		{"model", "ALTER TABLE artifacts ADD COLUMN model TEXT NOT NULL DEFAULT ''"},
		{"based_on", "ALTER TABLE artifacts ADD COLUMN based_on TEXT NOT NULL DEFAULT ''"},
		{"status", "ALTER TABLE artifacts ADD COLUMN status TEXT NOT NULL DEFAULT 'ready'"},
		{"generated_at", "ALTER TABLE artifacts ADD COLUMN generated_at INTEGER NOT NULL DEFAULT 0"},
	} {
		if err := ensureColumn(ctx, db, "artifacts", col.name, col.ddl); err != nil {
			return err
		}
	}
	// 旧版未核对修订号的分块向量可能与当前正文不符，只重建派生索引。
	var verified bool
	if err := db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM meta WHERE key = 'note_chunk_revision_verified')").Scan(&verified); err != nil {
		return err
	}
	if !verified {
		// 整段已在外层事务里：这里用 db（即 *sql.Tx），不要再开内层事务。
		if _, err := db.ExecContext(ctx, "INSERT OR IGNORE INTO meta VALUES ('note_chunk_revision_verified', '1')"); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, "DELETE FROM note_chunk_embeddings"); err != nil {
			return err
		}
	}
	// 盖章在外层事务里完成（见 ensureSchema）：迁移与盖章同一事务，提交成功才算升级成功。
	// 只升不降：版本已经是更高值时 checkSchemaVersion 已经拒绝，走不到这里。
	return nil
}

func ensureColumn(ctx context.Context, db execQuerier, table, column, ddl string) error {
	ok, err := hasColumn(ctx, db, table, column)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	_, err = db.ExecContext(ctx, ddl)
	return err
}

func hasColumn(ctx context.Context, db execQuerier, table, column string) (bool, error) {
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid     int
			name    string
			ctype   string
			notNull int
			dflt    sql.NullString
			pk      int
		)
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}
