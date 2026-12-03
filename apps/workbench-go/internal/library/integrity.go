package library

import (
	"context"
	"strings"
)

// 完整性检查（崩溃取证 P0）。
//
// 为什么放在 library 包内：Library.db 是私有字段，PRAGMA 只能在包内执行。
// 对外只暴露一个方法，调用方不需要知道 SQLite 的细节。
//
// 口径：只做 PRAGMA quick_check（快，够发现结构性损坏）。完整 integrity_check
// 在大库上要几秒，由需要的人显式再跑，不塞进每次启动。

// QuickCheck 返回 quick_check 的结果文本。正常时是 "ok"；
// 损坏时 SQLite 返回逐条问题描述（可能多行），这里用分号拼成一行便于日志。
func (l *Library) QuickCheck(ctx context.Context) (string, error) {
	var tables int
	// 空库或结构未就绪时直接放弃，不把「没表」误报成「损坏」。
	if err := l.db.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_schema WHERE type = 'table'").Scan(&tables); err != nil {
		return "", err
	}
	if tables == 0 {
		return "ok", nil
	}
	rows, err := l.db.QueryContext(ctx, "PRAGMA quick_check")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	out := make([]string, 0, 4)
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return "", err
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(out) == 0 {
		return "ok", nil
	}
	return strings.Join(out, "; "), nil
}
