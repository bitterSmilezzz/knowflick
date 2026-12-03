package library

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/syncback"
)

// 远端侧就地加密的用例。
//
// 核心命题：**不依赖本地状态**，远端有什么就加什么——所以别的设备的分片、
// 历史修订的分片都能被覆盖，这是「本地重新生成分片」那条路做不到的。
//
// 注意对象名必须按真实命名规则构造（`kind-id-r<修订>.<64 位 hex 摘要>`）：
// 实现按 `ParseShardName` 过滤，名字不合法会被当成杂项文件跳过，
// 那样用例会「通过」但根本没测到加密路径。

// shardObject 构造一份**真实形状**的明文分片：内容寻址的名字 + JSON 字节。
func shardObject(kind, id string, revision int64, payload string) (string, []byte) {
	data := []byte(payload)
	return SyncShardName(kind, id, revision) + "." + shardDigest(data), data
}

func TestRepushRemoteSealsEveryPlainShard(t *testing.T) {
	ctx := context.Background()
	remote := newMemAdapter()
	// 三种来源的明文分片：本机、别的设备、历史修订。名字各不相同。
	nameA, dataA := shardObject("note", "a", 1, `{"kind":"note","id":"a","revision":1}`)
	nameB, dataB := shardObject("note", "b", 1, `{"kind":"note","id":"b","revision":1}`)
	nameA2, dataA2 := shardObject("note", "a", 2, `{"kind":"note","id":"a","revision":2}`)
	remote.objects[nameA] = dataA
	remote.objects[nameB] = dataB
	remote.objects[nameA2] = dataA2
	// 同一目录里的非分片对象：**绝不能**被「加密」覆盖掉（那是用户别的东西）。
	remote.objects["README.txt"] = []byte("这里是备份目录，请勿手改")
	beforeNames := len(remote.objects)

	result, err := RepushRemote(ctx, remote, "口令")
	if err != nil {
		t.Fatalf("重加密失败：%v", err)
	}
	if result.Sealed != 3 {
		t.Fatalf("三个明文分片都该被加密，实际 sealed=%d（回执：%+v）", result.Sealed, result)
	}
	// 计数口径：Objects 是全部对象（含 README），ShardObjects 才是「几个分片」。
	if result.Objects != beforeNames {
		t.Fatalf("对象总数应等于远端对象数：期望 %d，实际 %d", beforeNames, result.Objects)
	}
	if result.ShardObjects != 3 {
		t.Fatalf("分片对象数应为 3（README 不算），实际 %d", result.ShardObjects)
	}
	if result.NotShards != 1 {
		t.Fatalf("非分片对象应为 1（README），实际 %d", result.NotShards)
	}
	// 关键一：对象名集合不变（同名覆盖）。
	if len(remote.objects) != beforeNames {
		t.Fatalf("对象数应不变：之前 %d、之后 %d", beforeNames, len(remote.objects))
	}
	// 关键二：任何一份分片都不再是明文。
	for _, name := range []string{nameA, nameB, nameA2} {
		var probe map[string]any
		if json.Unmarshal(remote.objects[name], &probe) == nil {
			t.Fatalf("分片 %s 仍是明文", name)
		}
	}
	// 关键三：非分片对象一个字节都没动。
	if string(remote.objects["README.txt"]) != "这里是备份目录，请勿手改" {
		t.Fatalf("非分片对象被改写了：%q", string(remote.objects["README.txt"]))
	}

	// 关键四：加密后仍能用同一口令解回各自原文（不自锁门外）。
	for name, want := range map[string][]byte{nameA: dataA, nameB: dataB, nameA2: dataA2} {
		back, err := SealAdapter(remote, "口令").Download(ctx, syncback.ObjectRef{Name: name})
		if err != nil {
			t.Fatalf("分片 %s 解密失败：%v", name, err)
		}
		if string(back) != string(want) {
			t.Fatalf("分片 %s 解密结果与原文不一致：%q", name, string(back))
		}
	}
}

// TestRepushRemoteSkipsNamesOutsideTheProtocol：名字不合规的对象一律跳过。
//
// 这条用例守的是**破坏性操作**：加密会覆盖原字节，名字判断错一次就是别人的数据没了。
func TestRepushRemoteSkipsNamesOutsideTheProtocol(t *testing.T) {
	ctx := context.Background()
	remote := newMemAdapter()
	name, data := shardObject("note", "a", 1, `{"kind":"note","id":"a","revision":1}`)
	remote.objects[name] = data
	// 三种都不该被碰：摘要不是 hex、修订号是 0、完全无关的文件名。
	remote.objects["note-b-r1.zzzz"] = []byte(`{"kind":"note","id":"b","revision":1}`)
	remote.objects["note-c-r0."+strings.Repeat("a", 64)] = []byte(`{"kind":"note","id":"c","revision":0}`)
	remote.objects["2026-12-01-backup.zip"] = []byte("PK\x03\x04 二进制备份包")

	result, err := RepushRemote(ctx, remote, "口令")
	if err != nil {
		t.Fatalf("重加密失败：%v", err)
	}
	if result.Sealed != 1 {
		t.Fatalf("只有合法分片该被加密，实际 sealed=%d（回执：%+v）", result.Sealed, result)
	}
	if result.NotShards != 3 {
		t.Fatalf("三个不合规对象都该原样跳过，实际 notShards=%d", result.NotShards)
	}
	if result.ShardObjects != 1 {
		t.Fatalf("只有一个对象符合分片命名规则，实际 %d", result.ShardObjects)
	}
	if string(remote.objects["2026-12-01-backup.zip"]) != "PK\x03\x04 二进制备份包" {
		t.Fatalf("备份包被改写了")
	}
}

// TestRepushRemoteIsIdempotent：已是密文的对象被跳过，重复执行不重复加密。
func TestRepushRemoteIsIdempotent(t *testing.T) {
	ctx := context.Background()
	remote := newMemAdapter()
	name, data := shardObject("x", "1", 1, `{"k":1}`)
	remote.objects[name] = data
	if _, err := RepushRemote(ctx, remote, "口令"); err != nil {
		t.Fatalf("首次失败：%v", err)
	}
	first := remote.objects[name]
	result, err := RepushRemote(ctx, remote, "口令")
	if err != nil {
		t.Fatalf("二次失败：%v", err)
	}
	if result.Sealed != 0 {
		t.Fatalf("已是密文的对象不该被再加密一次，实际 sealed=%d", result.Sealed)
	}
	if result.AlreadySealed != 1 {
		t.Fatalf("应报出 1 个「本来就是密文」，实际 %d", result.AlreadySealed)
	}
	if string(remote.objects[name]) != string(first) {
		t.Fatalf("重复执行不该改变已有密文")
	}
}

// TestRepushRemoteRequiresPassphrase：没有口令必须拒绝。
//
// 不只是「加不了密」：加完自己也读不回来，所以必须明确拒绝而不是静默跳过。
func TestRepushRemoteRequiresPassphrase(t *testing.T) {
	remote := newMemAdapter()
	name, data := shardObject("note", "a", 1, `{"kind":"note","id":"a","revision":1}`)
	remote.objects[name] = data
	if _, err := RepushRemote(context.Background(), remote, ""); err == nil {
		t.Fatalf("没有口令时必须拒绝")
	}
	// 拒绝之后不能留下半截状态：明文必须还在（否则用户既加不了密也读不到）。
	if string(remote.objects[name]) != string(data) {
		t.Fatalf("被拒绝的重加密不该改动远端字节")
	}
}

// flakyDownloadAdapter 让指定对象的下载返回给定的错误，其余行为与内存适配器一致。
//
// 用途：区分「对象在这期间被删了（ErrNotFound，正常竞态）」与
// 「网络/鉴权坏了（真失败）」——两者的回执不能一样。
type flakyDownloadAdapter struct {
	*memAdapter
	failOn string
	err    error
}

func (f *flakyDownloadAdapter) Download(ctx context.Context, ref syncback.ObjectRef) ([]byte, error) {
	if ref.Name == f.failOn {
		return nil, f.err
	}
	return f.memAdapter.Download(ctx, ref)
}

// TestRepushRemoteCountsRealDownloadFailures：非 ErrNotFound 的下载错误必须计入 Failed。
//
// 为什么要有这条：早先一律当成「被删了」直接跳过，于是**断网跑一次**会得到
// 「加密 0 个、失败 0 个」的干净回执——用户以为远端已全部加密，实际一个都没动。
func TestRepushRemoteCountsRealDownloadFailures(t *testing.T) {
	ctx := context.Background()
	base := newMemAdapter()
	nameA, dataA := shardObject("note", "a", 1, `{"kind":"note","id":"a","revision":1}`)
	nameB, dataB := shardObject("note", "b", 1, `{"kind":"note","id":"b","revision":1}`)
	base.objects[nameA] = dataA
	base.objects[nameB] = dataB
	adapter := &flakyDownloadAdapter{memAdapter: base, failOn: nameA, err: errors.New("网络中断")}

	result, err := RepushRemote(ctx, adapter, "口令")
	if err != nil {
		t.Fatalf("单片下载失败不该让整批失败：%v", err)
	}
	if result.Failed != 1 {
		t.Fatalf("下载失败必须计入 Failed，实际 %d（回执：%+v）", result.Failed, result)
	}
	if result.Sealed != 1 {
		t.Fatalf("另一个分片仍应被加密，实际 sealed=%d", result.Sealed)
	}
	// 坏掉的那个对象必须原样不动——失败的语义是「没碰」，不是「碰坏了」。
	if string(base.objects[nameA]) != string(dataA) {
		t.Fatalf("下载失败的对象被改动了")
	}
}

// TestRepushRemoteTreatsMissingObjectAsRace：ErrNotFound 只当竞态，不计失败。
func TestRepushRemoteTreatsMissingObjectAsRace(t *testing.T) {
	ctx := context.Background()
	base := newMemAdapter()
	nameA, dataA := shardObject("note", "a", 1, `{"kind":"note","id":"a","revision":1}`)
	base.objects[nameA] = dataA
	adapter := &flakyDownloadAdapter{memAdapter: base, failOn: nameA, err: syncback.ErrNotFound}

	result, err := RepushRemote(ctx, adapter, "口令")
	if err != nil {
		t.Fatalf("竞态不该让整批失败：%v", err)
	}
	if result.Failed != 0 {
		t.Fatalf("对象已被删掉不算失败，实际 failed=%d（回执：%+v）", result.Failed, result)
	}
	if result.Objects != 0 || result.ShardObjects != 0 {
		t.Fatalf("已不存在的对象不该留在计数里：%+v", result)
	}
}

// countingDownloadAdapter 记录每次下载请求，用来断言「非分片文件根本没被下载」。
type countingDownloadAdapter struct {
	*memAdapter
	requested []string
	failOn    string
	err       error
}

func (c *countingDownloadAdapter) Download(ctx context.Context, ref syncback.ObjectRef) ([]byte, error) {
	c.requested = append(c.requested, ref.Name)
	if ref.Name == c.failOn {
		return nil, c.err
	}
	return c.memAdapter.Download(ctx, ref)
}

// TestRepushRemoteDoesNotDownloadNonShards：非分片文件必须**在下载之前**就被排除。
//
// 两个理由，任一个都足以单独成立：
//  1. 目录里可能有很大的备份包，整包下载只为判断「不是分片」是浪费。
//  2. 更严重的是计数口径——早先「先下载再过滤」，非分片对象下载失败时会落到
//     「分片下载失败」那一支，于是 README 被计入「远端共 N 个分片」并算作分片失败，
//     与界面文案直接矛盾。
func TestRepushRemoteDoesNotDownloadNonShards(t *testing.T) {
	ctx := context.Background()
	base := newMemAdapter()
	nameA, dataA := shardObject("note", "a", 1, `{"kind":"note","id":"a","revision":1}`)
	base.objects[nameA] = dataA
	base.objects["README.txt"] = []byte("说明")
	base.objects["2026-12-01-backup.zip"] = []byte("PK\x03\x04 备份包")
	// 让**非分片**对象下载失败：若实现仍是「先下载再过滤」，这条会红。
	adapter := &countingDownloadAdapter{memAdapter: base, failOn: "README.txt", err: errors.New("网络中断")}

	result, err := RepushRemote(ctx, adapter, "口令")
	if err != nil {
		t.Fatalf("重加密失败：%v", err)
	}
	if result.NotShards != 2 {
		t.Fatalf("两个非分片文件都该原样跳过，实际 notShards=%d（回执：%+v）", result.NotShards, result)
	}
	if result.ShardObjects != 1 {
		t.Fatalf("只有一个分片，实际 shardObjects=%d", result.ShardObjects)
	}
	if result.Failed != 0 {
		t.Fatalf("非分片文件的失败不该算作分片失败，实际 failed=%d（回执：%+v）", result.Failed, result)
	}
	if result.Sealed != 1 {
		t.Fatalf("分片应被加密，实际 sealed=%d", result.Sealed)
	}
	for _, name := range adapter.requested {
		if name != nameA {
			t.Fatalf("不该下载非分片文件 %s（下载记录：%v）", name, adapter.requested)
		}
	}
}
