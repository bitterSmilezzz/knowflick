package main

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/libfiles"
	"knowflick.local/workbench-go/internal/library"
)

// 识别总开关（P1-1.6）的判定在服务层：开关存在库目录的 settings.json，
// 库层连这个文件的存在都不知道。这里覆盖三种取值与三种执行入口。
func TestOCRSwitchReadsPluginSettings(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name     string
		settings string // 空串表示不写文件
		want     bool
	}{
		{"没有设置文件按默认开启", "", true},
		{"设置文件为空按默认开启", "   \n", true},
		{"没有 plugins 节按默认开启", `{"paperTheme":"paper"}`, true},
		{"有 plugins 但没有这个模块按默认开启", `{"plugins":{"unrelated":{"enabled":false}}}`, true},
		{"模块条目没有 enabled 时视为关闭", `{"plugins":{"official-image-ocr":{"preferences":{"keep":1}}}}`, false},
		{"显式关闭才是关闭", `{"plugins":{"official-image-ocr":{"enabled":false}}}`, false},
		{"显式开启是开启", `{"plugins":{"official-image-ocr":{"enabled":true}}}`, true},
		{"设置文件坏了按默认开启（与前端回落口径一致）", "{\"plugins\":", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, "settings.json")
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if tc.settings != "" {
				if err := os.WriteFile(path, []byte(tc.settings), 0600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := ocrEnabledIn(dir)
			if err != nil || got != tc.want {
				t.Fatalf("ocrEnabledIn = %v, %v；期望 %v", got, err, tc.want)
			}
		})
	}
}

func TestOCRSwitchBlocksEnqueueAndRun(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	service, dir := openFixtureLibrary(t)
	ctx := t.Context()
	writable, err := service.EnableEditing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	generation := writable.Generation
	file := filepath.Join(t.TempDir(), "ocr.png")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	// 关闭：入队与执行都必须被拒绝，且错误要说清关在哪、去哪开。
	if err := libfiles.SaveSettings(dir, `{"plugins":{"official-image-ocr":{"enabled":false}}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.EnqueueOCR(ctx, generation, "material", "material-active", "media/image/material.png", 1); err == nil || !strings.Contains(err.Error(), "识别模块已关闭") {
		t.Fatalf("关闭后入队应被拒绝：%v", err)
	}
	if _, err := service.RunOCR(ctx, generation); err == nil || !strings.Contains(err.Error(), "识别模块已关闭") {
		t.Fatalf("关闭后执行应被拒绝：%v", err)
	}

	// 开启后同一条路径立刻可用：开关是每次调用重读，不需要重开库。
	if err := libfiles.SaveSettings(dir, `{"plugins":{"official-image-ocr":{"enabled":true}}}`); err != nil {
		t.Fatal(err)
	}
	id, err := service.importImages(ctx, generation, []string{file})
	if err != nil || len(id.ImportedIDs) != 1 {
		t.Fatalf("导入图片：%+v, %v", id, err)
	}
	material, err := service.current.GetMaterial(ctx, id.ImportedIDs[0])
	if err != nil || material == nil || material.MediaPath == nil {
		t.Fatalf("读回素材：%+v, %v", material, err)
	}
	if ok, err := service.EnqueueOCR(ctx, generation, "material", id.ImportedIDs[0], *material.MediaPath, 1); err != nil || !ok {
		t.Fatalf("开启后入队：%v, %v", ok, err)
	}
	// 引擎缺失导致的失败是如实记录，不是拒绝执行——两者要能区分。
	counts, err := service.RunOCR(ctx, generation)
	if err != nil || counts.Failed != 1 || counts.Done != 0 {
		t.Fatalf("开启后执行：%+v, %v", counts, err)
	}
}

func TestOCRSwitchFallsBackToFullTextSearch(t *testing.T) {
	service, dir := openFixtureLibrary(t)
	ctx := t.Context()
	writable, err := service.EnableEditing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	gen := writable.Generation
	const attachment = "media/image/material.png"
	if queued, err := service.EnqueueOCR(ctx, gen, "material", "material-active", attachment, 1); err != nil || !queued {
		t.Fatalf("入队：%v, %v", queued, err)
	}
	if saved, err := service.SaveOCRCorrection(ctx, gen, "material", "material-active", attachment, 1, "预算口径"); err != nil || !saved {
		t.Fatalf("保存纠错：%v, %v", saved, err)
	}
	document, err := service.current.ImportDocumentWithSegments(ctx, dir, "预算.pdf", "预算说明", "预算正文",
		`[{"kind":"page","index":1,"text":"本季度预算口径已核定"}]`, []byte("%PDF-1.7"), 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, settings string
		want           int
	}{
		{"默认开启", "{}", 2},
		{"关闭", `{"plugins":{"official-image-ocr":{"enabled":false}}}`, 1},
		{"再次开启", `{"plugins":{"official-image-ocr":{"enabled":true}}}`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := service.SaveSettings(ctx, gen, tc.settings); err != nil {
				t.Fatal(err)
			}
			hits, err := service.SearchAttachmentTexts(ctx, gen, "预算口径", library.AttachmentHitLimit)
			if err != nil || len(hits) != tc.want || hits[0].MaterialID != document.ID {
				t.Fatalf("全文与 OCR 命中：%+v, %v", hits, err)
			}
			if tc.want == 2 && hits[1].MaterialID != "material-active" {
				t.Fatalf("没有找到 OCR 纠错：%+v", hits)
			}
			if tc.want == 1 {
				if _, err := service.RunOCR(ctx, gen); err != errOCRDisabled {
					t.Fatalf("关闭后不能执行排队项：%v", err)
				}
				rows, err := service.OCRStatus(ctx, gen, "material", "material-active")
				if err != nil || len(rows) != 1 || rows[0].Status != "queued" || rows[0].CorrectedText != "预算口径" {
					t.Fatalf("关闭后队列和纠错应保留：%+v, %v", rows, err)
				}
			}
		})
	}
	t.Run("设置不可读时仍可全文检索", func(t *testing.T) {
		settingsPath := filepath.Join(dir, "settings.json")
		if err := os.Remove(settingsPath); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(settingsPath, 0700); err != nil {
			t.Fatal(err)
		}
		hits, err := service.SearchAttachmentTexts(ctx, gen, "预算口径", library.AttachmentHitLimit)
		if err != nil || len(hits) != 1 || hits[0].MaterialID != document.ID {
			t.Fatalf("普通附件命中：%+v, %v", hits, err)
		}
		if _, err := service.RunOCR(ctx, gen); err == nil || !strings.Contains(err.Error(), "无法读取识别模块开关") {
			t.Fatalf("执行需报告读取错误：%v", err)
		}
	})
}

func TestOCRServiceRecognizesWithBundledVision(t *testing.T) {
	file := os.Getenv("KF_OCR_TEST_IMAGE")
	if runtime.GOOS != "darwin" || file == "" {
		t.Skip("在 macOS 设置 KF_OCR_TEST_IMAGE 后验证内置 Vision")
	}
	service, _ := openFixtureLibrary(t)
	ctx := t.Context()
	writable, err := service.EnableEditing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	gen := writable.Generation
	result, err := service.importImages(ctx, gen, []string{file})
	if err != nil || len(result.ImportedIDs) != 1 {
		t.Fatalf("导入图片：%+v, %v", result, err)
	}
	id := result.ImportedIDs[0]
	material, err := service.current.GetMaterial(ctx, id)
	if err != nil || material == nil || material.MediaPath == nil {
		t.Fatalf("读取图片素材：%+v, %v", material, err)
	}
	if queued, err := service.EnqueueOCR(ctx, gen, "material", id, *material.MediaPath, 1); err != nil || !queued {
		t.Fatalf("入队：%v, %v", queued, err)
	}
	counts, runErr := service.RunOCR(ctx, gen)
	rows, statusErr := service.OCRStatus(ctx, gen, "material", id)
	if runErr != nil || counts.Done != 1 || counts.Failed != 0 || statusErr != nil || len(rows) != 1 || rows[0].Status != "done" || rows[0].Text == "" {
		t.Fatalf("桌面服务识别：%+v, %v；状态：%+v, %v", counts, runErr, rows, statusErr)
	}
}

// 补识别的「停止」要真正落库：只停前端循环的话，排队行仍是 queued，重开界面会接着跑。
func TestOCRServiceCancelAllStopsQueue(t *testing.T) {
	service, _ := openFixtureLibrary(t)
	ctx := t.Context()
	writable, err := service.EnableEditing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	gen := writable.Generation
	if counts, err := service.EnqueueOCRBackfill(ctx, gen, 5, ""); err != nil {
		t.Fatalf("补识别：%+v, %v", counts, err)
	}
	rows, err := service.OCRStatus(ctx, gen, "material", "material-active")
	if err != nil || len(rows) != 1 || rows[0].Status != "queued" {
		t.Fatalf("前置队列：%+v, %v", rows, err)
	}
	count, err := service.CancelOCRAll(ctx, gen)
	if err != nil || count != 1 {
		t.Fatalf("库级取消：%d, %v", count, err)
	}
	rows, err = service.OCRStatus(ctx, gen, "material", "material-active")
	if err != nil || len(rows) != 1 || rows[0].Status != "cancelled" {
		t.Fatalf("取消应落库：%+v, %v", rows, err)
	}
	// 关闭模块后仍允许取消（取消是「停下来」，与开不开识别无关）。
	if err := service.SaveSettings(ctx, gen, `{"plugins":{"official-image-ocr":{"enabled":false}}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CancelOCRAll(ctx, gen); err != nil {
		t.Fatalf("关闭后仍应可取消：%v", err)
	}
}

func TestOCRServiceCancelsRunningProcess(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Vision 进程只在 macOS 启动")
	}
	service, _ := openFixtureLibrary(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	writable, err := service.EnableEditing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	gen := writable.Generation
	fixtureDir := t.TempDir()
	started := filepath.Join(fixtureDir, "started")
	t.Setenv("PATH", fixtureDir)
	t.Setenv("KF_OCR_TEST_STARTED", started)
	const engine = "#!/bin/sh\n: > \"$KF_OCR_TEST_STARTED\"\nexec /bin/sleep 60\n"
	if err := os.WriteFile(filepath.Join(fixtureDir, "swift"), []byte(engine), 0700); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(fixtureDir, "cancel.png")
	if err := os.WriteFile(image, []byte("测试图片字节"), 0600); err != nil {
		t.Fatal(err)
	}
	imported, err := service.importImages(ctx, gen, []string{image})
	if err != nil || len(imported.ImportedIDs) != 1 {
		t.Fatalf("导入图片：%+v, %v", imported, err)
	}
	id := imported.ImportedIDs[0]
	material, err := service.current.GetMaterial(ctx, id)
	if err != nil || material == nil || material.MediaPath == nil {
		t.Fatalf("读取图片：%+v, %v", material, err)
	}
	if queued, err := service.EnqueueOCR(ctx, gen, "material", id, *material.MediaPath, 1); err != nil || !queued {
		t.Fatalf("入队：%v, %v", queued, err)
	}
	type outcome struct {
		counts library.OCRRunCounts
		err    error
	}
	result := make(chan outcome, 1)
	go func() {
		counts, err := service.RunOCR(ctx, gen)
		result <- outcome{counts, err}
	}()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("测试识别进程未启动")
		case early := <-result:
			t.Fatalf("测试识别进程意外退出：%+v", early)
		case <-ticker.C:
		}
	}
	rows, err := service.OCRStatus(ctx, gen, "material", id)
	if err != nil || len(rows) != 1 || rows[0].Status != "running" {
		t.Fatalf("运行中应能读取状态：%+v, %v", rows, err)
	}
	if count, err := service.CancelOCR(ctx, gen, "material", id); err != nil || count != 1 {
		t.Fatalf("取消正在执行的页：%d, %v", count, err)
	}
	select {
	case got := <-result:
		if got.err != nil || got.counts != (library.OCRRunCounts{}) {
			t.Fatalf("取消后不应写入完成或失败结果：%+v", got)
		}
	case <-ctx.Done():
		t.Fatal("取消未能终止识别进程")
	}
	rows, err = service.OCRStatus(ctx, gen, "material", id)
	if err != nil || len(rows) != 1 || rows[0].Status != "cancelled" || rows[0].Text != "" {
		t.Fatalf("进程退出后保留取消状态：%+v, %v", rows, err)
	}
}
