package main

import (
	"io/fs"
	"strings"
	"testing"
)

// 安装包里嵌的前端必须来自当前源码。
//
// 2026-12-14：发布前想确认「包里跑的是不是最新逻辑」，用 strings 查中文查不到，
// 差点误判成「包是旧的」——实际是 strings 只认 ASCII，中文抓不到（工具限制），
// 按 UTF-8 字节在二进制里查才准。这条路值得固化：
// TestEmbeddedBundleIsCurrent 只比对 index.html 与主 bundle 名，它能发现
// 「只跑了 Vite 没重新 go build」，但回答不了「某个具体行为改动到底进没进包」。
//
// 判据用「只有本版才有的界面文案」：它们是行为变更的直接产物，改了却没重新
// 构建时这里会先红。文案若改名，这条测试会跟着红——那正是提醒你同步的地方。
func TestEmbeddedAssetsCarryCurrentUiStrings(t *testing.T) {
	var buf strings.Builder
	files := 0
	err := fs.WalkDir(assets, "assets/dist", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".js") {
			return nil
		}
		data, readErr := fs.ReadFile(assets, path)
		if readErr != nil {
			return readErr
		}
		files++
		buf.Write(data)
		return nil
	})
	if err != nil {
		t.Fatalf("遍历嵌入的 assets/dist 失败（先跑 tools/build_workbench_go.sh）: %v", err)
	}
	if files == 0 {
		t.Fatal("嵌入的 assets/dist 里一个 .js 都没有——扫描根失效时这条会恒绿，先查路径")
	}

	all := buf.String()
	for _, needle := range []string{
		"本轮知识测验完成",
		"温故复习的到期安排保持原样",
		"KnowFlick · 回顾提醒",
		"全局快捷键未注册",
	} {
		if !strings.Contains(all, needle) {
			t.Errorf("界面文案 %q 不在嵌入的前端里，说明包跑的不是当前源码", needle)
		}
	}
}
