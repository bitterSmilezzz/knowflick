package vectorindex

import (
	"math"
	"math/rand"
	"testing"
)

func TestExactSearchRanksByCosine(t *testing.T) {
	vectors := [][]float32{
		{1, 0},
		{0, 1},
		{0.9, 0.1},
	}
	hits, err := ExactSearch(vectors, []float32{1, 0}, 2)
	if err != nil {
		t.Fatalf("exact search: %v", err)
	}
	if len(hits) != 2 || hits[0].Index != 0 || hits[1].Index != 2 {
		t.Fatalf("unexpected exact hits: %+v", hits)
	}
	if math.Abs(float64(hits[0].Score)-1) > 1e-6 || hits[1].Score >= hits[0].Score {
		t.Fatalf("unexpected scores: %+v", hits)
	}
}

func TestBuildAndSearchValidation(t *testing.T) {
	if _, err := Build(nil, Options{}); err == nil {
		t.Fatal("empty dataset should fail")
	}
	if _, err := Build([][]float32{{}, {}}, Options{}); err == nil {
		t.Fatal("empty dimension should fail")
	}
	if _, err := Build([][]float32{{1, 0}, {1}}, Options{}); err == nil {
		t.Fatal("inconsistent dimensions should fail")
	}
	idx, err := Build([][]float32{{1, 0}, {0, 1}}, Options{NList: 1, NProbe: 1})
	if err != nil {
		t.Fatalf("build single cluster: %v", err)
	}
	if _, err := idx.Search([]float32{1, 0, 0}, 5); err == nil {
		t.Fatal("query dimension mismatch should fail")
	}
	if hits, err := idx.Search([]float32{1, 0}, 0); err != nil || len(hits) != 0 {
		t.Fatalf("zero limit should return empty: %+v %v", hits, err)
	}
	idx.SetNProbe(0)
	if idx.NProbe() != 1 {
		t.Fatalf("nprobe lower clamp: %d", idx.NProbe())
	}
	idx.SetNProbe(99)
	if idx.NProbe() != 1 {
		t.Fatalf("nprobe upper clamp: %d", idx.NProbe())
	}
}

func syntheticClusters(seed int64, clusters, perCluster, dim int) ([][]float32, [][]float32) {
	rng := rand.New(rand.NewSource(seed))
	centers := make([][]float32, clusters)
	for c := range centers {
		v := make([]float32, dim)
		for d := range v {
			v[d] = float32(rng.NormFloat64())
		}
		centers[c] = v
	}
	vectors := make([][]float32, 0, clusters*perCluster)
	for c := 0; c < clusters; c++ {
		for p := 0; p < perCluster; p++ {
			v := make([]float32, dim)
			for d := range v {
				v[d] = centers[c][d] + float32(rng.NormFloat64())*0.15
			}
			vectors = append(vectors, v)
		}
	}
	return vectors, centers
}

func TestIVFRecallAgainstExact(t *testing.T) {
	vectors, centers := syntheticClusters(42, 16, 120, 32)
	idx, err := Build(vectors, Options{NList: 16, NProbe: 8, Iterations: 6, Seed: 7})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if idx.Len() != len(vectors) || idx.NList() != 16 || idx.Dim() != 32 {
		t.Fatalf("index metadata: len=%d nlist=%d dim=%d", idx.Len(), idx.NList(), idx.Dim())
	}
	totalRecall := 0.0
	queries := 40
	for i := 0; i < queries; i++ {
		q := append([]float32(nil), centers[i%len(centers)]...)
		rng := rand.New(rand.NewSource(int64(1000 + i)))
		for d := range q {
			q[d] += float32(rng.NormFloat64()) * 0.1
		}
		exact, err := ExactSearch(vectors, q, 10)
		if err != nil {
			t.Fatalf("exact: %v", err)
		}
		approx, err := idx.Search(q, 10)
		if err != nil {
			t.Fatalf("approx: %v", err)
		}
		totalRecall += Recall(exact, approx)
	}
	average := totalRecall / float64(queries)
	if average < 0.9 {
		t.Fatalf("recall@10 too low: %.3f", average)
	}

	// 探测全部聚类时结果应与精确检索一致（最终打分使用原始向量，不受聚类量化影响）。
	idx.SetNProbe(16)
	exact, _ := ExactSearch(vectors, centers[0], 10)
	approx, _ := idx.Search(centers[0], 10)
	if got := Recall(exact, approx); got != 1 {
		t.Fatalf("full probe recall = %.3f, want 1", got)
	}
	if len(exact) != len(approx) {
		t.Fatalf("full probe len mismatch: %d vs %d", len(exact), len(approx))
	}
	for i := range exact {
		if exact[i].Index != approx[i].Index {
			t.Fatalf("full probe rank mismatch at %d: %+v vs %+v", i, exact[i], approx[i])
		}
	}
}

func TestBuildDeterministicWithSeed(t *testing.T) {
	vectors, centers := syntheticClusters(9, 6, 30, 12)
	opts := Options{NList: 6, NProbe: 3, Iterations: 4, Seed: 123}
	a, err := Build(vectors, opts)
	if err != nil {
		t.Fatalf("build a: %v", err)
	}
	b, err := Build(vectors, opts)
	if err != nil {
		t.Fatalf("build b: %v", err)
	}
	q := centers[2]
	hitsA, _ := a.Search(q, 5)
	hitsB, _ := b.Search(q, 5)
	if len(hitsA) != len(hitsB) {
		t.Fatalf("deterministic result len mismatch: %d vs %d", len(hitsA), len(hitsB))
	}
	for i := range hitsA {
		if hitsA[i] != hitsB[i] {
			t.Fatalf("deterministic result mismatch at %d: %+v vs %+v", i, hitsA[i], hitsB[i])
		}
	}
}

func TestZeroAndDuplicateVectors(t *testing.T) {
	vectors := [][]float32{
		{0, 0, 0},
		{1, 0, 0},
		{1, 0, 0},
		{0, 1, 0},
	}
	idx, err := Build(vectors, Options{NList: 2, NProbe: 2, Iterations: 3, Seed: 5})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	hits, err := idx.Search([]float32{1, 0, 0}, 3)
	if err != nil || len(hits) != 3 {
		t.Fatalf("search: %+v %v", hits, err)
	}
	if hits[0].Index != 1 && hits[0].Index != 2 {
		t.Fatalf("top hit should be duplicate vector: %+v", hits)
	}
	if hits[2].Score != 0 {
		t.Fatalf("zero/orthogonal vector score should be 0: %+v", hits)
	}
}

func syntheticLarge(n, dim int) [][]float32 {
	rng := rand.New(rand.NewSource(2026))
	vectors := make([][]float32, n)
	for i := range vectors {
		v := make([]float32, dim)
		for d := range v {
			v[d] = float32(rng.NormFloat64())
		}
		vectors[i] = v
	}
	return vectors
}

func BenchmarkExactSearch20k(b *testing.B) {
	vectors := syntheticLarge(20000, 64)
	query := vectors[0]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ExactSearch(vectors, query, 10); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkIVFSearch20k(b *testing.B) {
	vectors := syntheticLarge(20000, 64)
	idx, err := Build(vectors, Options{NList: 64, NProbe: 8, Iterations: 4, Seed: 7})
	if err != nil {
		b.Fatal(err)
	}
	query := vectors[0]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := idx.Search(query, 10); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuild20k(b *testing.B) {
	vectors := syntheticLarge(20000, 64)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Build(vectors, Options{NList: 64, NProbe: 8, Iterations: 4, Seed: int64(i + 1)}); err != nil {
			b.Fatal(err)
		}
	}
}
