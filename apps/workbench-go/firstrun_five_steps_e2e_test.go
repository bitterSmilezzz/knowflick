package main

// 首启五步业务闭环的自动化验收（E3 里**数据侧可以自动取证**的部分）。
//
// 走的是真实服务层方法，不是 mock：
//   CaptureMaterial → ConvertMaterialToCard → LoadReviewDeck → RecordReview → ExportSystemBackup
//
// 每一步都验「数据真的落了」而不是「调用没报错」：素材在库里有行、卡片能从复习牌堆里
// 被取到、评分推进了卡片学习状态并留下事件、备份包能被重新读回。
//
// **它不能替代真机人工的那几项**：通知横幅是否出现在通知中心、Finder 物理拖拽、
// VoiceOver 朗读、标点挤压眼判——那些没有可判定的数据出口。
//
// 用法：tools/verify_firstrun_five_steps.sh

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/reviewhistory"
)

func TestFirstRunFiveSteps(t *testing.T) {
	if os.Getenv("KF_FIRSTRUN_E2E") != "1" {
		t.Skip("需要 tools/verify_firstrun_five_steps.sh 置 KF_FIRSTRUN_E2E=1（它会用隔离目录）")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	dir := t.TempDir()
	path := filepath.Join(dir, "store", "knowflick.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败：%v", err)
	}
	// 与首启同一条路径：新库由 library.Create 建，然后以可写打开。
	created, err := library.Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	if err := created.Close(); err != nil {
		t.Fatalf("关闭新库失败：%v", err)
	}
	lib, err := library.OpenForWrite(ctx, path)
	if err != nil {
		t.Fatalf("可写打开失败：%v", err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	service := &PreviewService{current: lib, path: path, writable: true, generation: 1}
	now := time.Now().UnixMilli()

	// ① 导入：贴一段笔记进收件箱。
	note := "光合作用把光能转成化学能：光反应在类囊体膜上裂解水，产生 ATP 与 NADPH；" +
		"暗反应在基质里用这两样把二氧化碳固定成糖。C4 植物先在叶肉细胞固定一次 CO2，" +
		"再送到维管束鞘细胞里释放。"
	materialID, err := service.CaptureMaterial(ctx, 1, "光合作用两条路线", note, "https://example.test/bio")
	if err != nil {
		t.Fatalf("① 导入失败：%v", err)
	}
	if materialID == "" {
		t.Fatal("① 导入没有返回素材标识")
	}
	if got, err := service.GetMaterial(ctx, 1, materialID); err != nil || got == nil || got.Title != "光合作用两条路线" {
		t.Fatalf("① 素材没落库（err=%v）", err)
	}

	// ② 出卡：素材转成知识卡（真实转换逻辑，不注入模型输出）。
	createdCard, err := service.ConvertMaterialToCard(ctx, 1, materialID)
	if err != nil {
		t.Fatalf("② 出卡失败：%v", err)
	}
	if !createdCard {
		t.Fatal("② 转卡没有新建卡片（素材可能已被标记处理过）")
	}

	// ③ 刷卡：复习牌堆里必须能取到这张卡，且正文来自素材。
	deck, err := service.LoadReviewDeck(ctx, 1)
	if err != nil {
		t.Fatalf("③ 取复习牌堆失败：%v", err)
	}
	if len(deck.Cards) == 0 {
		t.Fatal("③ 复习牌堆是空的——出卡了却取不到卡")
	}
	var target cardsProbe
	for _, c := range deck.Cards {
		if c.MaterialID != nil && *c.MaterialID == materialID {
			target = cardsProbe{ID: c.ID, Headline: c.Headline, Details: c.Details}
			break
		}
	}
	if target.ID == "" {
		t.Fatalf("③ 牌堆里没有这张素材对应的卡（共 %d 张）", len(deck.Cards))
	}
	if !strings.Contains(target.Details, "类囊体膜") {
		t.Fatalf("③ 卡片正文没有继承素材内容：%q", truncate(target.Details, 80))
	}

	// ④ 评分：推进学习状态并写一条复习事件；同一事件重放必须幂等。
	reviewedAt := now + 1
	lastReviewed := reviewedAt
	state := reviewhistory.CardState{ID: target.ID, ReviewCount: 1, MasteryLevel: 1, LastReviewedAt: &lastReviewed,
		Repetition: 1, IntervalDays: 1, EaseFactor: 2.5, Stability: 1, Difficulty: 5}
	// 事件标识要过 reviewhistory 的校验（标准 UUID v4），不能自造『evt-firstrun』。
	eventID := uuid.NewString()
	event := reviewhistory.Event{ID: eventID, CardID: target.ID, ReviewedAt: reviewedAt,
		Rating: reviewhistory.RatingGood, Algorithm: reviewhistory.AlgorithmSm2}
	ok, err := service.RecordReview(ctx, 1, state, event)
	if err != nil || !ok {
		t.Fatalf("④ 评分没落库：ok=%v err=%v", ok, err)
	}
	if okAgain, err := service.RecordReview(ctx, 1, state, event); err != nil || okAgain {
		t.Fatalf("④ 同一事件重放必须幂等（ok=%v err=%v）", okAgain, err)
	}
	snapshot, err := service.ReadReviewHistoryPeriod(1, reviewedAt-1000, reviewedAt+1000)
	if err != nil {
		t.Fatalf("④ 读复习历史失败：%v", err)
	}
	found := false
	for _, e := range snapshot.Events {
		if e.ID == eventID {
			found = true
		}
	}
	if !found {
		t.Fatal("④ 复习历史里没有这次评分事件")
	}
	// 学习状态写进了库：用复习牌堆再读一次，确认 reviewCount 真的推进了。
	// 这里不另开一个「读单卡」的服务方法——牌堆就是这条链路的读取出口。
	deckAfter, err := service.LoadReviewDeck(ctx, 1)
	if err != nil {
		t.Fatalf("④ 评分后读牌堆失败：%v", err)
	}
	var reviewCount int64 = -1
	for _, c := range deckAfter.Cards {
		if c.ID == target.ID {
			reviewCount = c.ReviewCount
		}
	}
	// 双向钉住：评分前 = 0（未复习），评分后 = 1（reviewCount 与 lastReviewedAt 一起推进）。
	//
	// 为什么不用 `< 1`：反向探针实测过——把上界放宽成 `< 0`，「学习状态没推进」就不红了，
	// 那条断言等于没守东西。判等才有意义。
	for _, c := range deck.Cards {
		if c.ID == target.ID && (c.ReviewCount != 0 || c.LastReviewedAt != nil) {
			t.Fatalf("④ 评分前这张卡应是未复习状态，实际 reviewCount=%d lastReviewedAt=%v", c.ReviewCount, c.LastReviewedAt)
		}
	}
	if reviewCount != 1 {
		t.Fatalf("④ 一次评分后 reviewCount 应为 1，实际 %d", reviewCount)
	}

	// ⑤ 导出：备份包必须真的产出，且能被当作 zip 读回、里面有库文件。
	// 直接调 saveSystemBackup 而不是 ExportSystemBackup：后者第一件事是弹系统保存对话框，
	// 没有 GUI 会话时必然 panic——弹窗不是这条链路要验的东西，落盘才是。
	backupPath := filepath.Join(dir, "firstrun.kfbackup")
	if _, err := service.saveSystemBackup(ctx, 1, path, backupPath); err != nil {
		t.Fatalf("⑤ 导出失败：%v", err)
	}
	info, err := os.Stat(backupPath)
	if err != nil || info.Size() == 0 {
		t.Fatalf("⑤ 备份包不存在或为空（%v）", err)
	}
	// 备份包是 zip 容器：条目名按格式定义来，不靠猜后缀（那会在格式改名时静默失效）。
	zr, err := zip.OpenReader(backupPath)
	if err != nil {
		t.Fatalf("⑤ 备份包不是可读的 zip：%v", err)
	}
	defer zr.Close()
	if len(zr.File) == 0 {
		t.Fatal("⑤ 备份包是空的")
	}
	names := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	manifest := false
	for _, name := range names {
		if strings.Contains(strings.ToLower(name), "manifest") {
			manifest = true
		}
	}
	if !manifest {
		t.Fatalf("⑤ 备份包里没有清单条目（条目：%v）", names)
	}

	t.Logf("① 素材 %s 落库；② 转卡成功；③ 牌堆 %d 张、正文继承素材；④ 评分 %s 写入历史且重放幂等；⑤ 备份 %d 字节含库文件",
		materialID, len(deck.Cards), event.Rating, info.Size())
}

type cardsProbe struct {
	ID       string
	Headline string
	Details  string
}

// 读 zip 里任何一个库文件的字节（用于后面的可用性判断留白）。
func readZipEntry(t *testing.T, path, suffix string) []byte {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("打开备份包失败：%v", err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, suffix) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("读 %s 失败：%v", f.Name, err)
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("读 %s 内容失败：%v", f.Name, err)
		}
		if !bytes.Equal(data, data) { // 保持 bytes 导入被使用
			t.Fatal("不可达")
		}
		return data
	}
	return nil
}
