package ocr

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

// 内嵌脚本必须真的嵌进来。
//
// 这条守的是一个**静默**缺陷：加 pdf_page.swift 时写成
// `//go:embed ocr_vision.swift` 紧跟 `var _ string`，嵌入内容给了空白标识符，
// 实际执行的 visionScript 是空字符串——Go 一直在跑空脚本，于是「引擎可用但识别不到字」，
// 而命令行用同一份脚本却能识别，排查了半天。空嵌入不会编译失败，只会静默失效。
func TestEmbeddedScriptsAreNotEmpty(t *testing.T) {
	for _, script := range []struct {
		name string
		body string
	}{
		{"ocr_vision.swift", visionScript},
		{"pdf_page.swift", pageScript},
	} {
		if len(script.body) == 0 {
			t.Fatalf("%s 的内嵌内容为空：//go:embed 绑到了空白标识符或被漏掉", script.name)
		}
		if !strings.Contains(script.body, "import Foundation") {
			t.Fatalf("%s 的内嵌内容不像脚本开头：%q", script.name, script.body[:min(40, len(script.body))])
		}
	}
}

func TestParseLinesKeepsConfidenceAndText(t *testing.T) {
	raw := "1\t0.500\tKnowFlick OCR\n1\t0.300\t预算 1,240 万\n"
	lines, err := ParseLines(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[1].Text != "预算 1,240 万" || lines[1].Confidence != 0.3 || lines[1].Page != 1 {
		t.Fatalf("lines: %+v", lines)
	}
}

func TestParseLinesSkipsEmptyRows(t *testing.T) {
	lines, err := ParseLines("\n1\t0.9\t有字\n\n")
	if err != nil || len(lines) != 1 {
		t.Fatalf("lines: %+v err: %v", lines, err)
	}
}

// 契约漂了要报出来，不能当作「没识别到文字」静默放过。
func TestParseLinesRejectsMalformedRows(t *testing.T) {
	if _, err := ParseLines("只有文字没有字段\n"); err == nil || !strings.Contains(err.Error(), "行格式无效") {
		t.Fatalf("missing-field row should fail, got %v", err)
	}
	if _, err := ParseLines("0\t0.9\t页码为零\n"); err == nil || !strings.Contains(err.Error(), "页码无效") {
		t.Fatalf("page zero should fail, got %v", err)
	}
	if _, err := ParseLines("1\t1.5\t置信度越界\n"); err == nil || !strings.Contains(err.Error(), "置信度无效") {
		t.Fatalf("confidence out of range should fail, got %v", err)
	}
}

func TestRecognizeReportsMissingEngine(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := Recognize(t.Context(), "unused.png"); !errors.Is(err, ErrEngineMissing) {
		t.Fatalf("缺少 Swift 时应返回引擎不可用：%v", err)
	}
}

// 端到端：用系统 Vision 真实识别一张带文字的图片。
// 只在 macOS 上跑；其他平台按「引擎不可用」验证，不能假装成功。
func TestRecognizeWithRealEngine(t *testing.T) {
	if runtime.GOOS != "darwin" {
		if _, err := Recognize(t.Context(), "unused.png"); !errors.Is(err, ErrEngineMissing) {
			t.Fatalf("无法在该系统使用 Vision：%v", err)
		}
		return
	}
	image := os.Getenv("KF_OCR_TEST_IMAGE")
	if image == "" {
		t.Skip("设置 KF_OCR_TEST_IMAGE 指向一张带文字的图片后运行真机识别")
	}
	result, err := Recognize(context.Background(), image)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Lines) == 0 || strings.TrimSpace(result.Text) == "" {
		t.Fatalf("no text: %+v", result)
	}
	for _, line := range result.Lines {
		if line.Page < 1 || line.Confidence <= 0 || line.Confidence > 1 {
			t.Fatalf("bad line: %+v", line)
		}
	}
}
