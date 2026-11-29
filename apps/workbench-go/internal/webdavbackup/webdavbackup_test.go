package webdavbackup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUploadFallsBackAndWritesSidecar(t *testing.T) {
	archive := []byte("kfbackup payload")
	digest := sha256.Sum256(archive)
	hash := hex.EncodeToString(digest[:])
	var paths []string
	bodies := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method: %s", r.Method)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "demo" || pass != "fixture" {
			w.WriteHeader(401)
			return
		}
		body := make([]byte, r.ContentLength)
		if _, err := r.Body.Read(body); err != nil && err.Error() != "EOF" {
			t.Fatal(err)
		}
		paths = append(paths, r.URL.Path)
		bodies[r.URL.Path] = string(body)
		if strings.HasSuffix(r.URL.Path, ".kfbackup") && len(paths) == 1 {
			w.WriteHeader(412)
			return
		}
		if r.Header.Get("Content-Type") == "" {
			t.Errorf("missing content type")
		}
		w.WriteHeader(201)
	}))
	defer server.Close()
	result, err := Upload(context.Background(), server.URL+"/", "demo", "fixture", archive, time.UnixMilli(1700000000000), false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Bytes != len(archive) || result.SHA256 != hash {
		t.Fatalf("receipt: %+v", result)
	}
	if !strings.HasSuffix(result.FileName, "-01.kfbackup") || len(paths) != 3 {
		t.Fatalf("fallback failed: %v %s", paths, result.FileName)
	}
	sidecar := bodies["/"+result.FileName+".sha256"]
	if sidecar != hash+"  "+result.FileName+"\n" {
		t.Fatalf("sidecar: %q", sidecar)
	}
	if bodies["/"+result.FileName] != string(archive) {
		t.Fatal("archive bytes changed")
	}
	encoded, err := json.Marshal(result)
	if err != nil || !strings.Contains(string(encoded), "fileName") {
		t.Fatalf("receipt json: %s %v", encoded, err)
	}
}

func TestUploadRejectsOtherStatuses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500); fmt.Fprint(w, "boom") }))
	defer server.Close()
	if _, err := Upload(context.Background(), server.URL, "", "", []byte("x"), time.Now(), false); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("unexpected result: %v", err)
	}
}

// TestUploadEncryptedUsesEncSuffix 加密上传的对象名带 .enc，内容是密文。
//
// 为什么要有这条：密文不是 zip——还叫 .kfbackup 的话，恢复入口会直接当备份包解开，
// 报出来的是「不是有效的备份包」而不是「需要口令」，用户会以为是文件坏了。
func TestUploadEncryptedUsesEncSuffix(t *testing.T) {
	archive := []byte("kfbackup payload")
	var paths []string
	bodies := map[string][]byte{}
	contentTypes := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, r.ContentLength)
		if _, err := r.Body.Read(body); err != nil && err.Error() != "EOF" {
			t.Fatal(err)
		}
		paths = append(paths, r.URL.Path)
		bodies[r.URL.Path] = body
		contentTypes[r.URL.Path] = r.Header.Get("Content-Type")
		w.WriteHeader(201)
	}))
	defer server.Close()
	result, err := Upload(context.Background(), server.URL+"/", "demo", "fixture", archive, time.UnixMilli(1700000000000), true)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Encrypted {
		t.Fatalf("receipt should report encryption: %+v", result)
	}
	if !strings.HasSuffix(result.FileName, ".kfbackup.enc") {
		t.Fatalf("file name should mark encryption: %s", result.FileName)
	}
	if len(paths) != 2 || paths[0] != "/"+result.FileName || paths[1] != "/"+result.FileName+".sha256" {
		t.Fatalf("uploaded paths: %v", paths)
	}
	if contentTypes["/"+result.FileName] != "application/octet-stream" {
		t.Fatalf("content type: %s", contentTypes["/"+result.FileName])
	}
	if string(bodies["/"+result.FileName]) != string(archive) {
		t.Fatal("payload bytes changed")
	}
}
