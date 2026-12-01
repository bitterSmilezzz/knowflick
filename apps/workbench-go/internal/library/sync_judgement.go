package library

import "bytes"

// P3-5.3 跨端判据的**纯函数版**（Go 侧是权威实现）。
//
// 为什么要有这一份：安卓要用同一套判据，但它不能调 Go 代码——
// 两套实现必然漂移（这个仓反复吃过「抄得像自己」的亏）。
// 所以规则只写在这里一份，安卓照着这份的**黄金向量**回放验证。
// 改了这里的规则，黄金向量必须重新生成（Go 侧有测试守着）。
//
// 判据的输入只有四项库状态，全部显式传进来：
//   - Baseline：上次共同内容的指纹；
//   - LocalPayload：本端当前内容（nil = 本端没有这篇）；
//   - LocalDeleted/LocalSyncedRevision：本端删除态与已对齐版本；
//   - HistoryHasContent：远端这份内容是否在本端历史里出现过。
// 原来这些都从 SQLite 里读，所以判据没法单独测；抽出来后
// 「四步顺序」本身可以被向量钉住。

// ShardDecision 是一次判定的结果。
type ShardDecision struct {
	// Action 区分仅登记回执、确认同步基线、应用与记录冲突。
	Action string `json:"action"`
	// Reason 是中文原因，界面与测试都看它。
	Reason string `json:"reason"`
}

const (
	ShardActionSkip        = "skip"
	ShardActionAcknowledge = "acknowledge"
	ShardActionApply       = "apply"
	ShardActionConflict    = "conflict"
)

// ShardJudgementInput 是一次判定的全部输入。
type ShardJudgementInput struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Revision  int64  `json:"revision"`
	DeletedAt *int64 `json:"deletedAt"`
	Base      string `json:"base"`
	// Payload 是远端分片的**原始字节**。用 []byte 而不是 json.RawMessage，
	// 是为了让导出器把它按 base64 写出——两端算指纹必须是同一串字节。
	Payload []byte `json:"payload"`
	// 本端状态
	Baseline string `json:"baseline"`
	// LocalPayload 与 Payload 一样按**原始字节**编码（base64），
	// 不按 JSON 对象编码——指纹是对字节算的，两端必须拿到同一串字节。
	LocalPayload        []byte `json:"localPayload"`
	LocalDeleted        bool   `json:"localDeleted"`
	LocalSyncedRevision *int64 `json:"localSyncedRevision"`
	HistoryHasContent   bool   `json:"historyHasContent"`
}

// JudgeShard 对已经取得历史查询结果的输入进行判定。
func JudgeShard(in ShardJudgementInput) ShardDecision {
	decision, _ := judgeShard(in, func() (bool, error) { return in.HistoryHasContent, nil })
	return decision
}

// judgeShard 只在需要检查活跃笔记的历史时调用查询函数。
// 新的删除或恢复状态可以越过历史正文检查，仍须通过基线比对。
func judgeShard(in ShardJudgementInput, inHistory func() (bool, error)) (ShardDecision, error) {
	local := in.LocalPayload
	payload := in.Payload
	same := bytes.Equal(local, payload)
	if local != nil && !same && in.Baseline == shardDigest(payload) {
		return ShardDecision{Action: ShardActionSkip, Reason: "与上次共同内容一致，本端已越过这一版"}, nil
	}
	remoteDeleted := in.DeletedAt != nil
	newState := remoteDeleted != in.LocalDeleted && (in.LocalSyncedRevision == nil || in.Revision > *in.LocalSyncedRevision)
	if !remoteDeleted && !newState {
		known, err := inHistory()
		if err != nil {
			return ShardDecision{}, err
		}
		if known {
			return ShardDecision{Action: ShardActionSkip, Reason: "远端这一版的内容本端写过，已越过"}, nil
		}
	}
	if same {
		return ShardDecision{Action: ShardActionAcknowledge, Reason: "本端内容相同，确认同步基线"}, nil
	}
	if local == nil || in.Base == shardDigest(local) {
		return ShardDecision{Action: ShardActionApply, Reason: "基于同一基线的独立改动，应用"}, nil
	}
	return ShardDecision{Action: ShardActionConflict, Reason: "与本端内容分叉且基线不符，记为冲突待人工合并"}, nil
}
