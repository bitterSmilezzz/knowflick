package archive

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// 新的 document 条目必须能写进当前格式，读回也不被当成不支持的条目；
// 没有 document 条目的旧 v4 包仍照原样接受。
func TestSystemBackupAcceptsDocumentEntriesAndLegacyPackages(t *testing.T) {
	files := minimalV4(t)
	manifest, ok := files["manifest.json"]
	if !ok {
		t.Fatal("fixture missing manifest")
	}
	path := "media/document/backup-doc.pdf"
	payload := []byte("%PDF-1.7 exact \x00\xff bytes")
	files[path] = payload
	var parsed map[string]any
	if err := json.Unmarshal(manifest, &parsed); err != nil {
		t.Fatal(err)
	}
	mediaCount := 0
	for name := range files {
		if strings.HasPrefix(name, "media/") {
			mediaCount++
		}
	}
	parsed["stats"].(map[string]any)["media"] = float64(mediaCount)
	digest := sha256.Sum256(payload)
	parsed["checksums"].(map[string]any)[path] = "sha256:" + hex.EncodeToString(digest[:])
	encoded, err := json.Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	files["manifest.json"] = encoded
	backup, err := ReadSystemBackup(buildZip(t, files, nil))
	if err != nil {
		t.Fatalf("document entry rejected: %v", err)
	}
	if !bytes.Equal(backup.Media[path], payload) {
		t.Fatalf("document bytes changed: %q", backup.Media[path])
	}
	// 旧包：原样读回不带 document 条目的 v4 夹具。
	if _, err := ReadSystemBackup(buildZip(t, minimalV4(t), nil)); err != nil {
		t.Fatalf("legacy package rejected: %v", err)
	}
	// 写路径：当前格式必须接受 document 条目。
	var output bytes.Buffer
	snapshot := systemFixture()
	snapshot.Media = map[string][]byte{path: payload}
	if err := WriteSystemBackupV4(&output, snapshot, time.UnixMilli(1700000000000)); err != nil {
		t.Fatalf("document write rejected: %v", err)
	}
	written, err := ReadSystemBackup(output.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(written.Media[path], payload) {
		t.Fatalf("written document bytes changed: %q", written.Media[path])
	}
}
