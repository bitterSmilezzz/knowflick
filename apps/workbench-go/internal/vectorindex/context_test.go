package vectorindex

import (
	"context"
	"errors"
	"testing"
)

func TestBuildWithContextProgressAndMatchesBuild(t *testing.T) {
	vectors, _ := syntheticClusters(31, 4, 30, 8)
	var milestones [][2]int
	idx, err := BuildWithContext(context.Background(), vectors, Options{NList: 4, NProbe: 2, Iterations: 3, Seed: 7}, func(done, total int) {
		milestones = append(milestones, [2]int{done, total})
	})
	if err != nil {
		t.Fatalf("build with context: %v", err)
	}
	if len(milestones) != 5 || milestones[0] != [2]int{0, 4} || milestones[len(milestones)-1] != [2]int{4, 4} {
		t.Fatalf("progress milestones: %+v", milestones)
	}
	for i, item := range milestones {
		if item[0] != i || item[1] != 4 {
			t.Fatalf("milestone %d: %+v", i, item)
		}
	}
	baseline, err := Build(vectors, Options{NList: 4, NProbe: 2, Iterations: 3, Seed: 7})
	if err != nil {
		t.Fatalf("baseline build: %v", err)
	}
	hits, _ := idx.Search(vectors[0], 5)
	baseHits, _ := baseline.Search(vectors[0], 5)
	if len(hits) != len(baseHits) {
		t.Fatalf("hits length: %d vs %d", len(hits), len(baseHits))
	}
	for i := range hits {
		if hits[i] != baseHits[i] {
			t.Fatalf("deterministic mismatch at %d: %+v vs %+v", i, hits[i], baseHits[i])
		}
	}
}

func TestBuildWithContextCancellation(t *testing.T) {
	vectors, _ := syntheticClusters(41, 4, 20, 8)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	progressCalled := false
	if _, err := BuildWithContext(cancelled, vectors, Options{NList: 4}, func(int, int) { progressCalled = true }); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-cancelled build err: %v", err)
	}
	if progressCalled {
		t.Fatal("pre-cancelled build should not report progress")
	}
	ctx, cancelDuring := context.WithCancel(context.Background())
	calls := 0
	_, err := BuildWithContext(ctx, vectors, Options{NList: 4, NProbe: 2, Iterations: 5, Seed: 3}, func(done, total int) {
		calls++
		if done == 1 {
			cancelDuring()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-build cancel err: %v", err)
	}
	if calls != 2 {
		t.Fatalf("should stop after cancellation, calls=%d", calls)
	}
}
