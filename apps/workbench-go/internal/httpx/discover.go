package httpx

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	localProbeTimeout = 1200 * time.Millisecond
	maxProbeBodyBytes = 512 * 1024
	maxLocalModelIDs  = 24
)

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
	// 若免费模型排在 24 条之外，也补进展示列表首位，保证 defaultModel 在可选列表里。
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
