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
	// **2026-12-14 补两条**，盯的是「周复盘/简报标题改成真实日期区间」那次修复。
	// 第一版我写的是 "知识洞察" 与 "–"——**那两条在旧包里也存在，是恒绿的**，
	// 实测新构建里才出现的真判据是下面这两个形态：
	//   ① "日–"：区间由「…日」+ U+2013 连接 + 「…日」拼成，旧文案里没有这个组合；
	//   ② 旧形态 "周知识洞察"（`第 N 周知识洞察`）必须**零命中**，命中就说明旧代码还在包里。
	// 两者一起才构成「真的换了」：只看新形态可能是别的文案，只看旧形态消失可能是被删了。
	for _, needle := range []string{
		"本轮知识测验完成",
		"温故复习的到期安排保持原样",
		"KnowFlick · 回顾提醒",
		"全局快捷键未注册",
		"日–",
	} {
		if !strings.Contains(all, needle) {
			t.Errorf("界面文案 %q 不在嵌入的前端里，说明包跑的不是当前源码", needle)
		}
	}

	// 负向判据：旧措辞必须真的不在包里。只断言新形态存在是不够的——
	// 旧代码可能还留着（比如只改了简报没改复盘，或只改了源文件没重新构建）。
	// 实测旧构建里 "周知识洞察" 命中、新构建里零命中，所以这条有区分度。
	if strings.Contains(all, "周知识洞察") {
		t.Error("嵌入的前端里仍有「周知识洞察」旧措辞——周复盘/简报的标题还没换成日期区间，" +
			"或改了源码却没重新构建（先跑 tools/build_workbench_go.sh）")
	}
}
