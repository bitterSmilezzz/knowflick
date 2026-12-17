package vectorindex

import (
	"fmt"
	"math"
	"os"
	"sort"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/embed"
)

// TestPocVectorHashTextDistribution 是 WP-04/WP-11 的文本分布校准基准（默认跳过）：
// 用本仓确定性的字符 n-gram 哈希嵌入（1536 维）从中文主题文本生成向量，
// 替代完全随机的高斯簇，检查 IVF 在带字面重叠的主题分布上的召回与延迟。
// 它不等于真实语义模型分布（未下载本地 e5 权重），但可复现、可对比不同索引参数。
//
// 运行：KF_POC_VECTOR_HASH=1 go test ./internal/vectorindex -run TestPocVectorHashTextDistribution -v -timeout 5m
func TestPocVectorHashTextDistribution(t *testing.T) {
	if os.Getenv("KF_POC_VECTOR_HASH") == "" {
		t.Skip("未设置 KF_POC_VECTOR_HASH，跳过文本哈希嵌入分布基准")
	}
	const (
		docs    = 10000
		dim     = 1536
		topics  = 20
		nlist   = 64
		nprobe  = 8
		queries = 50
	)
	topicNames := []string{
		"会计要素与复式记账", "固定资产折旧与减值", "无形资产摊销", "收入确认五步法", "金融工具分类",
		"SQLite索引与查询优化", "Go并发调度与通道", "HTTP缓存与代理", "数据库事务隔离级别", "分布式一致性协议",
		"细胞呼吸与能量代谢", "遗传信息表达", "化学反应平衡", "力学守恒定律", "电磁感应",
		"机器学习过拟合与正则化", "向量检索与近似最近邻", "语法长难句分析", "宏观经济学通胀", "项目范围与进度管理",
	}
	topicsFacts := []string{
		"借贷记账法 有借必有贷 借贷必相等", "年限平均法 双倍余额递减法 计提折旧", "使用寿命 摊销方法 减值测试", "合同履约义务 交易价格 分摊",
		"摊余成本 公允价值 权益工具", "B树 覆盖索引 EXPLAIN QUERY PLAN 联合索引", "GMP模型 goroutine channel context 抢占", "ETag Cache-Control 条件请求",
		"可重复读 读已提交 间隙锁 MVCC", "Raft Paxos 半数提交 日志复制", "糖酵解 三羧酸循环 ATP 线粒体", "转录 翻译 密码子 中心法则",
		"勒夏特列原理 平衡常数 活化能", "动量守恒 机械能守恒 冲量", "法拉第电磁感应定律 楞次定律", "L1 L2正则 交叉验证 偏差方差",
		"IVF kmeans nprobe 召回率 余弦相似度", "定语从句 状语从句 虚拟语气", "CPI GDP 货币政策 财政政策", "WBS 关键路径 甘特图 里程碑",
	}
	if len(topicNames) != topics || len(topicsFacts) != topics {
		t.Fatal("主题夹具数量不一致")
	}
	startGen := time.Now()
	vectors := make([][]float32, docs)
	docTexts := make([]string, docs)
	for i := 0; i < docs; i++ {
		topic := i % topics
		text := fmt.Sprintf("%s %s %s 第%d条记录 要点%d 案例%d",
			topicNames[topic], topicsFacts[topic], topicsFacts[(topic+i)%topics], i, i%37, i%11)
		docTexts[i] = text
		hash := embed.HashEmbedding(text, dim)
		vec := make([]float32, dim)
		for d, v := range hash {
			vec[d] = float32(v)
		}
		vectors[i] = vec
	}
	genElapsed := time.Since(startGen)

	startBuild := time.Now()
	index, err := Build(vectors, Options{NList: nlist, NProbe: nprobe, Iterations: 4, Seed: 7})
	if err != nil {
		t.Fatalf("构建 IVF 索引失败：%v", err)
	}
	buildElapsed := time.Since(startBuild)

	// 查询使用同主题的改写问句（与语料共享主题词，但不是逐字拷贝）。
	queryTexts := make([]string, 0, queries)
	for q := 0; q < queries; q++ {
		topic := (q * 7) % topics
		queryTexts = append(queryTexts, fmt.Sprintf("%s %s 的核心要点是什么", topicNames[topic], topicsFacts[topic]))
	}
	queriesVec := make([][]float32, len(queryTexts))
	for i, text := range queryTexts {
		hash := embed.HashEmbedding(text, dim)
		vec := make([]float32, dim)
		for d, v := range hash {
			vec[d] = float32(v)
		}
		queriesVec[i] = vec
	}

	latencies := make([]time.Duration, 0, len(queriesVec))
	for _, q := range queriesVec {
		start := time.Now()
		hits, err := index.Search(q, 10)
		latencies = append(latencies, time.Since(start))
		if err != nil || len(hits) != 10 {
			t.Fatalf("查询失败：hits=%d err=%v", len(hits), err)
		}
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := latencies[len(latencies)/2]
	p95 := latencies[int(float64(len(latencies))*0.95)-1]
	worst := latencies[len(latencies)-1]

	// 精确基线（流式，避免额外大分配）计算前 20 个查询的 top-10 召回。
	norms := make([]float32, len(vectors))
	for i, v := range vectors {
		var sum float64
		for _, x := range v {
			sum += float64(x) * float64(x)
		}
		norms[i] = float32(math.Sqrt(sum))
	}
	const recallQueries = 20
	var recallSum float64
	for q := 0; q < recallQueries; q++ {
		exact := exactStreamingTopK(vectors, norms, queriesVec[q], 10)
		approx, err := index.Search(queriesVec[q], 10)
		if err != nil {
			t.Fatalf("召回查询失败：%v", err)
		}
		recallSum += Recall(exact, approx)
	}
	recall := recallSum / float64(recallQueries)
	if recall < 0.9 {
		t.Fatalf("文本哈希分布 IVF top-10 平均召回率 %.3f < 0.9", recall)
	}
	if p95 > 300*time.Millisecond {
		t.Fatalf("文本哈希分布查询 p95 %s 超过 NFR-PERF-05 目标 300ms", p95)
	}
	t.Logf("文本哈希分布基准 %d 条×%d 维（%d 主题）：生成 %.2fs，建索引 %.2fs，查询 p50=%s p95=%s max=%s，平均召回@10=%.3f（%d 查询）",
		docs, dim, topics, genElapsed.Seconds(), buildElapsed.Seconds(),
		p50.Round(time.Microsecond), p95.Round(time.Microsecond), worst.Round(time.Microsecond), recall, recallQueries)
}
