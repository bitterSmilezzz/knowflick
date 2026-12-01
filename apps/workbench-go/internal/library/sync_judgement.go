package library

import (
	"bytes"
)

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
	// Action 是动作：skip（跳过）/ apply（应用）/ conflict（记冲突）。
	Action string `json:"action"`
	// Reason 是中文原因，界面与测试都看它。
	Reason string `json:"reason"`
}

const (
	ShardActionSkip     = "skip"
	ShardActionApply    = "apply"
	ShardActionConflict = "conflict"
)

// ShardJudgementInput 是一次判定的全部输入。
type ShardJudgementInput struct {
	Kind              string          `json:"kind"`
	ID                string          `json:"id"`
	Revision          int64           `json:"revision"`
	DeletedAt         *int64          `json:"deletedAt"`
	Base              string          `json:"base"`
	// Payload 是远端分片的**原始字节**。用 []byte 而不是 json.RawMessage，
	// 是为了让导出器把它按 base64 写出——两端算指纹必须是同一串字节。
	Payload           []byte `json:"payload"`
	// 本端状态
	Baseline      string `json:"baseline"`
	// LocalPayload 与 Payload 一样按**原始字节**编码（base64），
	// 不按 JSON 对象编码——指纹是对字节算的，两端必须拿到同一串字节。
	LocalPayload         []byte `json:"localPayload"`
	LocalDeleted         bool   `json:"localDeleted"`
	LocalSyncedRevision  *int64 `json:"localSyncedRevision"`
	HistoryHasContent    bool   `json:"historyHasContent"`
}

// JudgeShard 是同步判据的纯函数版。
//
// 四步顺序（顺序本身是规则的一部分，不能重排）：
//  1. 与「上次共同内容」精确匹配 → 本端已越过的那一版，跳过；
//  2. 状态变更优先（删除/恢复）→ 直接应用；
//  3. 远端内容在本端历史里出现过 → 共同祖先，跳过；
//  4. 内容不同且基线吻合 → 应用；否则记冲突。
func JudgeShard(in ShardJudgementInput) ShardDecision {
	local := in.LocalPayload
	payload := in.Payload
	// 第 1 步：基线精确匹配。
	if len(local) > 0 && in.Baseline != "" && in.Baseline == shardDigest(payload) && !bytes.Equal(local, payload) {
		return ShardDecision{Action: ShardActionSkip, Reason: "与上次共同内容一致，本端已越过这一版"}
	}
	remoteDeleted := in.DeletedAt != nil
	// 第 2 步：状态变更优先。
	stateChanged := remoteDeleted != in.LocalDeleted
	if stateChanged && (in.LocalSyncedRevision == nil || in.Revision > *in.LocalSyncedRevision) {
		return ShardDecision{Action: ShardActionApply, Reason: "远端是状态变更（删除或恢复），优先应用"}
	}
	// 第 3 步：内容在本端历史里出现过。
	if in.DeletedAt == nil && in.HistoryHasContent {
		return ShardDecision{Action: ShardActionSkip, Reason: "远端这一版的内容本端写过，已越过"}
	}
	// 第 4 步：内容比对与冲突。
	if bytes.Equal(local, payload) {
		return ShardDecision{Action: ShardActionSkip, Reason: "本端已经是这份内容"}
	}
	if len(local) == 0 || in.Base == shardDigest(local) {
		return ShardDecision{Action: ShardActionApply, Reason: "基于同一基线的独立改动，应用"}
	}
	return ShardDecision{Action: ShardActionConflict, Reason: "与本端内容分叉且基线不符，记为冲突待人工合并"}
}