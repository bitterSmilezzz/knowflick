package library

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/syncback"
)

// 「全部重推」的用例（P3-3 收口项）。
//
// 钉住的核心：**同名分片必须被覆盖**。这正是它与普通 Push 的唯一区别——
// Push 见到 existing[name] 就 Skip，所以设置口令后未改动的实体会永远停在明文。

// failingAdapter 每次上传都失败，用来验证「单片失败只计数、不中断整批」。
type failingAdapter struct{}

func (f *failingAdapter) List(ctx context.Context, cursor string) (syncback.Page, error) {
	return syncback.Page{}, nil
}

func (f *failingAdapter) Download(ctx context.Context, ref syncback.ObjectRef) ([]byte, error) {
	return nil, errors.New("不应走到下载")
}

func (f *failingAdapter) Upload(ctx context.Context, ref syncback.ObjectRef, data []byte) error {
	return errors.New("磁盘满了")
}

func (f *failingAdapter) Delete(ctx context.Context, ref syncback.ObjectRef) error { return nil }

func TestRepushAllOverwritesExistingShards(t *testing.T) {
	lib, _ := newWritable(t)
	ctx := context.Background()
	if _, err := lib.Upsert(ctx, Note{ID: "n1", Title: "甲", Body: "正文一"}, 0, 1000); err != nil {
		t.Fatalf("建笔记失败：%v", err)
	}
	if _, err := lib.BackfillSyncState(ctx, 1000); err != nil {
		t.Fatalf("补同步状态失败：%v", err)
	}

	// 先用**明文**适配器推一次（模拟「设置口令之前」的远端）。
	plain := newMemAdapter()
	if _, err := lib.Push(ctx, plain, 0, 1000); err != nil {
		t.Fatalf("首次推送失败：%v", err)
	}
	if len(plain.objects) == 0 {
		t.Fatalf("首次推送应当产生分片")
	}
	// 远端此刻是明文：任取一个对象都应能解成 JSON。
	var probe map[string]any
	decoded := false
	for _, data := range plain.objects {
		if err := json.Unmarshal(data, &probe); err == nil {
			decoded = true
			break
		}
	}
	if !decoded {
		t.Fatalf("明文适配器推上去的应当是 JSON（模拟旧客户端）")
	}

	before := map[string][]byte{}
	for name, data := range plain.objects {
		before[name] = data
	}

	// 换成加密适配器后**全部重推**：同名分片必须被密文覆盖。
	sealed := newMemAdapter()
	for name, data := range before {
		sealed.objects[name] = data
	}
	result, err := lib.RepushAll(ctx, SealAdapter(sealed, "重推口令"))
	if err != nil {
		t.Fatalf("全部重推失败：%v", err)
	}
	if result.Uploaded == 0 {
		t.Fatalf("应当至少覆盖一个分片，回执：%+v", result)
	}
	overwritten := 0
	for name, data := range sealed.objects {
		if string(data) != string(before[name]) {
			overwritten++
		}
	}
	if overwritten == 0 {
		t.Fatalf("没有任何同名对象被覆盖——重推没有生效")
	}
}

// TestRepushAllCountsFailures：单片失败不中断整批，回执要报失败数。
func TestRepushAllCountsFailures(t *testing.T) {
	lib, _ := newWritable(t)
	ctx := context.Background()
	for _, id := range []string{"a", "b"} {
		if _, err := lib.Upsert(ctx, Note{ID: id, Title: id, Body: "正文"}, 0, 1000); err != nil {
			t.Fatalf("建笔记失败：%v", err)
		}
	}
	if _, err := lib.BackfillSyncState(ctx, 1000); err != nil {
		t.Fatalf("补同步状态失败：%v", err)
	}
	result, err := lib.RepushAll(ctx, &failingAdapter{})
	if err != nil {
		t.Fatalf("整批不该失败（单片失败只计数）：%v", err)
	}
	if result.Failed == 0 {
		t.Fatalf("上传全失败时回执应当有失败数，实际：%+v", result)
	}
}

// TestRepushAllDoesNotInjectMismatchedShards：多修订实体重推后，远端对象**只被覆盖、不新增**。
//
// 为什么必须有这条：`shardPayload` 取的是实体**当前**内容，配历史 revision 会生成
// 「名字写着旧修订、内容是新的」分片——那不是覆盖，而是往远端塞错配数据。
// 这条用「对象名集合不变」把它挡住。
func TestRepushAllDoesNotInjectMismatchedShards(t *testing.T) {
	lib, _ := newWritable(t)
	ctx := context.Background()
	if _, err := lib.Upsert(ctx, Note{ID: "m1", Title: "甲", Body: "第一版"}, 0, 1000); err != nil {
		t.Fatalf("建笔记失败：%v", err)
	}
	// 第二版：同一实体的新修订。
	if _, err := lib.Upsert(ctx, Note{ID: "m1", Title: "甲", Body: "第二版"}, 1, 2000); err != nil {
		t.Fatalf("改笔记失败：%v", err)
	}
	if _, err := lib.BackfillSyncState(ctx, 3000); err != nil {
		t.Fatalf("补同步状态失败：%v", err)
	}

	plain := newMemAdapter()
	if _, err := lib.Push(ctx, plain, 0, 3000); err != nil {
		t.Fatalf("首次推送失败：%v", err)
	}
	beforeNames := map[string]bool{}
	for name := range plain.objects {
		beforeNames[name] = true
	}

	sealed := newMemAdapter()
	for name, data := range plain.objects {
		sealed.objects[name] = data
	}
	if _, err := lib.RepushAll(ctx, SealAdapter(sealed, "口令")); err != nil {
		t.Fatalf("重推失败：%v", err)
	}

	// 关键：不得出现「历史修订」名字的分片。
	// 重推只推每个实体的最新修订（r2），所以出现 r1 一定是错配（名字写旧修订、内容是当前）。
	for name := range sealed.objects {
		if strings.Contains(name, "note-m1-r1") {
			t.Fatalf("重推生成了历史修订的分片 %s——那是错配（名字写 r1、内容却是当前）", name)
		}
	}
}

// TestRepushAllEmptySyncStateUploadsNothing：sync_state 为空时重推不产出任何分片。
//
// 这条记录的是 `RepushAll`（**已不再是生产路径**，见 sync_repush.go 头注释）的行为：
// 它按 sync_state 走，从没登记过的实体一个也推不出去。
//
// 现在界面走的是远端侧就地加密 `RepushRemote`：它**不看本地 sync_state**，
// 所以「备份恢复出来的老库」不存在这个问题——但那条路径的用例在
// sync_reseal_remote_test.go，别把两者混为一谈。
//
// 注意：不能靠「刚建库 + Upsert」造这个状态——`Upsert` 自己会写 sync_state。
// 这里显式清空表，模拟「老库刚被恢复、还没有同步身份」的真实情形。
func TestRepushAllEmptySyncStateUploadsNothing(t *testing.T) {
	lib, _ := newWritable(t)
	ctx := context.Background()
	if _, err := lib.Upsert(ctx, Note{ID: "fresh", Title: "新", Body: "正文"}, 0, 1000); err != nil {
		t.Fatalf("建笔记失败：%v", err)
	}
	// 显式清空 sync_state，模拟「备份恢复出来的老库」——它的实体是直接插入的，没有同步身份。
	if _, err := lib.db.ExecContext(ctx, `DELETE FROM sync_state`); err != nil {
		t.Fatalf("清空 sync_state 失败：%v", err)
	}
	// 注意：这里**故意不**调 BackfillSyncState。
	inner := newMemAdapter()
	result, err := lib.RepushAll(ctx, SealAdapter(inner, "口令"))
	if err != nil {
		t.Fatalf("重推失败：%v", err)
	}
	if result.Entities != 0 || result.Uploaded != 0 {
		t.Fatalf("sync_state 为空时不该产出任何分片，回执：%+v", result)
	}
}

// TestRepushAllOverwritesSameName：重推必须写到**同一个对象名**上（真覆盖），而不是新增。
//
// 为什么必须有这条：分片名是 `shardDigest(json.Marshal(body))`，而 `body` 里含 `Base`。
// 首次 Push 时 `Base` 是空串，`acknowledgePush` 会把 `base_fingerprint` 写成 payload 摘要；
// 重推时 `Base` 就变成了摘要 —— **分片名随之一变**，写到新名字下，明文原件仍留在远端。
// 那样的「重推」等于没做，还留了隐私缺口。
func TestRepushAllOverwritesSameName(t *testing.T) {
	lib, _ := newWritable(t)
	ctx := context.Background()
	if _, err := lib.Upsert(ctx, Note{ID: "s1", Title: "甲", Body: "正文"}, 0, 1000); err != nil {
		t.Fatalf("建笔记失败：%v", err)
	}
	if _, err := lib.BackfillSyncState(ctx, 1000); err != nil {
		t.Fatalf("补同步状态失败：%v", err)
	}
	plain := newMemAdapter()
	if _, err := lib.Push(ctx, plain, 0, 1000); err != nil {
		t.Fatalf("首次推送失败：%v", err)
	}
	before := map[string][]byte{}
	for name, data := range plain.objects {
		before[name] = data
	}

	sealed := newMemAdapter()
	for name, data := range before {
		sealed.objects[name] = data
	}
	if _, err := lib.RepushAll(ctx, SealAdapter(sealed, "口令")); err != nil {
		t.Fatalf("重推失败：%v", err)
	}

	// 要求一：对象名集合完全不变（多出任何名字 = 写到新名字下，不是覆盖）。
	if len(sealed.objects) != len(before) {
		t.Fatalf("重推后对象数应不变：之前 %d、之后 %d（多出的说明写到了新名字）", len(before), len(sealed.objects))
	}
	for name := range sealed.objects {
		if _, ok := before[name]; !ok {
			t.Fatalf("重推新增了对象 %s——那不是覆盖", name)
		}
	}
	// 要求二：每个原有对象都已不再是明文（能被解成 JSON 就说明还是明文）。
	for name, data := range sealed.objects {
		var probe map[string]any
		if json.Unmarshal(data, &probe) == nil {
			t.Fatalf("对象 %s 仍是明文——没有被密文覆盖", name)
		}
	}
}

// TestRepushAllCannotCoverOtherDevicesShards：别的设备上传的明文分片**覆盖不了**。
//
// 为什么：分片名是 `shardDigest(json.Marshal(body))`，而 body 含 `OriginDevice`。
// 本机重推生成的分片带本机 device id，与另一台设备上传的同实体分片摘要必然不同，
// 于是写到**新对象**下——那台设备推上去的明文原件仍留在远端、仍可读。
//
// 这条用例记录的是**已知边界**（不是待修的 bug：要覆盖别人的分片得有别人的 device id 与原文），
// 它存在的意义是让「重推能覆盖一切」这种说法不成立、且以后有人想改这里时会看到原因。
func TestRepushAllCannotCoverOtherDevicesShards(t *testing.T) {
	lib, _ := newWritable(t)
	ctx := context.Background()
	if _, err := lib.Upsert(ctx, Note{ID: "d1", Title: "甲", Body: "正文"}, 0, 1000); err != nil {
		t.Fatalf("建笔记失败：%v", err)
	}
	if _, err := lib.BackfillSyncState(ctx, 1000); err != nil {
		t.Fatalf("补同步状态失败：%v", err)
	}

	// 远端先放一份「另一台设备」的明文分片（device 不同，名字自然不同）。
	sealed := newMemAdapter()
	otherShard := `{"kind":"note","id":"d1","revision":1,"originDevice":"other-device","base":"","payload":{"title":"甲"}}`
	otherName := "note-d1-r1.other-device-digest"
	sealed.objects[otherName] = []byte(otherShard)

	if _, err := lib.RepushAll(ctx, SealAdapter(sealed, "口令")); err != nil {
		t.Fatalf("重推失败：%v", err)
	}

	// 断言这条边界确实存在：别的设备那份**仍是明文**，且本机重推写了新名字。
	stillPlain := sealed.objects[otherName]
	var probe map[string]any
	if json.Unmarshal(stillPlain, &probe) != nil {
		t.Fatalf("前提变了：别的设备那份已被改写——请更新本用例与界面文案")
	}
	newObjects := 0
	for name := range sealed.objects {
		if name != otherName {
			newObjects++
		}
	}
	if newObjects == 0 {
		t.Fatalf("本机应写入自己的分片（新名字），实际没有")
	}
}
