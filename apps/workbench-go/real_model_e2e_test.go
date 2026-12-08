package main

// 真实模型端点的端到端验收（E2 的一部分）。
//
// 走的是**项目自己的路径**：`PreviewService.CompleteChat` → `httpx.ChatComplete`，
// 请求体用前端 `domain/aiChat.ts` 的同一套形状（3200 token 预算、同一系统提示与提示词），
// 返回文本再按 `cardsFromModelText` 的判据（JSON 数组、`details` 至少 80 字）核对。
//
// 为什么不在测试里手拼一个「像真实请求」的 body：那样验的是我们对手册的理解，
// 不是这条链路的真实行为——温度、max_tokens、系统提示都会影响能不能出卡。
//
// 用法：tools/verify_model_endpoint_e2e.py（从本机回环端点取模型列表，逐个试到成功）。
// 注：这里原先写的是 .sh，实际文件名是 .py——注释写错导致接手的人照着找不到工具
// （由 tools/check_comment_tool_refs.py 逮到）。
//
// **不覆盖**：直连商用端点的配额、限流与退避（本机走的是回环中转，看不到这些）；模型质量评估（那要人读）。

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

const acceptanceTransformSystem = "你是一位博学敏锐的知识架构师。你的任务是将用户提供的非结构化笔记、长文或书摘，提炼提纯为 1 到 5 张结构精炼、具有深刻洞察力的 KnowFlick 知识卡片，必须且仅输出标准 JSON 数组。"

// 与 apps/workbench/src/domain/ingest.ts 的 transformPrompt 同口径（短文本分支）。
const acceptanceTransformPrompt = "你是一位知识提炼专家。请将用户提供的以下笔记或文章内容，深度解构并提炼为 1 到 5 张高品质的「KnowFlick 知识闪卡」。\n" +
	"【提炼设计准则】\n" +
	"1. 必须提炼为符合以下 JSON 结构的卡片数组，仅输出 JSON，不要任何多余解释；\n" +
	"2. category: 精准学科分类；\n" +
	"3. headline: 一句话核心命题标题，不超过 30 字；\n" +
	"4. summary: 卡片正面摘要，不超过 60 字；\n" +
	"5. details: 卡片深度机理解剖（200-500 字）；\n" +
	"6. searchKeywords: 2-3 个核心学术关键词；\n" +
	"7. sources: 1-2 个推荐参考权威来源。\n\n" +
	"【笔记原文】\n%s"

const acceptanceNote = "光合作用把光能转成化学能：光反应在类囊体膜上把水裂解，产生 ATP 与 NADPH；" +
	"暗反应在基质里用这两样把二氧化碳固定成糖。C4 植物还会先在叶肉细胞里固定一次 CO2，" +
	"再送到维管束鞘细胞里释放，等于把漏出去的碳又抓回来一遍。"

// acceptanceCard 只保留验收要判的字段，避免把前端类型复制一份到后端测试里。
type acceptanceCard struct {
	Headline string `json:"headline"`
	Details  string `json:"details"`
}

func TestRealModelEndpointEndToEnd(t *testing.T) {
	endpoint := os.Getenv("KF_MODEL_E2E_ENDPOINT")
	model := os.Getenv("KF_MODEL_E2E_MODEL")
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") || model == "" {
		t.Skip("需要 tools/verify_model_endpoint_e2e.py 提供的本机回环端点与模型名")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Second)
	defer cancel()

	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := library.Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	service := &PreviewService{current: lib, path: path, writable: true, generation: 1}

	chatBody := func(messages []map[string]string, maxTokens int) string {
		payload, err := json.Marshal(map[string]any{
			"model": model, "temperature": 0.7, "max_tokens": maxTokens, "stream": false, "messages": messages,
		})
		if err != nil {
			t.Fatalf("组装请求失败：%v", err)
		}
		return string(payload)
	}

	// 1. 出卡：真实提示词 + 真实预算，解析必须得到至少一张合格卡片。
	cardsText, err := service.CompleteChat(ctx, 1, endpoint, "", chatBody([]map[string]string{
		{"role": "system", "content": acceptanceTransformSystem},
		{"role": "user", "content": strings.Replace(acceptanceTransformPrompt, "%s", acceptanceNote, 1)},
	}, 3200))
	if err != nil {
		t.Fatalf("出卡请求失败：%v", err)
	}
	cards := cardsFromAcceptanceText(cardsText)
	if len(cards) == 0 {
		t.Fatalf("模型输出里没有合格卡片（原文前 300 字：%s）", truncate(cardsText, 300))
	}
	for _, card := range cards {
		if strings.TrimSpace(card.Headline) == "" || len([]rune(card.Details)) < 80 {
			t.Fatalf("卡片不合格：标题空或 details 不足 80 字：%+v", card)
		}
	}

	// 2. 问答：只依据原文回答，答案必须落在原文的两个细胞名上。
	answer, err := service.CompleteChat(ctx, 1, endpoint, "", chatBody([]map[string]string{
		{"role": "system", "content": "只依据用户给出的原文回答，不要补充外部知识，回答不超过 40 字。"},
		{"role": "user", "content": "原文：" + acceptanceNote + "\n\n问题：C4 植物把漏出去的碳抓回来的做法发生在哪两类细胞之间？"},
	}, 800))
	if err != nil {
		t.Fatalf("问答请求失败：%v", err)
	}
	if !strings.Contains(answer, "叶肉") || !strings.Contains(answer, "维管束鞘") {
		t.Fatalf("问答没有引用原文里的两类细胞（回答：%s）", truncate(answer, 200))
	}

	// 3. 引用：要求逐字摘一句，结果必须真的出现在原文里（编造来源会在这里红）。
	// **预算必须给推理档留余量**：实测 500 token 时，推理档先把额度花在 reasoning_content 上，
	// 正文拿到 finish_reason=length、content 为 null，判据会报"引用没有逐字落在原文上"——
	// 那是**误诊**（真正的模型没编造，是预算不够）。CompleteChat 只返回 string、看不到
	// finish_reason，所以这里不能靠"空字符串"来分辨，只能把预算给足（与出卡同为 3200）。
	quote, err := service.CompleteChat(ctx, 1, endpoint, "", chatBody([]map[string]string{
		{"role": "system", "content": "只从用户给出的原文里逐字摘一句，不要改写，不要加解释。"},
		{"role": "user", "content": "原文：" + acceptanceNote + "\n\n请摘出讲光反应位置的那一句。"},
	}, 3200))
	if err != nil {
		t.Fatalf("引用请求失败：%v", err)
	}
	trimmed := strings.Trim(strings.TrimSpace(quote), "「」\"“”。")
	if trimmed == "" || !strings.Contains(acceptanceNote, trimmed) {
		t.Fatalf("引用没有逐字落在原文上（得到：%s）", truncate(quote, 200))
	}
	// 只「落在原文上」还不够：摘三个字也算。加两条下界，防止这种退化通过。
	//   a) 至少要有半句的长度；
	//   b) 必须真的讲到「光反应发生在哪」——也就是含原句里的定位词。
	const minQuoteRunes = 12
	if len([]rune(trimmed)) < minQuoteRunes {
		t.Fatalf("引用只有 %d 字，够不上「摘出一句」（下界 %d 字：%s）", len([]rune(trimmed)), minQuoteRunes, trimmed)
	}
	if !strings.Contains(trimmed, "类囊体膜") {
		t.Fatalf("引用没有讲到光反应的位置（得到：%s）", truncate(trimmed, 120))
	}

	t.Logf("模型 %s：出卡 %d 张（details 均 ≥ 80 字）、问答引用了原文两类细胞、引用逐字落在原文", model, len(cards))
}

func cardsFromAcceptanceText(text string) []acceptanceCard {
	start := strings.Index(text, "[")
	end := strings.LastIndex(text, "]")
	if start < 0 || end <= start {
		return nil
	}
	var cards []acceptanceCard
	if err := json.Unmarshal([]byte(text[start:end+1]), &cards); err != nil {
		return nil
	}
	return cards
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
