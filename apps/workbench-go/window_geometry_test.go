package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"knowflick.local/workbench-go/internal/libfiles"
)

// 主屏工作区：0,0 起，1440x900（留出菜单栏与 Dock 后的典型值）。
var testPrimary = application.Rect{X: 0, Y: 0, Width: 1440, Height: 900}

func TestResolveWindowBounds(t *testing.T) {
	fallback := application.Rect{X: 0, Y: 0, Width: 1080, Height: 720}
	screens := []application.Rect{testPrimary}

	t.Run("没有保存值用默认", func(t *testing.T) {
		if got := resolveWindowBounds(nil, screens, testPrimary, fallback); got != fallback {
			t.Fatalf("got %+v, want %+v", got, fallback)
		}
	})

	t.Run("全零保存值是无效几何，回退默认居中", func(t *testing.T) {
		saved := &windowGeometry{}
		if got := resolveWindowBounds(saved, screens, testPrimary, fallback); got != fallback {
			t.Fatalf("全零窗口几何被当成了已保存：got %+v, want fallback %+v", got, fallback)
		}
	})

	t.Run("只有宽或高为 0 也当没保存", func(t *testing.T) {
		for _, saved := range []*windowGeometry{
			{X: 100, Y: 80, Width: 0, Height: 800},
			{X: 100, Y: 80, Width: 1200, Height: 0},
		} {
			if got := resolveWindowBounds(saved, screens, testPrimary, fallback); got != fallback {
				t.Fatalf("零尺寸的保存值应回退默认居中：got %+v", got)
			}
		}
	})

	t.Run("读不到屏幕用默认", func(t *testing.T) {
		saved := &windowGeometry{X: 100, Y: 80, Width: 1200, Height: 800}
		if got := resolveWindowBounds(saved, nil, testPrimary, fallback); got != fallback {
			t.Fatalf("got %+v, want %+v", got, fallback)
		}
	})

	t.Run("仍在屏幕内原样恢复", func(t *testing.T) {
		saved := &windowGeometry{X: 100, Y: 80, Width: 1200, Height: 800}
		if got := resolveWindowBounds(saved, screens, testPrimary, fallback); got != (application.Rect{X: 100, Y: 80, Width: 1200, Height: 800}) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("比最小尺寸更小要抬到最小", func(t *testing.T) {
		saved := &windowGeometry{X: 40, Y: 30, Width: 120, Height: 90}
		got := resolveWindowBounds(saved, screens, testPrimary, fallback)
		if got.Width != windowMinWidth || got.Height != windowMinHeight {
			t.Fatalf("尺寸没有抬到最小: %+v", got)
		}
		if got.X != 40 || got.Y != 30 {
			t.Fatalf("位置不该动: %+v", got)
		}
	})

	t.Run("比屏幕更大要夹到屏幕", func(t *testing.T) {
		saved := &windowGeometry{X: 0, Y: 0, Width: 3000, Height: 2000}
		got := resolveWindowBounds(saved, screens, testPrimary, fallback)
		if got.Width != testPrimary.Width || got.Height != testPrimary.Height {
			t.Fatalf("尺寸没有夹到屏幕: %+v", got)
		}
	})

	t.Run("完全在屏幕外要回主屏居中", func(t *testing.T) {
		saved := &windowGeometry{X: 5000, Y: 400, Width: 1200, Height: 800}
		got := resolveWindowBounds(saved, screens, testPrimary, fallback)
		if want := (application.Rect{X: (1440 - 1200) / 2, Y: (900 - 800) / 2, Width: 1200, Height: 800}); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("只露一条边也要回主屏居中", func(t *testing.T) {
		// 与主屏在 x 方向只重叠 20px，够不到标题栏。
		saved := &windowGeometry{X: 1420, Y: 100, Width: 1200, Height: 800}
		got := resolveWindowBounds(saved, screens, testPrimary, fallback)
		if got.X == saved.X && got.Y == saved.Y {
			t.Fatalf("窗口只露 20px 也算恢复，用户会以为窗口丢了: %+v", got)
		}
	})
}

// P2-2「启动窗口居中」：没有保存过几何时按主屏工作区居中。
func TestCenteredBounds(t *testing.T) {
	primary := application.Rect{X: 0, Y: 0, Width: 1440, Height: 900}
	got := centeredBounds(primary, 900, 600)
	if want := (application.Rect{X: 270, Y: 150, Width: 900, Height: 600}); got != want {
		t.Fatalf("居中结果 = %+v，期望 %+v", got, want)
	}
	// 屏幕还没就绪时退回原点，不产生负坐标。
	if got := centeredBounds(application.Rect{}, 1080, 720); got.X != 0 || got.Y != 0 {
		t.Fatalf("屏幕未知时应退回原点，实际 %+v", got)
	}
}

func TestSaveWindowGeometryKeepsOtherSections(t *testing.T) {
	dir := t.TempDir()
	if err := libfiles.SaveSettings(dir, `{"paperTheme":"dark","sync":{"username":"demo"}}`); err != nil {
		t.Fatalf("写入初始设置: %v", err)
	}
	if err := saveWindowGeometry(dir, windowGeometry{X: 120, Y: 90, Width: 1100, Height: 700, Maximised: true}); err != nil {
		t.Fatalf("保存窗口几何: %v", err)
	}

	text, err := libfiles.ReadOptional(filepath.Join(dir, "settings.json"))
	if err != nil || text == nil {
		t.Fatalf("读回设置: %v", err)
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*text), &sections); err != nil {
		t.Fatalf("解析设置: %v", err)
	}
	for _, key := range []string{"paperTheme", "sync", "window"} {
		if _, ok := sections[key]; !ok {
			t.Fatalf("写窗口几何把 %q 冲掉了: %s", key, *text)
		}
	}

	loaded := loadWindowGeometry(dir)
	if loaded == nil {
		t.Fatal("读不回刚写的窗口几何")
	}
	if *loaded != (windowGeometry{X: 120, Y: 90, Width: 1100, Height: 700, Maximised: true}) {
		t.Fatalf("往返不一致: %+v", *loaded)
	}
}

// 设置文件坏了就放弃写入：整份重写会把用户其余设置一起抹掉。
func TestSaveWindowGeometryRefusesCorruptSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte("{ this is not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveWindowGeometry(dir, windowGeometry{Width: 1000, Height: 600}); err == nil {
		t.Fatal("设置文件解析不出来时应该报错，而不是整份重写")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "{ this is not json" {
		t.Fatalf("坏掉的设置文件被改写了: %s", raw)
	}
}
