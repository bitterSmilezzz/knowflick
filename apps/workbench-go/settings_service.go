package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	"knowflick.local/workbench-go/internal/creds"
	"knowflick.local/workbench-go/internal/libfiles"
)

// libraryDir 是当前资料库所在目录；设置、历史、凭据都落在这里。
func (s *PreviewService) libraryDir() (string, error) {
	if s.current == nil || s.path == "" {
		return "", errors.New("请重新打开资料库")
	}
	return filepath.Dir(s.path), nil
}

func (s *PreviewService) requireGeneration(generation int) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	return nil
}

// SaveSettings 写 settings.json（与桌面端同名同目录）。
func (s *PreviewService) SaveSettings(ctx context.Context, generation int, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	dir, err := s.libraryDir()
	if err != nil {
		return err
	}
	// **保留磁盘上当前的 window 节**（2026-12-14 修，独立审查发现的竞态）：
	// 前端用 encodeSettings 把「读到的整份 raw」展开再覆盖已知字段，所以它传来的
	// text 里带着**它读到那一刻**的 window。而窗口几何是 600ms 防抖异步落盘的
	// （saveWindowGeometry 走另一条路径、不持这把锁）。典型序列：
	// 用户拖动窗口（进入防抖）→ 立刻在设置页改主题并保存 → 前端带上旧的 window
	// 一起写回 → 刚拖好的位置被回滚。
	// 反过来更糟：saveWindowGeometry 稍后触发时，用它之前读到的旧 settings
	// 把用户刚保存的主题盖掉。
	// 这里做一半的修：写入前用**磁盘上的** window 节替换掉 text 里的那份，
	// 这样「设置保存」不会回滚窗口位置。另一半（几何写回覆盖设置）由
	// saveWindowGeometry 的读改写 + 本函数持锁共同缓解，彻底修需把锁注入到那边。
	merged, mergeErr := preserveWindowSection(dir, text)
	if mergeErr != nil {
		// 合并失败不该阻断保存：退化为原样写入，至少不比改之前更差。
		merged = text
	}
	return libfiles.SaveSettings(dir, merged)
}

// preserveWindowSection 用磁盘上 settings.json 的 window 节替换 incoming 里的那份。
//
// 只要任一侧解析不出 JSON 就原样返回 incoming——宁可写成旧语义，也不要因为
// 合并逻辑把用户的设置写坏。
func preserveWindowSection(dir, incoming string) (string, error) {
	var next map[string]json.RawMessage
	if err := json.Unmarshal([]byte(incoming), &next); err != nil {
		return incoming, err
	}
	text, err := libfiles.ReadOptional(filepath.Join(dir, "settings.json"))
	if err != nil || text == nil {
		return incoming, err
	}
	var current map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*text), &current); err != nil {
		return incoming, err
	}
	window, ok := current["window"]
	if !ok {
		return incoming, nil
	}
	next["window"] = window
	data, err := json.Marshal(next)
	if err != nil {
		return incoming, err
	}
	return string(data) + "\n", nil
}

// ReadSettings 读设置；没有文件返回空串。
func (s *PreviewService) ReadSettings(ctx context.Context, generation int) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	dir, err := s.libraryDir()
	if err != nil {
		return "", err
	}
	text, err := libfiles.ReadOptional(filepath.Join(dir, "settings.json"))
	if err != nil || text == nil {
		return "", err
	}
	return *text, nil
}

// BackfillMaterialFTS 为缺失全文索引的素材补建索引。
func (s *PreviewService) BackfillMaterialFTS(ctx context.Context, generation int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	return s.current.BackfillMaterialFTS(ctx)
}

// SaveSearchHistory 写搜索历史。
func (s *PreviewService) SaveSearchHistory(ctx context.Context, generation int, text string) error {
	if err := s.requireGeneration(generation); err != nil {
		return err
	}
	dir, err := s.libraryDir()
	if err != nil {
		return err
	}
	return libfiles.SaveSearchHistory(dir, text)
}

// ReadSearchHistory 读搜索历史；没有文件返回空串。
func (s *PreviewService) ReadSearchHistory(ctx context.Context, generation int) (string, error) {
	if err := s.requireGeneration(generation); err != nil {
		return "", err
	}
	dir, err := s.libraryDir()
	if err != nil {
		return "", err
	}
	text, err := libfiles.ReadOptional(filepath.Join(dir, "search_history.json"))
	if err != nil || text == nil {
		return "", err
	}
	return *text, nil
}

// SaveImportReport 写最近一次导入的转换报告。
func (s *PreviewService) SaveImportReport(ctx context.Context, generation int, text string) error {
	if err := s.requireGeneration(generation); err != nil {
		return err
	}
	dir, err := s.libraryDir()
	if err != nil {
		return err
	}
	return libfiles.SaveImportReport(dir, text)
}

// ReadImportReport 读导入报告；没有报告返回 nil（界面显示「无报告」）。
func (s *PreviewService) ReadImportReport(ctx context.Context, generation int) (*string, error) {
	if err := s.requireGeneration(generation); err != nil {
		return nil, err
	}
	dir, err := s.libraryDir()
	if err != nil {
		return nil, err
	}
	return libfiles.ReadImportReport(dir)
}

// ReadAPIKey 读 AI 接口密钥；没有文件返回空串，不报错。
func (s *PreviewService) ReadAPIKey(ctx context.Context, generation int) (string, error) {
	if err := s.requireGeneration(generation); err != nil {
		return "", err
	}
	dir, err := s.libraryDir()
	if err != nil {
		return "", err
	}
	return creds.Read(dir, creds.APIKeyFile)
}

// WriteAPIKey 写 AI 接口密钥：原子写并把文件收紧为仅属主可读写。
func (s *PreviewService) WriteAPIKey(ctx context.Context, generation int, value string) error {
	if err := s.requireGeneration(generation); err != nil {
		return err
	}
	dir, err := s.libraryDir()
	if err != nil {
		return err
	}
	return creds.WriteAPIKey(dir, value)
}

// LibrarySignature 是给轮询用的内容签名：关键文件指纹串联，改动会变。
func (s *PreviewService) LibrarySignature(ctx context.Context, generation int) (string, error) {
	if err := s.requireGeneration(generation); err != nil {
		return "", err
	}
	dir, err := s.libraryDir()
	if err != nil {
		return "", err
	}
	return libfiles.LibrarySignature(dir), nil
}
