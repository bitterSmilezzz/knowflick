package e2ee

// 派生次数的读取器（**仅测试、同包**）。
//
// 计数变量 `argonDerivations` 在生产文件里但未导出：它必须落在派生函数内部
// 才能同时覆盖 `Decrypt` 与 `Decrypter.Open` 两条路径。
//
// 为什么用计数而不是耗时或「盐相同」判断：耗时噪声大；盐相同但重复派生也能通过。
func argonDerivationsForTest() int64 { return argonDerivations.Load() }

func resetArgonDerivationsForTest() { argonDerivations.Store(0) }
