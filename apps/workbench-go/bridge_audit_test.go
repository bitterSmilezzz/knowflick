package main

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/library"
)

func TestSaveMediaCaptureRejectsReadOnlyLibrary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	created, err := library.Create(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := created.Close(); err != nil {
		t.Fatal(err)
	}

	service := &PreviewService{initialPath: path, initialWritable: false}
	t.Cleanup(func() { _ = service.ServiceShutdown() })
	opened, err := service.OpenInitialLibrary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	payload := base64.StdEncoding.EncodeToString([]byte("hello"))
	if _, err := service.SaveMediaCapture(context.Background(), opened.Generation, "image", "image/png", payload); err == nil {
		t.Fatal("expected read-only SaveMediaCapture to fail")
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "media")); err == nil && len(entries) > 0 {
		t.Fatalf("read-only library should not write media files: %+v", entries)
	}
}

func TestListProjectMemberIndexReturnsActivePairs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	if err := library.BuildFixtureLibrary(t.Context(), path); err != nil {
		t.Fatal(err)
	}

	service := &PreviewService{initialPath: path, initialWritable: true}
	t.Cleanup(func() { _ = service.ServiceShutdown() })
	opened, err := service.OpenInitialLibrary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	pairs, err := service.ListProjectMemberIndex(context.Background(), opened.Generation)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) == 0 {
		t.Fatalf("expected non-empty project member index pairs from fixture")
	}
	for _, pair := range pairs {
		if pair[0] == "" || pair[1] == "" {
			t.Fatalf("invalid member index pair: %+v", pair)
		}
	}
}
