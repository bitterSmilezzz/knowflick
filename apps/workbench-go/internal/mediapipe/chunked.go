package mediapipe

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ChunkedTranscodeManifestVersion 是分片转码清单的格式版本。
const ChunkedTranscodeManifestVersion = 1

// TranscodeChunk 记录单个分片的转码状态；Done 为真且文件校验一致时断点续转直接跳过。
type TranscodeChunk struct {
	Index     int    `json:"index"`
	StartMs   int64  `json:"startMs"`
	EndMs     int64  `json:"endMs"`
	File      string `json:"file"`
	Done      bool   `json:"done"`
	SizeBytes int64  `json:"sizeBytes"`
	SHA256    string `json:"sha256"`
}

// ChunkedTranscodeManifest 是分片转码的持久化清单（manifest.json），每完成一片原子更新一次。
type ChunkedTranscodeManifest struct {
	Version   int              `json:"version"`
	TotalMs   int64            `json:"totalMs"`
	ChunkMs   int64            `json:"chunkMs"`
	OutputExt string           `json:"outputExt"`
	Chunks    []TranscodeChunk `json:"chunks"`
	Completed bool             `json:"completed"`
	UpdatedAt int64            `json:"updatedAt"`
}

const transcodeManifestName = "transcode-manifest.json"

// ChunkFFmpegArgs 构造单个时间片转码的 ffmpeg 参数（-ss/-t 按毫秒转秒，不经 shell）。
func ChunkFFmpegArgs(input string, chunk AudioChunk, output string, opts AudioEncodeOptions) ([]string, error) {
	input = strings.TrimSpace(input)
	output = strings.TrimSpace(output)
	if input == "" || output == "" {
		return nil, errors.New("分段转码需要输入与输出路径")
	}
	if chunk.EndMs <= chunk.StartMs || chunk.StartMs < 0 {
		return nil, errors.New("分段转码的时间范围无效")
	}
	opts, err := validateEncodeOptions(opts)
	if err != nil {
		return nil, err
	}
	codec, err := audioCodecFor(output)
	if err != nil {
		return nil, err
	}
	args := []string{
		"-nostdin", "-y", "-loglevel", "error",
		"-ss", formatSeconds(chunk.StartMs),
		"-t", formatSeconds(chunk.EndMs - chunk.StartMs),
		"-i", input,
		"-vn",
		"-ac", fmt.Sprintf("%d", opts.Channels),
		"-ar", fmt.Sprintf("%d", opts.SampleRate),
		"-c:a", codec,
		"-b:a", fmt.Sprintf("%dk", opts.BitrateKbps),
		output,
	}
	return args, nil
}

func formatSeconds(ms int64) string {
	return fmt.Sprintf("%.3f", float64(ms)/1000.0)
}

func normalizeOutputExt(ext string) (string, error) {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		ext = ".ogg"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	if _, err := audioCodecFor("chunk" + ext); err != nil {
		return "", err
	}
	return ext, nil
}

func manifestFilePath(outputDir string) string {
	return filepath.Join(outputDir, transcodeManifestName)
}

func fileSHA256(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

func writeManifestAtomic(outputDir string, manifest ChunkedTranscodeManifest) error {
	data, err := json.Marshal(manifest)
	if err != nil {
		return errors.New("分片转码清单序列化失败")
	}
	temp := filepath.Join(outputDir, "."+transcodeManifestName+".tmp")
	if err := os.WriteFile(temp, data, 0o644); err != nil {
		return errors.New("无法写入分片转码清单")
	}
	if err := os.Rename(temp, manifestFilePath(outputDir)); err != nil {
		_ = os.Remove(temp)
		return errors.New("无法更新分片转码清单")
	}
	return nil
}

// loadOrInitManifest 读取已有清单（断点续转）或按分段计划新建。
// 已有清单的分段参数与本次不一致时拒绝，避免把两种计划的分片拼在一起。
func loadOrInitManifest(outputDir string, plan AudioPlan, ext string) (ChunkedTranscodeManifest, error) {
	existing := ChunkedTranscodeManifest{}
	if data, err := os.ReadFile(manifestFilePath(outputDir)); err == nil {
		if err := json.Unmarshal(data, &existing); err != nil {
			return ChunkedTranscodeManifest{}, errors.New("分片转码清单损坏，无法续转")
		}
		if existing.Version != ChunkedTranscodeManifestVersion {
			return ChunkedTranscodeManifest{}, errors.New("分片转码清单版本不受支持")
		}
		if existing.TotalMs != plan.TotalMs || existing.ChunkMs != plan.ChunkMs || existing.OutputExt != ext {
			return ChunkedTranscodeManifest{}, errors.New("已有分片转码计划与本次参数不一致")
		}
		if len(existing.Chunks) != len(plan.Chunks) {
			return ChunkedTranscodeManifest{}, errors.New("已有分片转码清单与分段计划不一致")
		}
		for i, chunk := range existing.Chunks {
			expectedName := fmt.Sprintf("chunk-%04d%s", i, ext)
			if chunk.Index != i || chunk.StartMs != plan.Chunks[i].StartMs || chunk.EndMs != plan.Chunks[i].EndMs || chunk.File != expectedName {
				return ChunkedTranscodeManifest{}, errors.New("已有分片转码清单与分段计划不一致")
			}
		}
		return existing, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return ChunkedTranscodeManifest{}, errors.New("无法读取分片转码清单")
	}
	manifest := ChunkedTranscodeManifest{
		Version:   ChunkedTranscodeManifestVersion,
		TotalMs:   plan.TotalMs,
		ChunkMs:   plan.ChunkMs,
		OutputExt: ext,
		Chunks:    make([]TranscodeChunk, 0, len(plan.Chunks)),
	}
	for _, chunk := range plan.Chunks {
		manifest.Chunks = append(manifest.Chunks, TranscodeChunk{
			Index:   chunk.Index,
			StartMs: chunk.StartMs,
			EndMs:   chunk.EndMs,
			File:    fmt.Sprintf("chunk-%04d%s", chunk.Index, ext),
		})
	}
	return manifest, nil
}

// TranscodeAudioChunked 按时间片顺序调用 ffmpeg 转码，每完成一片就落盘清单，
// 失败/中断后再次调用只补做未完成或校验不一致的分片。
func TranscodeAudioChunked(ctx context.Context, input, outputDir string, totalMs, chunkMs int64, opts AudioEncodeOptions, outputExt string, now int64, runner ExecRunner) (ChunkedTranscodeManifest, error) {
	var manifest ChunkedTranscodeManifest
	input = strings.TrimSpace(input)
	outputDir = strings.TrimSpace(outputDir)
	if input == "" || outputDir == "" {
		return manifest, errors.New("分段转码需要输入与输出路径")
	}
	plan, err := PlanAudioChunks(totalMs, chunkMs)
	if err != nil {
		return manifest, err
	}
	ext, err := normalizeOutputExt(outputExt)
	if err != nil {
		return manifest, err
	}
	if _, err := validateEncodeOptions(opts); err != nil {
		return manifest, err
	}
	if runner == nil {
		runner = OSExecRunner()
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return manifest, errors.New("无法创建分片输出目录")
	}
	manifest, err = loadOrInitManifest(outputDir, plan, ext)
	if err != nil {
		return manifest, err
	}
	manifest.Completed = false
	manifest.UpdatedAt = now

	for i := range manifest.Chunks {
		if err := ctx.Err(); err != nil {
			manifest.UpdatedAt = now
			_ = writeManifestAtomic(outputDir, manifest)
			return manifest, err
		}
		item := &manifest.Chunks[i]
		outputPath := filepath.Join(outputDir, item.File)
		if item.Done {
			if sha, size, statErr := fileSHA256(outputPath); statErr == nil && size == item.SizeBytes && sha == item.SHA256 {
				continue
			}
			// 文件缺失或被改写：按未完成处理，重新转码这一片。
			item.Done = false
			item.SHA256 = ""
			item.SizeBytes = 0
		}
		chunk := AudioChunk{Index: item.Index, StartMs: item.StartMs, EndMs: item.EndMs}
		args, err := ChunkFFmpegArgs(input, chunk, outputPath, opts)
		if err != nil {
			return manifest, err
		}
		out, runErr := runner(ctx, "ffmpeg", args...)
		if runErr != nil {
			manifest.UpdatedAt = now
			_ = writeManifestAtomic(outputDir, manifest)
			if ctx.Err() != nil {
				return manifest, ctx.Err()
			}
			message := truncateRunes(strings.TrimSpace(string(out)), 300)
			if message != "" {
				return manifest, fmt.Errorf("音频分片 %d 转码失败：%s", item.Index, message)
			}
			return manifest, fmt.Errorf("音频分片 %d 转码失败", item.Index)
		}
		sha, size, err := fileSHA256(outputPath)
		if err != nil || size <= 0 {
			_ = os.Remove(outputPath)
			manifest.UpdatedAt = now
			_ = writeManifestAtomic(outputDir, manifest)
			return manifest, fmt.Errorf("音频分片 %d 没有生成有效输出", item.Index)
		}
		item.Done = true
		item.SHA256 = sha
		item.SizeBytes = size
		manifest.UpdatedAt = now
		if err := writeManifestAtomic(outputDir, manifest); err != nil {
			return manifest, err
		}
	}
	manifest.Completed = true
	manifest.UpdatedAt = now
	if err := writeManifestAtomic(outputDir, manifest); err != nil {
		return manifest, err
	}
	return manifest, nil
}

// LoadTranscodeManifest 读取已落盘的分片转码清单（供状态查询/续转判断）。
func LoadTranscodeManifest(outputDir string) (ChunkedTranscodeManifest, error) {
	data, err := os.ReadFile(manifestFilePath(outputDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ChunkedTranscodeManifest{}, errors.New("尚未开始分片转码")
		}
		return ChunkedTranscodeManifest{}, errors.New("无法读取分片转码清单")
	}
	var manifest ChunkedTranscodeManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return ChunkedTranscodeManifest{}, errors.New("分片转码清单损坏")
	}
	return manifest, nil
}

// CompletedCount 返回已完成的分片数量。
func (m ChunkedTranscodeManifest) CompletedCount() int {
	count := 0
	for _, chunk := range m.Chunks {
		if chunk.Done {
			count++
		}
	}
	return count
}
