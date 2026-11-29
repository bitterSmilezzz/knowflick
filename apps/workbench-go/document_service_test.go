package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func TestImportDocumentServiceGuardsAndCanonicalResult(t *testing.T) {
	service, _ := openFixtureLibrary(t)
	ctx := context.Background()
	payload := []byte("%PDF-1.7 service round trip")
	encoded := base64.StdEncoding.EncodeToString(payload)
	if _, err := service.ImportDocument(ctx, 1, "服务.pdf", "服务", "正文", "[]", encoded); err == nil || !strings.Contains(err.Error(), "只读") {
		t.Fatalf("read-only import: %v", err)
	}
	writable, err := service.EnableEditing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ImportDocument(ctx, writable.Generation-1, "服务.pdf", "服务", "正文", "[]", encoded); err == nil {
		t.Fatal("stale generation accepted a document import")
	}
	item, err := service.ImportDocument(ctx, writable.Generation, "服务.pdf", "服务", "正文", "[]", encoded)
	if err != nil {
		t.Fatal(err)
	}
	if item.SourceType != "document" || item.MediaPath == nil || item.MediaSizeBytes != int64(len(payload)) {
		t.Fatalf("canonical material: %+v", item)
	}
	var metadata map[string]string
	if err := json.Unmarshal([]byte(item.MetadataJSON), &metadata); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	if metadata["fileSha256"] != hex.EncodeToString(sum[:]) || metadata["fileName"] != "服务.pdf" || metadata["mime"] != "application/pdf" {
		t.Fatalf("metadata: %v", metadata)
	}
	read, err := service.ReadAttachment(ctx, writable.Generation, *item.MediaPath)
	if err != nil || read != encoded {
		t.Fatalf("original read back through the service: %v", err)
	}
	if _, err := service.ImportDocument(ctx, writable.Generation, "表格.xlsx", "表格", "正文", "[]", encoded); err == nil {
		t.Fatal("disallowed format accepted through the service")
	}
	if _, err := service.ImportDocument(ctx, writable.Generation, "服务.pdf", "服务", "正文", "[]", "不是 base64"); err == nil {
		t.Fatal("undecodable payload accepted")
	}
}
