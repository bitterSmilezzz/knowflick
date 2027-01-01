package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
)

const (
	localProbeTimeout   = 1200 * time.Millisecond
	providerListTimeout = 8 * time.Second
	maxProbeBodyBytes   = 2 * 1024 * 1024
	maxLocalModelIDs    = 500
)

// ProviderModelsResult 描述从某个 OpenAI 兼容 / Anthropic / Ollama 服务拉取到的模型列表。
type ProviderModelsResult struct {
	Models     []string `json:"models"`
	FreeModels []string `json:"freeModels"`
	Endpoint   string   `json:"endpoint"`
}

// LocalAiService 描述本机回环地址上探测到的 OpenAI 兼容 AI 服务。
// 只做无鉴权 HTTP 回环探测，不读取任何外部软件配置或密钥文件。
type LocalAiService struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	BaseURL      string   `json:"baseURL"`
	DefaultModel string   `json:"defaultModel"`
	Models       []string `json:"models"`
	FreeModels   []string `json:"freeModels"`
	RequiresKey  bool     `json:"requiresKey"`
}

type localAiTarget struct {
	id         string
	name       string
	baseURL    string
	probeURLs  []string
	ollamaTags bool
}

var defaultLocalAiTargets = []localAiTarget{
	{
		id:        "magpie",
		name:      "magpie 本机网关",
		baseURL:   "http://127.0.0.1:3425/v1",
		probeURLs: []string{"http://127.0.0.1:3425/v1/models"},
	},
	{
		id:         "ollama",
		name:       "本地 Ollama",
		baseURL:    "http://127.0.0.1:11434/v1",
		probeURLs:  []string{"http://127.0.0.1:11434/api/tags", "http://127.0.0.1:11434/v1/models"},
		ollamaTags: true,
	},
	{
		id:        "lmstudio",
		name:      "LM Studio",
		baseURL:   "http://127.0.0.1:1234/v1",
		probeURLs: []string{"http://127.0.0.1:1234/v1/models"},
	},
	{
		id:        "llamacpp",
		name:      "llama.cpp",
		baseURL:   "http://127.0.0.1:8080/v1",
		probeURLs: []string{"http://127.0.0.1:8080/v1/models"},
	},
}

// DiscoverLocalAi 并行探测本机常见 OpenAI 兼容网关，按优先级返回可用服务列表。
func DiscoverLocalAi(ctx context.Context) []LocalAiService {
	return discoverLocalAiTargets(ctx, defaultLocalAiTargets)
}

func discoverLocalAiTargets(ctx context.Context, targets []localAiTarget) []LocalAiService {
	results := make([]*LocalAiService, len(targets))
	var wg sync.WaitGroup
	for idx, target := range targets {
		wg.Add(1)
		go func(i int, cfg localAiTarget) {
			defer wg.Done()
			if found, ok := probeLocalAiTarget(ctx, cfg); ok {
				results[i] = &found
			}
		}(idx, target)
	}
	wg.Wait()
	out := make([]LocalAiService, 0, len(targets))
	for _, item := range results {
		if item != nil {
			out = append(out, *item)
		}
	}
	return out
}

func probeLocalAiTarget(ctx context.Context, cfg localAiTarget) (LocalAiService, bool) {
	for _, probeURL := range cfg.probeURLs {
		target, err := ValidateURL(probeURL)
		if err != nil || !isLoopbackHost(target.Hostname()) {
			continue
		}
		probeCtx, cancel := context.WithTimeout(ctx, localProbeTimeout)
		req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, target.String(), nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := NewClient(target, localProbeTimeout).Do(req)
		if err != nil {
			cancel()
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxProbeBodyBytes))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			continue
		}
		models, freeModels, ok := parseLocalModels(raw, cfg.ollamaTags && strings.HasSuffix(probeURL, "/api/tags"))
		if !ok {
			continue
		}
		defaultModel := ""
		if len(freeModels) > 0 {
			defaultModel = freeModels[0]
		} else if len(models) > 0 {
			defaultModel = models[0]
		}
		return LocalAiService{
			ID:           cfg.id,
			Name:         cfg.name,
			BaseURL:      cfg.baseURL,
			DefaultModel: defaultModel,
			Models:       models,
			FreeModels:   freeModels,
			RequiresKey:  false,
		}, true
	}
	return LocalAiService{}, false
}

func parseLocalModels(raw []byte, isOllamaTags bool) ([]string, []string, bool) {
	seen := map[string]struct{}{}
	models := make([]string, 0)
	freeModels := make([]string, 0)
	add := func(id string, isFree bool) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, exists := seen[id]; exists {
			return
		}
		seen[id] = struct{}{}
		if isFree && len(freeModels) < maxLocalModelIDs {
			freeModels = append(freeModels, id)
		}
		if len(models) < maxLocalModelIDs {
			models = append(models, id)
		}
	}
	if isOllamaTags {
		var payload struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if json.Unmarshal(raw, &payload) != nil || payload.Models == nil {
			return nil, nil, false
		}
		for _, item := range payload.Models {
			add(item.Name, false)
		}
		return models, freeModels, true
	}
	var payload struct {
		Data []struct {
			ID   string `json:"id"`
			Free bool   `json:"free"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &payload) != nil || payload.Data == nil {
		return nil, nil, false
	}
	for _, item := range payload.Data {
		add(item.ID, item.Free)
	}
	// 若免费模型排在上限之外，也补进展示列表首位，保证 defaultModel 在可选列表里。
	if len(freeModels) > 0 {
		found := false
		for _, id := range models {
			if id == freeModels[0] {
				found = true
				break
			}
		}
		if !found {
			models = append([]string{freeModels[0]}, models...)
			if len(models) > maxLocalModelIDs {
				models = models[:maxLocalModelIDs]
			}
		}
	}
	return models, freeModels, true
}

func candidateModelURLs(baseURL string) ([]string, error) {
	parsed, err := ValidateURL(baseURL)
	if err != nil {
		return nil, err
	}
	p := strings.TrimRight(parsed.Path, "/")
	p = strings.TrimSuffix(p, "/chat/completions")
	p = strings.TrimSuffix(p, "/messages")
	p = strings.TrimSuffix(p, "/models")
	p = strings.TrimSuffix(p, "/api/tags")

	build := func(path, rawQuery string) string {
		u := *parsed
		u.Path = path
		u.RawQuery = rawQuery
		u.Fragment = ""
		return u.String()
	}

	if parsed.Port() == "11434" {
		return []string{build(p+"/api/tags", ""), build(p+"/v1/models", "")}, nil
	}
	if strings.Contains(parsed.Hostname(), "anthropic.com") {
		basePath := p
		if basePath == "" {
			basePath = "/v1"
		}
		return []string{build(basePath+"/models", "limit=1000")}, nil
	}
	if p == "" {
		return []string{build("/v1/models", ""), build("/models", "")}, nil
	}
	return []string{build(p+"/models", "")}, nil
}

// ListProviderModels 拉取任意 OpenAI 兼容 / Anthropic / Ollama 供应商的模型列表。
// 严格沿用 ValidateURL（仅 https 或本机回环 http）与 RedactSecrets 错误脱敏。
func ListProviderModels(ctx context.Context, baseURL, apiKey string) (ProviderModelsResult, error) {
	candidates, err := candidateModelURLs(baseURL)
	if err != nil {
		return ProviderModelsResult{}, err
	}
	key := strings.TrimSpace(apiKey)
	var lastErr error
	for _, endpoint := range candidates {
		target, err := ValidateURL(endpoint)
		if err != nil {
			lastErr = err
			continue
		}
		reqCtx, cancel := context.WithTimeout(ctx, providerListTimeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target.String(), nil)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", userAgent)
		for name, value := range chatAuthHeaders(endpoint, key) {
			req.Header.Set(name, value)
		}
		resp, err := NewClient(target, providerListTimeout).Do(req)
		if err != nil {
			cancel()
			lastErr = errtext.Wrap("获取模型列表失败", err)
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxProbeBodyBytes))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = errtext.Wrap("读取模型列表失败", readErr)
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return ProviderModelsResult{}, fmt.Errorf("密钥无效或无权限（HTTP %d）", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("服务返回 HTTP %d：%s", resp.StatusCode, RedactSecrets(strings.TrimSpace(truncateRunes(string(raw), 160))))
			continue
		}
		isOllama := strings.HasSuffix(target.Path, "/api/tags")
		models, freeModels, ok := parseLocalModels(raw, isOllama)
		if !ok {
			lastErr = errors.New("无法解析服务返回的模型列表")
			continue
		}
		return ProviderModelsResult{
			Models:     models,
			FreeModels: freeModels,
			Endpoint:   target.String(),
		}, nil
	}
	if lastErr != nil {
		return ProviderModelsResult{}, lastErr
	}
	return ProviderModelsResult{}, errors.New("未能获取模型列表")
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
