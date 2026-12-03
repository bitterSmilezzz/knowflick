package library

import (
	"context"
	"errors"

	"knowflick.local/workbench-go/internal/e2ee"
	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/syncback"
)

// 远端侧就地加密（P3-3 的彻底迁移）。
//
// **为什么不用「本地重新生成分片再覆盖」**：分片名是 `shardDigest(json.Marshal(body))`，
// 而 body 含 `Base` 与 `OriginDevice`。本地重新生成的名字，与「别的设备上传的」、
// 「历史修订的」既有对象名必然不同——于是只能覆盖本机自己推过的那一个，
// 跨设备与历史修订天然覆盖不了。那条路走不到「服务端只见密文」这个判据。
//
// **这条路的做法**：列举远端 → 对每个**还不是密文**的对象，把它当前的字节加密后
// **以同名上传**。密文头自描述，解密后字节与原 JSON 逐字一致，所以：
//
//	· Pull 侧的 `digest != shardDigest(data)` 仍然成立（data 是解密后的明文，
//	  文件名摘要本来就按明文算）；
//	· 跨设备、历史修订一次全覆盖，且完全不依赖本地 `Base`；
//	· 重复执行安全（已是密文的对象被 `IsEnvelope` 跳过）。
//
// **两个必须由调用方保证的前提**（写在这里，避免下一个人以为它自己就能搞定）：
//  1. 传入的 adapter 必须是**未包装的内层适配器**：要判断「这个对象是否已加密」，
//     必须看到**原始字节**；被 `ShardSealer` 包装后 Download 会自动解密，
//     那就永远看不出哪些还是明文。
//  2. 口令由调用方注入（本函数不认识凭据文件）：没有口令就无法加密，
//     更关键的是——加完自己也读不回来。
//
// RemoteResealResult 是一次「远端就地加密」的回执。
//
// 计数口径互斥且可相加（Objects = ShardObjects + NotShards，ShardObjects = Sealed + AlreadySealed + Failed），
// 否则界面写出来就是错的：早先版本把「扫到的对象总数」和「跳过的对象数」混着算，
// 文案里「远端共 N 个分片」「N 个已是密文」两句都不成立——目录里还有非分片文件，
// 而跳过里也混着它们。计数口径改准，文案才能说准。
type RemoteResealResult struct {
	// Objects 是远端列举到的对象总数（含非分片文件）。
	Objects int `json:"objects"`
	// ShardObjects 是其中**符合分片命名规则**的对象数——它才是「远端共 N 个分片」。
	ShardObjects int `json:"shardObjects"`
	// Sealed 是本次就地加密的分片数。
	Sealed int `json:"sealed"`
	// AlreadySealed 是本来就已是密文而跳过的分片数（重复执行安全）。
	AlreadySealed int `json:"alreadySealed"`
	// NotShards 是不符合分片命名规则、原样没碰的对象数（别的工具产物、备份包等）。
	NotShards int `json:"notShards"`
	// Failed 是加密或上传失败的分片数。
	Failed int `json:"failed"`
	// Shards 是本次成功加密的分片名（便于核对，不用于计数）。
	Shards []string `json:"shards"`
}

// RepushRemote 把远端所有明文分片就地加密（同名覆盖）。
func RepushRemote(ctx context.Context, adapter syncback.Adapter, passphrase string) (RemoteResealResult, error) {
	var result RemoteResealResult
	if passphrase == "" {
		return result, errors.New("重加密远端分片需要口令——没有口令时加不了密，加完自己也读不回来")
	}
	page, err := adapter.List(ctx, "")
	if err != nil {
		return result, errtext.Wrap("列举远端分片失败", err)
	}
	result.Objects = len(page.Objects)
	var sessionSealer *e2ee.Sealer
	for _, ref := range page.Objects {
		// **命名过滤必须在下载之前**：同一目录里可能还有别的文件（备份包、README、
		// 其他工具产物）。先下载再过滤有两个坏处：① 备份包可能很大，整包下载只为
		// 判断「不是分片」纯属浪费；② 非分片对象的下载失败会落到下面「分片下载失败」
		// 那一支，把 README 算进「远端共 N 个分片」并算作分片失败，与界面文案自相矛盾。
		if _, _, _, ok := ParseShardName(ref.Name); !ok {
			result.NotShards++
			continue
		}
		result.ShardObjects++
		data, err := adapter.Download(ctx, ref)
		if err != nil {
			// 列举与下载之间被删掉了：正常竞态，只是这个对象已经不在了——
			// 它既不再算「远端有这个分片」，也不该算失败。
			if errors.Is(err, syncback.ErrNotFound) {
				result.Objects--
				result.ShardObjects--
				continue
			}
			// 其他下载错误（网络、鉴权、磁盘）**必须计入 Failed**：
			// 否则一次断网跑下来回执看起来像「远端已全部加密」，那是假的。
			result.Failed++
			continue
		}
		if e2ee.IsEnvelope(data) {
			result.AlreadySealed++ // 已是密文，重复执行安全
			continue
		}
		// 会话级加密器：**一次派生、多片复用**（逐片调 Encrypt 会让上千分片变成分钟级）。
		if sessionSealer == nil {
			created, err := e2ee.NewSealer(passphrase)
			if err != nil {
				return result, err
			}
			sessionSealer = created
		}
		sealed, err := sessionSealer.Seal(data)
		if err != nil {
			result.Failed++
			continue
		}
		// **同名上传**：这是与「重新生成分片」的关键区别——对象名不变，只是内容变成密文。
		if err := adapter.Upload(ctx, ref, sealed); err != nil {
			result.Failed++
			continue // 单个失败不中断整批
		}
		result.Sealed++
		result.Shards = append(result.Shards, ref.Name)
	}
	return result, nil
}
