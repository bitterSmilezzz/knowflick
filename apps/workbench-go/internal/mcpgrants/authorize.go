package mcpgrants

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"knowflick.local/workbench-go/internal/errtext"
)

// 授权校验（P3-6.2）。CLI 等外部入口在**执行动作之前**调 Authorize，
// 由它决定「这次能不能做」，并把结果记进 mcp_audit。
//
// 三条原则：
//   - 默认拒绝：没有匹配的未撤销授权，一律拒；
//   - 审计全量：allowed 与 denied 都记，只记允许等于无法追查越权尝试；
//   - 审计不含正文、查询词或令牌——只记「谁在什么时候做了什么、成没成」。

// AuditRetention 与设置页口径一致：审计只留最近一万条，超出删最旧的。
const AuditRetention = 10000

// Operation 是受授权保护的动作名。新增动作必须在这里登记，
// 否则 Authorize 会以「未知操作」拒绝（而不是默认放行）。
const (
	OpCardWrite     = "card_write"
	OpMaterialWrite = "material_write"
	OpLibraryRead   = "library_read"
)

// ErrNotGranted 表示没有可用的授权。单独的错误值让调用方能区分
// 「没授权」与「授权查不出去」——前者是用户要去做的事，后者是故障。
var ErrNotGranted = errors.New("这次操作没有授权：请先在设置页创建连接授权并授予相应权限")

// authorizeOperation 校验一项权限位是否被该操作需要。
func requiredField(operation string) (string, error) {
	switch operation {
	case OpCardWrite:
		return "card_write", nil
	case OpMaterialWrite:
		return "material_write", nil
	case OpLibraryRead:
		return "library_read", nil
	default:
		// 未知操作必须拒绝：放过它等于给未来新增的每个动作开了后门。
		return "", fmt.Errorf("未知的授权操作 %s", operation)
	}
}

// Authorize 用令牌校验「能不能做 operation」，并把结果写进审计。
//
// 令牌只以哈希比对，明文不落库；查不到、已撤销、权限位不足，三种都记 denied。
func Authorize(ctx context.Context, db *sql.DB, token, operation string, now int64) error {
	field, err := requiredField(operation)
	if err != nil {
		return err
	}
	if token == "" {
		return ErrNotGranted
	}
	hash := TokenHash(token)
	var (
		grantID string
		allowed bool
		revoked sql.NullInt64
	)
	// 先把三个权限位都取出来：既要判断本次操作，也要在 denied 时区分
	// 「没这条授权」与「有授权但没这个权限」——界面回执要说清是哪一种。
	var (
		libraryRead, cardWrite, materialWrite bool
	)
	err = db.QueryRowContext(ctx, `
		SELECT id, library_read, card_write, material_write, revoked_at
		FROM mcp_grants WHERE token_hash = ?`, hash).Scan(
		&grantID, &libraryRead, &cardWrite, &materialWrite, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		// 查不到授权：没有 grant_id，审计表也写不进去（它是外键）。
		// 这是唯一不记审计的拒绝路径，必须写清原因。
		return ErrNotGranted
	}
	if err != nil {
		return errtext.Wrap("校验授权失败", err)
	}
	switch field {
	case "card_write":
		allowed = cardWrite
	case "material_write":
		allowed = materialWrite
	case "library_read":
		allowed = libraryRead
	}
	if revoked.Valid {
		allowed = false
	}
	outcome := "denied"
	if allowed {
		outcome = "allowed"
	}
	if err := recordAudit(ctx, db, grantID, now, operation, outcome); err != nil {
		// 审计写不进去就不放行：允许了却没留痕，等于事后无法追查。
		return err
	}
	if !allowed {
		if revoked.Valid {
			return fmt.Errorf("这次操作的授权已被撤销，不能继续")
		}
		return fmt.Errorf("这条授权没有 %s 权限：请在设置页为该连接补上对应权限", operation)
	}
	return nil
}

// recordAudit 写一条审计。只记授权 id、时间、操作与结果，
// 不记正文、查询词或令牌。
func recordAudit(ctx context.Context, db *sql.DB, grantID string, now int64, operation, outcome string) error {
	if _, err := db.ExecContext(ctx, `
		INSERT INTO mcp_audit (grant_id, occurred_at, operation, outcome)
		VALUES (?,?,?,?)`, grantID, now, operation, outcome); err != nil {
		return errtext.Wrap("写入审计失败", err)
	}
	// 轮转失败不拦动作本身：审计写成功就够了；多留几条只是占地方。
	_ = pruneAudit(ctx, db)
	return nil
}

// pruneAudit 只留最新 AuditRetention 条，删 id 最小的超量部分。
func pruneAudit(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
		DELETE FROM mcp_audit WHERE id IN (
			SELECT id FROM mcp_audit ORDER BY id ASC LIMIT MAX(0,
				(SELECT COUNT(*) FROM mcp_audit) - ?))`, AuditRetention)
	return err
}

// AuditEntry 是一条审计记录（界面与 CLI 都可读）。
// ClientLabel 来自授权表；授权已物理删除时为空，界面显示为「已删除连接」。
type AuditEntry struct {
	ID          int64  `json:"id"`
	GrantID     string `json:"grantId"`
	ClientLabel string `json:"clientLabel"`
	OccurredAt  int64  `json:"occurredAt"`
	Operation   string `json:"operation"`
	Outcome     string `json:"outcome"`
}

// ListAudit 返回最近的审计记录，最新在前。
func ListAudit(ctx context.Context, db *sql.DB, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx, `
		SELECT a.id, a.grant_id, COALESCE(g.client_label, ''), a.occurred_at, a.operation, a.outcome
		FROM mcp_audit a
		LEFT JOIN mcp_grants g ON g.id = a.grant_id
		ORDER BY a.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, errtext.Wrap("读取审计失败", err)
	}
	defer rows.Close()
	items := make([]AuditEntry, 0, limit)
	for rows.Next() {
		var item AuditEntry
		if err := rows.Scan(&item.ID, &item.GrantID, &item.ClientLabel, &item.OccurredAt, &item.Operation, &item.Outcome); err != nil {
			return nil, errtext.Wrap("读取审计失败", err)
		}
		items = append(items, item)
	}
	return items, errtext.Wrap("读取审计失败", rows.Err())
}
