// Package vectorindex 提供向量检索的 PoC 实现：精确全量 cosine 基线与 IVF（k-means 聚类 + nprobe）近似索引。
// 目标是对照召回率与查询耗时，为 WP-04 的索引升级选型提供依据。
package vectorindex

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"sort"
)

type Hit struct {
	Index int     `json:"index"`
	Score float32 `json:"score"`
}

type Options struct {
	NList      int
	NProbe     int
	Iterations int
	Seed       int64
}

type Index struct {
	dim       int
	nlist     int
	nprobe    int
	vectors   [][]float32
	centroids [][]float32
	lists     [][]int
}

func normalize(v []float32) []float32 {
	out := make([]float32, len(v))
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return out
	}
	inv := float32(1 / math.Sqrt(sum))
	for i, x := range v {
		out[i] = x * inv
	}
	return out
}

func dot(a, b []float32) float32 {
	var sum float32
	for i := range a {
		sum += a[i] * b[i]
	}
	return sum
}

func distSq(a, b []float32) float64 {
	var sum float64
	for i := range a {
		d := float64(a[i] - b[i])
		sum += d * d
	}
	return sum
}

func clone(v []float32) []float32 {
	out := make([]float32, len(v))
	copy(out, v)
	return out
}

// Build 构建 IVF 索引。向量先单位化，余弦相似度即点积。
func Build(vectors [][]float32, opts Options) (*Index, error) {
	return BuildWithContext(context.Background(), vectors, opts, nil)
}

// BuildWithContext 与 Build 相同，但支持取消与进度回调（progress(done, total)）：
// 每次 k-means 迭代与最终倒排分配各推进一格，取消时返回 context 错误且不返回半成品索引。
func BuildWithContext(ctx context.Context, vectors [][]float32, opts Options, progress func(done, total int)) (*Index, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(vectors) == 0 {
		return nil, errors.New("向量索引需要至少一个向量")
	}
	dim := len(vectors[0])
	if dim == 0 {
		return nil, errors.New("向量维度不能为空")
	}
	for _, v := range vectors {
		if len(v) != dim {
			return nil, errors.New("向量维度不一致")
		}
	}
	nlist := opts.NList
	if nlist <= 0 {
		nlist = int(math.Sqrt(float64(len(vectors))))
		if nlist < 1 {
			nlist = 1
		}
	}
	if nlist > len(vectors) {
		nlist = len(vectors)
	}
	nprobe := opts.NProbe
	if nprobe <= 0 {
		nprobe = (nlist + 7) / 8
		if nprobe < 1 {
			nprobe = 1
		}
	}
	if nprobe > nlist {
		nprobe = nlist
	}
	iterations := opts.Iterations
	if iterations <= 0 {
		iterations = 8
	}
	seed := opts.Seed
	if seed == 0 {
		seed = 1
	}

	normalized := make([][]float32, len(vectors))
	for i, v := range vectors {
		normalized[i] = normalize(v)
	}
	totalSteps := iterations + 1
	report := func(done int) {
		if progress != nil {
			progress(done, totalSteps)
		}
	}
	report(0)
	rng := rand.New(rand.NewSource(seed))
	centroids := initCentroids(normalized, nlist, rng)
	assign := make([]int, len(normalized))
	for it := 0; it < iterations; it++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for i, v := range normalized {
			if i%1024 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			best := 0
			bestScore := dot(v, centroids[0])
			for c := 1; c < nlist; c++ {
				score := dot(v, centroids[c])
				if score > bestScore {
					bestScore = score
					best = c
				}
			}
			assign[i] = best
		}
		sums := make([][]float64, nlist)
		counts := make([]int, nlist)
		for c := 0; c < nlist; c++ {
			sums[c] = make([]float64, dim)
		}
		for i, v := range normalized {
			c := assign[i]
			counts[c]++
			for d, x := range v {
				sums[c][d] += float64(x)
			}
		}
		for c := 0; c < nlist; c++ {
			if counts[c] == 0 {
				continue
			}
			centroid := make([]float32, dim)
			for d := range centroid {
				centroid[d] = float32(sums[c][d] / float64(counts[c]))
			}
			centroids[c] = normalize(centroid)
		}
		report(it + 1)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// 最终分配以最后一版质心为准，构建倒排列表。
	for i, v := range normalized {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		best := 0
		bestScore := dot(v, centroids[0])
		for c := 1; c < nlist; c++ {
			score := dot(v, centroids[c])
			if score > bestScore {
				bestScore = score
				best = c
			}
		}
		assign[i] = best
	}
	lists := make([][]int, nlist)
	for i, c := range assign {
		lists[c] = append(lists[c], i)
	}
	report(totalSteps)
	return &Index{
		dim: dim, nlist: nlist, nprobe: nprobe, vectors: normalized,
		centroids: centroids, lists: lists,
	}, nil
}

func initCentroids(vectors [][]float32, nlist int, rng *rand.Rand) [][]float32 {
	centroids := make([][]float32, 0, nlist)
	first := rng.Intn(len(vectors))
	centroids = append(centroids, clone(vectors[first]))
	if nlist == 1 {
		return centroids
	}
	nearest := make([]float64, len(vectors))
	for i := range nearest {
		nearest[i] = math.Inf(1)
	}
	for len(centroids) < nlist {
		last := centroids[len(centroids)-1]
		total := 0.0
		for i, v := range vectors {
			d := distSq(v, last)
			if d < nearest[i] {
				nearest[i] = d
			}
			total += nearest[i]
		}
		pick := 0
		if total > 0 {
			target := rng.Float64() * total
			acc := 0.0
			for i, d := range nearest {
				acc += d
				if acc >= target {
					pick = i
					break
				}
			}
		} else {
			pick = rng.Intn(len(vectors))
		}
		centroids = append(centroids, clone(vectors[pick]))
	}
	return centroids
}

func (idx *Index) Dim() int    { return idx.dim }
func (idx *Index) Len() int    { return len(idx.vectors) }
func (idx *Index) NList() int  { return idx.nlist }
func (idx *Index) NProbe() int { return idx.nprobe }

// SetNProbe 调整查询探测的聚类数（1..nlist）。
func (idx *Index) SetNProbe(nprobe int) {
	if nprobe < 1 {
		nprobe = 1
	}
	if nprobe > idx.nlist {
		nprobe = idx.nlist
	}
	idx.nprobe = nprobe
}

// Search 在 nprobe 个最近聚类中检索 top limit。
func (idx *Index) Search(query []float32, limit int) ([]Hit, error) {
	if len(query) != idx.dim {
		return nil, errors.New("查询向量维度与索引不一致")
	}
	if limit <= 0 {
		return []Hit{}, nil
	}
	q := normalize(query)
	type clusterScore struct {
		c     int
		score float32
	}
	clusterScores := make([]clusterScore, idx.nlist)
	for c := 0; c < idx.nlist; c++ {
		clusterScores[c] = clusterScore{c: c, score: dot(q, idx.centroids[c])}
	}
	sort.Slice(clusterScores, func(i, j int) bool {
		if clusterScores[i].score != clusterScores[j].score {
			return clusterScores[i].score > clusterScores[j].score
		}
		return clusterScores[i].c < clusterScores[j].c
	})
	hits := make([]Hit, 0, 64)
	probe := idx.nprobe
	if probe > len(clusterScores) {
		probe = len(clusterScores)
	}
	for _, cs := range clusterScores[:probe] {
		for _, id := range idx.lists[cs.c] {
			hits = append(hits, Hit{Index: id, Score: dot(q, idx.vectors[id])})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Index < hits[j].Index
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

// ExactSearch 是暴力基线：对全部向量做 cosine（归一化后点积）并排序。
func ExactSearch(vectors [][]float32, query []float32, limit int) ([]Hit, error) {
	if len(vectors) == 0 {
		return []Hit{}, nil
	}
	dim := len(vectors[0])
	if len(query) != dim {
		return nil, errors.New("查询向量维度与向量集不一致")
	}
	q := normalize(query)
	hits := make([]Hit, 0, len(vectors))
	for i, raw := range vectors {
		v := normalize(raw)
		hits = append(hits, Hit{Index: i, Score: dot(q, v)})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Index < hits[j].Index
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

// Recall 计算近似结果相对精确结果（top-k）的召回率。
func Recall(exact, approx []Hit) float64 {
	if len(exact) == 0 {
		return 1
	}
	inApprox := make(map[int]bool, len(approx))
	for _, hit := range approx {
		inApprox[hit.Index] = true
	}
	found := 0
	for _, hit := range exact {
		if inApprox[hit.Index] {
			found++
		}
	}
	return float64(found) / float64(len(exact))
}
