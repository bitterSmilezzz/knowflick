package library

import (
	"fmt"
	"testing"

	"knowflick.local/workbench-go/internal/cards"
)

// 补向量时必须分批查卡片文本。
//
// 实测（2026-12-12）：modernc.org/sqlite v1.62.0 在参数到 32767 时报 `too many SQL variables`；
// 而待补向量的卡片数来自前端传入的 limit，没有硬性上限。这条用例用超过 sqlInClauseBatch
// 的规模（1200 > 500，分三批）钉住「分批确实跑完」——只查第一批会漏掉后面两批的卡片。
func TestRebuildHashEmbeddingsSpansBatches(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	const count = 1200
	list := make([]cards.Card, 0, count)
	for i := 0; i < count; i++ {
		list = append(list, cards.Card{
			ID:       fmt.Sprintf("card-%04d", i),
			Category: "测试",
			Headline: fmt.Sprintf("卡片 %d", i),
			Summary:  "摘要",
		})
	}
	if err := lib.ReplaceCards(ctx, list, 100); err != nil {
		t.Fatalf("造卡：%v", err)
	}
	done, err := lib.RebuildHashEmbeddings(ctx, count)
	if err != nil {
		t.Fatalf("补向量失败（不分批时这里会是 too many SQL variables）：%v", err)
	}
	if done != count {
		t.Fatalf("应补 %d 张，实际 %d——分批没跑完会漏掉后面的卡片", count, done)
	}
	// **关键断言：直接看 embeddingTexts 覆盖了多少 id。**
	// RebuildHashEmbeddings 的返回值数不出这个差别：只查第一批时，后半段卡片查不到文本，
	// 但 HashEmbedding("") 照样能算出一组向量、照样计入 done——于是「漏查」被无声吞掉。
	// 第一版用例就是这么写的，变异（把批次改成一次性）根本没报红。
	ids := make([]string, 0, count)
	for i := 0; i < count; i++ {
		ids = append(ids, fmt.Sprintf("card-%04d", i))
	}
	texts, err := lib.embeddingTexts(ctx, ids)
	if err != nil {
		t.Fatalf("取索引文本失败：%v", err)
	}
	if len(texts) != count {
		t.Fatalf("embeddingTexts 只覆盖 %d/%d 张卡片——分批没跑完，后半段卡片拿不到文本", len(texts), count)
	}
	if texts["card-1199"] == "" {
		t.Fatalf("最后一张卡片没有索引文本——正是「只查了第一批」的症状")
	}
	// 再跑一次应当补 0 张：全部都已有向量（回到「不重复写入」这条既有语义）。
	again, err := lib.RebuildHashEmbeddings(ctx, count)
	if err != nil {
		t.Fatalf("二次补向量：%v", err)
	}
	if again != 0 {
		t.Fatalf("二次应补 0 张，实际 %d", again)
	}
}
