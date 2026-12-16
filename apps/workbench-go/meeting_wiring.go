package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"knowflick.local/workbench-go/internal/asr"
	"knowflick.local/workbench-go/internal/creds"
	"knowflick.local/workbench-go/internal/dataroot"
	"knowflick.local/workbench-go/internal/httpx"
	"knowflick.local/workbench-go/internal/libfiles"
	"knowflick.local/workbench-go/internal/meeting"
)

// meetingTranscribeFunc 复用本地 whisper 模型做转写（与 AsrTranscribe 同一条本地路径）。
func meetingTranscribeFunc() meeting.TranscribeFunc {
	return func(ctx context.Context, audioPath, model string) (asr.Result, error) {
		if strings.TrimSpace(model) == "" {
			model = "small"
		}
		root := dataroot.Dir()
		status, err := asr.ModelStatus(root, model)
		if err != nil {
			return asr.Result{}, err
		}
		if !status.Installed {
			return asr.Result{}, fmt.Errorf("语音模型 %s 尚未下载，请先在设置里下载模型", model)
		}
		if info, statErr := os.Stat(audioPath); statErr != nil || info.IsDir() {
			return asr.Result{}, fmt.Errorf("音频文件不存在：%s", audioPath)
		}
		modelPath, err := asr.ModelPath(root, model)
		if err != nil {
			return asr.Result{}, err
		}
		wav, err := asr.ToWAV16kMono(ctx, audioPath)
		if err != nil {
			return asr.Result{}, err
		}
		if wav != audioPath {
			defer func() { _ = os.Remove(wav) }()
		}
		return asr.Transcribe(ctx, modelPath, wav, model)
	}
}

func completionEndpoint(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://api.deepseek.com"
	}
	if strings.HasSuffix(trimmed, "/chat/completions") {
		return trimmed
	}
	return trimmed + "/chat/completions"
}

func meetingChatBody(model, system, user string) (string, error) {
	if strings.TrimSpace(model) == "" {
		model = "deepseek-chat"
	}
	body := map[string]any{
		"model":       model,
		"temperature": 0.3,
		"max_tokens":  3200,
		"stream":      false,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return "", errors.New("会议纪要请求序列化失败")
	}
	return string(encoded), nil
}

// meetingCompleteFunc 读取库目录设置（baseURL/model）与独立凭据文件里的 API Key，调用用户配置的端点。
func meetingCompleteFunc(libraryDir string) meeting.CompleteFunc {
	return func(ctx context.Context, system, user string) (string, error) {
		baseURL := ""
		model := ""
		text, err := libfiles.ReadOptional(filepath.Join(libraryDir, "settings.json"))
		if err != nil {
			return "", err
		}
		if text != nil && strings.TrimSpace(*text) != "" {
			var settings struct {
				BaseURL string `json:"baseURL"`
				Model   string `json:"model"`
			}
			if json.Unmarshal([]byte(*text), &settings) == nil {
				baseURL = settings.BaseURL
				model = settings.Model
			}
		}
		apiKey, err := creds.Read(libraryDir, creds.APIKeyFile)
		if err != nil {
			return "", errors.New("读取 AI 接口密钥失败")
		}
		body, err := meetingChatBody(model, system, user)
		if err != nil {
			return "", err
		}
		return httpx.ChatComplete(ctx, completionEndpoint(baseURL), apiKey, body)
	}
}
