package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 首次按 ⌥Space 必须让胶囊出现。
//
// 2026-12-13 实测缺陷：toggleCapsule 里新建窗口后**直接 return**，没调 Show()。
// 结果是用户第一次按 ⌥Space 毫无反应，要按第二次才走到 Show 分支——
// 首次使用就失灵，最容易让人判定「这个功能坏了」。
//
// 为什么用静态契约而不是行为测试：s.app 是 *application.App，构造它要起整个
// Wails 运行时；而这里的缺陷形态很固定——「新建 capsuleWindow 的分支里有没有 Show」。
func TestCapsuleCreatedBranchShowsWindow(t *testing.T) {
	source, err := os.ReadFile("shortcut_service.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)

	start := strings.Index(text, "func (s *PreviewService) toggleCapsule()")
	if start < 0 {
		t.Fatal("找不到 toggleCapsule —— 函数改名了就把这条测试一起改")
	}
	rest := text[start:]
	end := strings.Index(rest[1:], "\nfunc ")
	if end < 0 {
		t.Fatal("找不到 toggleCapsule 的结尾")
	}
	body := rest[:end+1]

	nilBranch := strings.Index(body, "capsuleWindow == nil")
	if nilBranch < 0 {
		t.Fatal("toggleCapsule 里没有创建分支——结构变了，先确认逻辑再改此测试")
	}
	// 取「创建分支」的整段：从 capsuleWindow == nil 到下一个看起来是分支收尾的 `}` 行。
	// 不能按第一个 "return" 切——注释里就写着「原来直接 return」，会在词上截断（实测踩到）。
	branch := body[nilBranch:]
	closing := strings.Index(branch, "\n\t\t\treturn")
	if closing < 0 {
		t.Fatal("创建分支里找不到 return，结构变了")
	}
	created := branch[:closing]

	if !regexp.MustCompile(`\bwindow\.Show\(\)`).MatchString(created) {
		t.Fatal("创建胶囊窗口的分支里没有 window.Show()——首次按 ⌥Space 会毫无反应，" +
			"用户要按第二次才看得到窗口")
	}
}
