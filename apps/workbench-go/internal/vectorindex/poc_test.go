package vectorindex

import (
	"math"
	"os"
	"runtime"
	"sort"
	"testing"
	"time"
)

// TestPocVectorIndex100k1536 是 WP-04 的全尺寸基准（默认跳过，避免常规测试吃掉 1 GB 内存与几十秒）。
// 运行方式：KF_POC_VECTOR=1 go test ./internal/vectorindex -run TestPocVectorIndex100k1536 -v
func TestPocVectorIndex100k1536(t *testing.T) {
	if os.Getenv("KF_POC_VECTOR") == "" {
		t.Skip("未设置 KF_POC_VECTOR，跳过 10 万切片 × 1536 维全尺寸基准")
	}
	const (
		dim      = 1536
		clusters = 64
		per      = 1563 // 64 × 1563 ≈ 100,032 条切片
		nlist    = 64
		nprobe   = 8
		queries  = 50
	)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	genStart := time.Now()
	vectors, _ := syntheticClusters(901, clusters, per, dim)
	genElapsed := time.Since(genStart)

	buildStart := time.Now()
	index, err := Build(vectors, Options{NList: nlist, NProbe: nprobe, Iterations: 4, Seed: 7})
	if err != nil {
		t.Fatalf("build 100k×1536 index: %v", err)
	}
	buildElapsed := time.Since(buildStart)
	runtime.ReadMemStats(&after)
	if index.Len() != clusters*per || index.Dim() != dim || index.NList() != nlist || index.NProbe() != nprobe {
		t.Fatalf("index shape: len=%d dim=%d nlist=%d nprobe=%d", index.Len(), index.Dim(), index.NList(), index.NProbe())
	}

	// 查询延迟分布（从数据集中确定性地挑 50 条作为查询）。
	latencies := make([]time.Duration, 0, queries)
	for q := 0; q < queries; q++ {
		query := vectors[(q*1997)%len(vectors)]
		start := time.Now()
		hits, err := index.Search(query, 10)
		latencies = append(latencies, time.Since(start))
		if err != nil || len(hits) != 10 {
			t.Fatalf("search q=%d: hits=%d err=%v", q, len(hits), err)
		}
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := latencies[len(latencies)/2]
	p95 := latencies[int(float64(len(latencies))*0.95)-1]
	worst := latencies[len(latencies)-1]

	// 对前 20 个查询算精确 top-10 召回率（流式扫描，避免额外大分配）。
	normStart := time.Now()
	norms := make([]float32, len(vectors))
	for i, v := range vectors {
		var sum float64
		for _, x := range v {
			sum += float64(x) * float64(x)
		}
		norms[i] = float32(math.Sqrt(sum))
	}
	var recallSum float64
	const recallQueries = 20
	for q := 0; q < recallQueries; q++ {
		query := vectors[(q*1997)%len(vectors)]
		exact := exactStreamingTopK(vectors, norms, query, 10)
		approx, err := index.Search(query, 10)
		if err != nil {
			t.Fatalf("recall search: %v", err)
		}
		recallSum += Recall(exact, approx)
	}
	recall := recallSum / float64(recallQueries)
	exactElapsed := time.Since(normStart)
	if recall < 0.9 {
		t.Fatalf("100k×1536 IVF top-10 平均召回率 %.3f < 0.9", recall)
	}
	if p95 > 300*time.Millisecond {
		t.Fatalf("查询 p95 %s 超过 NFR-PERF-05 目标 300ms", p95)
	}
	t.Logf("P-04 基准 100k×1536：生成 %.2fs，建索引 %.2fs（nlist=%d nprobe=%d），查询 p50=%s p95=%s max=%s，平均召回@10=%.3f（%d 查询精确对照 %.2fs），Go 堆分配增量 %.1f MB",
		genElapsed.Seconds(), buildElapsed.Seconds(), nlist, nprobe,
		p50.Round(time.Microsecond), p95.Round(time.Microsecond), worst.Round(time.Microsecond),
		recall, recallQueries, exactElapsed.Seconds(), float64(after.TotalAlloc-before.TotalAlloc)/1024/1024)
}

func exactStreamingTopK(vectors [][]float32, norms []float32, query []float32, k int) []Hit {
	var qNorm float64
	for _, x := range query {
		qNorm += float64(x) * float64(x)
	}
	qNorm = math.Sqrt(qNorm)
	top := make([]Hit, 0, k)
	for i, v := range vectors {
		var dot float64
		for d, x := range v {
			dot += float64(x) * float64(query[d])
		}
		score := float32(dot / (float64(norms[i]) * qNorm))
		if len(top) < k || score > top[len(top)-1].Score {
			pos := sort.Search(len(top), func(j int) bool { return top[j].Score < score })
			top = append(top, Hit{})
			copy(top[pos+1:], top[pos:])
			top[pos] = Hit{Index: i, Score: score}
			if len(top) > k {
				top = top[:k]
			}
		}
	}
	return top
}
