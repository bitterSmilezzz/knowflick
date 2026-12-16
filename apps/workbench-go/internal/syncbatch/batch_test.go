package syncbatch

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestPackUnpackRoundTrip(t *testing.T) {
	entries := []Entry{
		{Name: "note-n2-r1.abcd", Data: []byte("second")},
		{Name: "note-n1-r1.efgh", Data: []byte("first")},
	}
	packed, manifest, err := Pack(entries, 5000)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	if manifest.Version != ManifestVersion || manifest.CreatedAt != 5000 || len(manifest.Entries) != 2 {
		t.Fatalf("manifest: %+v", manifest)
	}
	if manifest.Entries[0].Name != "note-n1-r1.efgh" || manifest.Entries[1].Name != "note-n2-r1.abcd" {
		t.Fatalf("manifest order: %+v", manifest.Entries)
	}
	again, _, err := Pack(entries, 5000)
	if err != nil || !bytes.Equal(packed, again) {
		t.Fatal("pack should be deterministic for same input/time")
	}
	got, gotManifest, err := Unpack(packed)
	if err != nil {
		t.Fatalf("unpack: %v", err)
	}
	if len(got) != 2 || got[0].Name != "note-n1-r1.efgh" || string(got[0].Data) != "first" || string(got[1].Data) != "second" {
		t.Fatalf("roundtrip entries: %+v", got)
	}
	if len(gotManifest.Entries) != 2 {
		t.Fatalf("roundtrip manifest: %+v", gotManifest)
	}
}

func TestPackRejectsBadInputs(t *testing.T) {
	for _, entries := range [][]Entry{
		nil,
		{{Name: "", Data: nil}},
		{{Name: "../evil", Data: []byte("x")}},
		{{Name: "a/b", Data: []byte("x")}},
		{{Name: "ok", Data: []byte("1")}, {Name: "ok", Data: []byte("2")}},
	} {
		if _, _, err := Pack(entries, 1); err == nil {
			t.Fatalf("expected pack error for %+v", entries)
		}
	}
}

func TestUnpackDetectsTamperingAndBadArchives(t *testing.T) {
	packed, _, err := Pack([]Entry{{Name: "a", Data: []byte("hello")}}, 1)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	if out, _, err := Unpack(packed); err != nil || len(out) != 1 {
		t.Fatalf("valid archive should unpack: %+v %v", out, err)
	}
	// 截断/垃圾数据。
	if _, _, err := Unpack(nil); err == nil {
		t.Fatal("empty should fail")
	}
	if _, _, err := Unpack([]byte("not zip")); err == nil {
		t.Fatal("garbage should fail")
	}
	// 手工构造清单与内容不匹配的 zip：复用 zip writer 但改动内容长度/哈希。
	badManifest := Manifest{Version: 1, Entries: []ManifestEntry{{Name: "a", Size: 5, SHA256: strings.Repeat("0", 64)}}}
	raw, _ := json.Marshal(badManifest)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeTestZip(t, zw, manifestEntryName, raw)
	writeTestZip(t, zw, entryPrefix+"a", []byte("hello"))
	_ = zw.Close()
	if _, _, err := Unpack(buf.Bytes()); err == nil {
		t.Fatal("hash mismatch should fail")
	}
}

func TestBuildBlobManifestAndMissing(t *testing.T) {
	shaA := strings.Repeat("a", 64)
	shaB := strings.Repeat("B", 64)
	manifest, err := BuildBlobManifest([]BlobRef{
		{SHA256: shaB, Size: 20, Mime: " audio/ogg "},
		{SHA256: strings.Repeat("a", 64), Size: 10},
		{SHA256: shaA, Size: 10},
	})
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if manifest.Version != ManifestVersion || len(manifest.Blobs) != 2 || manifest.Blobs[0].SHA256 != shaA || manifest.Blobs[1].SHA256 != strings.ToLower(shaB) {
		t.Fatalf("manifest content: %+v", manifest)
	}
	if manifest.Blobs[1].Mime != "audio/ogg" {
		t.Fatalf("mime trim: %+v", manifest.Blobs[1])
	}
	missing := MissingBlobs(manifest, func(sha string) bool { return sha == shaA })
	if len(missing) != 1 || missing[0].SHA256 != strings.ToLower(shaB) {
		t.Fatalf("missing: %+v", missing)
	}
	if all := MissingBlobs(manifest, nil); len(all) != 2 {
		t.Fatalf("nil remote should return all: %+v", all)
	}
	for _, bad := range [][]BlobRef{
		nil,
		{{SHA256: "short", Size: 1}},
		{{SHA256: strings.Repeat("a", 64), Size: -1}},
		{{SHA256: shaA, Size: 1}, {SHA256: shaA, Size: 2}},
	} {
		if _, err := BuildBlobManifest(bad); err == nil {
			t.Fatalf("expected error for %+v", bad)
		}
	}
}

func writeTestZip(t *testing.T, zw *zip.Writer, name string, data []byte) {
	t.Helper()
	entry, err := zw.Create(name)
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := io.Copy(entry, bytes.NewReader(data)); err != nil {
		t.Fatalf("zip write: %v", err)
	}
}

func TestSplitAndReassembleBlob(t *testing.T) {
	data := []byte("0123456789abcdefghij")
	chunks, err := SplitBlob(data, 6)
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	if len(chunks) != 4 || chunks[0].Index != 0 || chunks[0].Offset != 0 || chunks[0].Length != 6 ||
		chunks[1].Offset != 6 || chunks[3].Offset != 18 || chunks[3].Length != 2 {
		t.Fatalf("chunks: %+v", chunks)
	}
	parts := make([]ChunkData, 0, len(chunks))
	for _, chunk := range chunks {
		parts = append(parts, ChunkData{Chunk: chunk, Data: data[chunk.Offset : chunk.Offset+chunk.Length]})
	}
	// 乱序传入也能重组。
	parts[0], parts[2] = parts[2], parts[0]
	out, err := ReassembleBlob(int64(len(data)), parts)
	if err != nil || string(out) != string(data) {
		t.Fatalf("reassemble: %q %v", out, err)
	}
	// 篡改分块数据 → 校验失败。
	tampered := append([]ChunkData(nil), parts...)
	badData := append([]byte(nil), tampered[1].Data...)
	badData[0] = 'X'
	tampered[1] = ChunkData{Chunk: tampered[1].Chunk, Data: badData}
	if _, err := ReassembleBlob(int64(len(data)), tampered); err == nil {
		t.Fatal("tampered chunk should fail")
	}
	// 缺块/偏移断裂/总大小不符。
	if _, err := ReassembleBlob(int64(len(data)), parts[:len(parts)-1]); err == nil {
		t.Fatal("missing chunk should fail")
	}
	if _, err := ReassembleBlob(int64(len(data))+1, parts); err == nil {
		t.Fatal("total size mismatch should fail")
	}
	for _, bad := range []int{0, -1, MaxChunkSize + 1} {
		if bad == 0 {
			if _, err := SplitBlob(nil, 0); err == nil {
				t.Fatal("empty data should fail")
			}
			continue
		}
		if _, err := SplitBlob([]byte("x"), bad); err == nil {
			t.Fatalf("invalid chunk size %d should fail", bad)
		}
	}
}
