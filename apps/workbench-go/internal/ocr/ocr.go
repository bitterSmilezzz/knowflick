// Package ocr 调本机 OCR 引擎（外部进程），把识别结果整理成可入库的逐行文本。
//
// 与 internal/asr 同一套纪律：Go 不链接平台框架，只在需要时起一个子进程，
// 用 ctx 控制超时，失败时给中文原因与下一步。**不内置、也不调用任何云端 OCR。**
//
// 引擎用脚本而不是编译好的二进制，是因为它依赖系统的文字识别框架：
// 内嵌的 ocr_vision.swift 由本机 Swift 执行。Windows / Linux 上没有这个引擎，
// 调用方必须按「引擎不可用」处理（failed + 可重试），不能静默跳过。
package ocr

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
)

// DefaultTimeout 是一次识别的上限。Vision 的 accurate 模式单图通常几秒内，
// 给足余量但不允许无限挂起——挂住的是用户正在用的界面。
const DefaultTimeout = 90 * time.Second

// Line 是引擎输出的一行：页码、置信度与文字。
type Line struct {
	Page       int
	Confidence float64
	Text       string
}

// Result 是一次识别的结果。
type Result struct {
	Lines     []Line
	Text      string
	ElapsedMS int64
}

// ErrEngineMissing 表示本机没有可用的识别引擎。
var ErrEngineMissing = errors.New("本机没有可用的文字识别引擎：macOS 使用系统 Vision（需装有 swift），其他平台暂未接入")

//go:embed ocr_vision.swift
var visionScript string

//go:embed pdf_page.swift
var pageScript string

//go:embed pdf_info.swift
var infoScript string

// ParseLines 解析引擎的行协议：`page<TAB>confidence<TAB>text`。
//
// 为什么单独抽出来：这是进程之间的契约，解析错了会让「识别成功但没有文字」
// 这种故障静默发生。跳过空行，但不静默丢掉格式错误的行——那说明引擎与
// 调用方的契约漂了，要报出来而不是当作没识别到。
func ParseLines(raw string) ([]Line, error) {
	lines := make([]Line, 0)
	for _, row := range strings.Split(raw, "\n") {
		if strings.TrimSpace(row) == "" {
			continue
		}
		parts := strings.SplitN(row, "\t", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("识别引擎输出的行格式无效（应为 页码、置信度、文字三段）：%q", row)
		}
		page, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || page < 1 {
			return nil, fmt.Errorf("识别引擎输出的页码无效：%q", parts[0])
		}
		confidence, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || confidence < 0 || confidence > 1 {
			return nil, fmt.Errorf("识别引擎输出的置信度无效：%q", parts[1])
		}
		text := strings.TrimSpace(parts[2])
		if text == "" {
			continue
		}
		lines = append(lines, Line{Page: page, Confidence: confidence, Text: text})
	}
	return lines, nil
}

// RenderPDFPage 把 PDF 的第 page 页渲染成 PNG 写到 output。
//
// 为什么先渲染再识别：仓库的 PDF 解析器按 latin1 解压内容流，中文 PDF 只能抽到
// 英文片段；按它猜页号会给出错误出处。渲染成图后页码由 PDFKit 直接给出，不用猜。
func RenderPDFPage(ctx context.Context, pdfPath string, page int, output string) error {
	if runtime.GOOS != "darwin" {
		return ErrEngineMissing
	}
	swift, err := exec.LookPath("swift")
	if err != nil {
		return ErrEngineMissing
	}
	timed, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	cmd := exec.CommandContext(timed, swift, "-", pdfPath, strconv.Itoa(page), output)
	cmd.Stdin = strings.NewReader(pageScript)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(timed.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("渲染 PDF 页面超时（超过 %d 秒），可以重试或只识别单页", int(DefaultTimeout.Seconds()))
		}
		if reason := strings.TrimSpace(stderr.String()); reason != "" {
			return errors.New(reason)
		}
		return errtext.Wrap("无法渲染 PDF 页面", err)
	}
	return nil
}

// PDFPageCount 读一份 PDF 的页数。批量补识别要靠它决定逐页入队到第几页。
//
// 不按「/Count 字段」猜：加密或线性化 PDF 的页树写法各异，PDFKit 是权威。
func PDFPageCount(ctx context.Context, pdfPath string) (int, error) {
	if runtime.GOOS != "darwin" {
		return 0, ErrEngineMissing
	}
	swift, err := exec.LookPath("swift")
	if err != nil {
		return 0, ErrEngineMissing
	}
	timed, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	cmd := exec.CommandContext(timed, swift, "-", pdfPath)
	cmd.Stdin = strings.NewReader(infoScript)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(timed.Err(), context.DeadlineExceeded) {
			return 0, fmt.Errorf("读取 PDF 页数超时（超过 %d 秒），可以重试", int(DefaultTimeout.Seconds()))
		}
		if reason := strings.TrimSpace(stderr.String()); reason != "" {
			return 0, errors.New(reason)
		}
		return 0, errtext.Wrap("无法读取 PDF 页数", err)
	}
	pages, err := strconv.Atoi(strings.TrimSpace(stdout.String()))
	if err != nil || pages < 1 {
		return 0, errors.New("PDF 页数无效，可能是空白文件或已损坏")
	}
	return pages, nil
}

// Recognize 用随宿主分发的脚本识别一张图片。
func Recognize(ctx context.Context, imagePath string) (Result, error) {
	if runtime.GOOS != "darwin" {
		return Result{}, ErrEngineMissing
	}
	swift, err := exec.LookPath("swift")
	if err != nil {
		return Result{}, ErrEngineMissing
	}
	timed, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	cmd := exec.CommandContext(timed, swift, "-", imagePath)
	cmd.Stdin = strings.NewReader(visionScript)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	start := time.Now()
	if err := cmd.Run(); err != nil {
		if errors.Is(timed.Err(), context.DeadlineExceeded) {
			return Result{}, fmt.Errorf("识别超时（超过 %d 秒），可以重试或只识别单页", int(DefaultTimeout.Seconds()))
		}
		reason := strings.TrimSpace(stderr.String())
		if reason == "" {
			return Result{}, errtext.Wrap("文字识别失败", err)
		}
		return Result{}, errors.New(reason)
	}
	lines, err := ParseLines(stdout.String())
	if err != nil {
		return Result{}, err
	}
	if len(lines) == 0 {
		return Result{}, errors.New("这张图片里没有识别到文字（可能不是文字图片）")
	}
	texts := make([]string, 0, len(lines))
	for _, line := range lines {
		texts = append(texts, line.Text)
	}
	return Result{Lines: lines, Text: strings.Join(texts, "\n"), ElapsedMS: time.Since(start).Milliseconds()}, nil
}
