package main

import (
	"context"

	"knowflick.local/workbench-go/internal/httpx"
)

// DiscoverLocalAi 探测本机常见回环 AI 网关，不读取任何外部密钥或配置。
func (s *PreviewService) DiscoverLocalAi(ctx context.Context) ([]httpx.LocalAiService, error) {
	return httpx.DiscoverLocalAi(ctx), nil
}

// ListProviderModels 拉取指定 AI 供应商的可用模型列表（OpenAI 兼容 / Anthropic / Ollama）。
func (s *PreviewService) ListProviderModels(ctx context.Context, baseURL, apiKey string) (httpx.ProviderModelsResult, error) {
	return httpx.ListProviderModels(ctx, baseURL, apiKey)
}
