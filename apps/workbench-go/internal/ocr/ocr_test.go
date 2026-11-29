package ocr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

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

func TestEnginePathReportsMissingEngine(t *testing.T) {
	// 引擎目录不存在时，要么报「引擎不可用」，要么给出路径——不能返回空字符串。
	path, err := EnginePath(filepath.Join(t.TempDir(), "没有这个仓库"))
	if err == nil && path == "" {
		t.Fatal("empty engine path with no error")
	}
	if err != nil && !errors.Is(err, ErrEngineMissing) {
		t.Fatalf("unexpected error: %v", err)
	}
}

// 端到端：用系统 Vision 真实识别一张带文字的图片。
// 只在 macOS 上跑；其他平台按「引擎不可用」验证，不能假装成功。
func TestRecognizeWithRealEngine(t *testing.T) {
	if runtime.GOOS != "darwin" {
		if _, err := EnginePath(t.TempDir()); err == nil {
			t.Fatal("non-darwin should report engine missing")
		}
		return
	}
	image := os.Getenv("KF_OCR_TEST_IMAGE")
	if image == "" {
		t.Skip("设置 KF_OCR_TEST_IMAGE 指向一张带文字的图片后运行真机识别")
	}
	// 测试的工作目录是 internal/ocr，仓库根要向上四层（apps/workbench-go 之外）。
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Recognize(context.Background(), root, image)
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
