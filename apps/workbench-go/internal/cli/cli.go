// Package cli 是 P3-6 的只读查询入口（F05 / M06）。
//
// 存在的理由：桌面壳只能人点，很多验证与日常取数没法脚本化。CLI 提供一条
// 「打开真实库 → 输出 JSON → 退出」的通道，不启 GUI、不写库。
//
// 明确不做：
//   - 不做交互式 shell；
//   - 不做写入（P3-6.2 的写入需要显式授权 + 审计，尚未落地）。
//     所以本包一律以**只读**方式打开库：写方法在只读库上自己会拒绝，
//     而且 CLI 根本不该有能力写。
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/library"
)

// Commands 是 CLI 子命令集合。main.go 用它判断「这次是不是 CLI 调用」。
var Commands = []string{"notes", "cards", "stats"}

// IsCommand 告诉调用方要不要走 CLI 路径而不是 GUI。
func IsCommand(name string) bool {
	for _, command := range Commands {
		if command == name {
			return true
		}
	}
	return false
}

// Run 执行一个 CLI 子命令。
//
// 返回 error 而不是自己 os.Exit：这样才能在测试里覆盖真实库文件，
// 也避免把「没匹配到子命令」当成错误。
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || !IsCommand(args[0]) {
		return errors.New("未知的查询命令")
	}
	command := args[0]
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	libraryPath := fs.String("library", "", "资料库 .db 路径（必填）")
	// 分页大小由库层的 PageSize 决定；这里只控制返回几页，
	// 免得 CLI 承诺一个库层做不到的粒度。
	paging := fs.Int("pages", 1, "取几页（每页由库层 PageSize 决定）")
	query := fs.String("query", "", "cards 命令的检索词（留空则列全部）")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *libraryPath == "" {
		return errors.New("请用 -library 指定资料库路径")
	}
	if *paging <= 0 || *paging > 20 {
		return errors.New("pages 必须在 1 到 20 之间")
	}
	lib, err := library.Open(ctx, *libraryPath)
	if err != nil {
		return err
	}
	defer func() { _ = lib.Close() }()

	switch command {
	case "notes":
		return runNotes(ctx, lib, *paging, stdout)
	case "cards":
		return runCards(ctx, lib, *query, *paging, stdout)
	case "stats":
		values, err := lib.Stats(ctx, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		return writeJSON(stdout, values)
	}
	return errors.New("未知的查询命令")
}

// runNotes 按页累加笔记。只输出标题与元数据：
// 正文可能很长且含私人内容，而命令行输出会进 shell 历史与终端回滚。
func runNotes(ctx context.Context, lib *library.Library, pages int, stdout io.Writer) error {
	rows := make([]map[string]any, 0)
	hasMore := false
	for page := 0; page < pages; page++ {
		result, err := lib.List(ctx, page*library.PageSize)
		if err != nil {
			return err
		}
		for _, note := range result.Notes {
			rows = append(rows, map[string]any{
				"id":        note.ID,
				"title":     note.Title,
				"revision":  note.Revision,
				"updatedAt": note.UpdatedAt,
				"deleted":   note.Deleted,
			})
		}
		hasMore = result.HasMore
		if !result.HasMore {
			break
		}
	}
	return writeJSON(stdout, map[string]any{"notes": rows, "hasMore": hasMore})
}

// runCards 同样只输出可公开的字段：卡片正文里可能含私人摘录。
func runCards(ctx context.Context, lib *library.Library, query string, pages int, stdout io.Writer) error {
	rows := make([]map[string]any, 0)
	hasMore := false
	for page := 0; page < pages; page++ {
		result, err := lib.BrowseCards(ctx, query, page*library.PageSize)
		if err != nil {
			return err
		}
		for _, card := range result.Cards {
			rows = append(rows, map[string]any{
				"id":      card.ID,
				"version": card.Version,
			})
		}
		hasMore = result.HasMore
		if !result.HasMore {
			break
		}
	}
	return writeJSON(stdout, map[string]any{"cards": rows, "hasMore": hasMore})
}

func writeJSON(w io.Writer, value any) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		// 用 errtext.Wrap 而不是 fmt.Errorf("%w")：后者会把底层英文错误原样拼进来，
		// 变成半中半英的消息（check_go_error_messages 会拦，本轮正是它抓到的）。
		return errtext.Wrap("输出 JSON 失败", err)
	}
	if _, err := fmt.Fprintln(w, string(encoded)); err != nil {
		return errtext.Wrap("写出结果失败", err)
	}
	return nil
}

// Help 返回子命令说明。
func Help() string {
	return strings.Join([]string{
		"只读查询（不启动界面、不写库）：",
		"  knowflick notes -library <db> [-pages N]",
		"  knowflick cards -library <db> [-query 词] [-pages N]",
		"  knowflick stats -library <db>",
	}, "\n")
}