package singleinstance

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestGuardBlocksSecondAcquire(t *testing.T) {
	dir := t.TempDir()
	first, err := Acquire(dir, "instance.lock")
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	defer first.Close()

	second, err := Acquire(dir, "instance.lock")
	if !errors.Is(err, ErrAlreadyRunning) {
		if second != nil {
			_ = second.Close()
		}
		t.Fatalf("second Acquire error = %v, want ErrAlreadyRunning", err)
	}
	if second != nil {
		t.Fatal("second Acquire returned a non-nil guard")
	}
}

func TestGuardCanReacquireAfterClose(t *testing.T) {
	dir := t.TempDir()
	name := "instance.lock"
	first, err := Acquire(dir, name)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Close 重复调用不应 panic 或报错。
	if err := first.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	second, err := Acquire(dir, name)
	if err != nil {
		t.Fatalf("re-Acquire after Close: %v", err)
	}
	defer second.Close()
	if got, want := second.Path(), filepath.Join(dir, name); got != want {
		t.Fatalf("Path() = %q, want %q", got, want)
	}
}

func TestGuardWritesPidForDiagnosis(t *testing.T) {
	dir := t.TempDir()
	g, err := Acquire(dir, "instance.lock")
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer g.Close()
	data, err := os.ReadFile(g.Path())
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", g.Path(), err)
	}
	if got, want := strings.TrimSpace(string(data)), strconv.Itoa(os.Getpid()); got != want {
		t.Fatalf("pid in lock file = %q, want %q", got, want)
	}
}

func TestGuardAllowsDifferentNames(t *testing.T) {
	dir := t.TempDir()
	a, err := Acquire(dir, "a.lock")
	if err != nil {
		t.Fatalf("Acquire(a): %v", err)
	}
	defer a.Close()
	b, err := Acquire(dir, "b.lock")
	if err != nil {
		t.Fatalf("Acquire(b) should not conflict with a.lock: %v", err)
	}
	defer b.Close()
}
