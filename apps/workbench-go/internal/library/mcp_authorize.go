package library

import (
	"context"

	"knowflick.local/workbench-go/internal/mcpgrants"
)

// 授权入口（P3-6.2）。跨包拿不到 l.db，正是想让「谁能校验权限」只有一个出口——
// 直接暴露 db 会让任何调用方绕过审计写入。

// AuthorizeOperation 校验令牌能否执行 operation，并写一条审计。
//
// 之所以放在 Library 上而不是让调用方自己查：
//   - 审计必须与校验同一事务上下文，分开写会出现「放行了但没留痕」；
//   - 只读库上没有任何授权可用，直接拒绝（撤销/签发都需要写库）。
func (l *Library) AuthorizeOperation(ctx context.Context, token, operation string, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	return mcpgrants.Authorize(ctx, l.db, token, operation, now)
}

// ListAuditEntries 返回最近审计记录（最新在前）。
func (l *Library) ListAuditEntries(ctx context.Context, limit int) ([]mcpgrants.AuditEntry, error) {
	return mcpgrants.ListAudit(ctx, l.db, limit)
}
