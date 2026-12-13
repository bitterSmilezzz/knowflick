package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"knowflick.local/workbench-go/internal/errtext"
	"os"
	"path/filepath"
	"time"
)

// BackupCopyResult 是备份落盘结果（与前端 BackupCopyResult 同形）。
type BackupCopyResult struct {
	FileName string `json:"fileName"`
	SHA256   string `json:"sha256"`
	Bytes    int    `json:"bytes"`
	Sidecar  string `json:"sidecar"`
}

// CopyBackupToDirectory 把打包好的备份字节写到用户指定目录：
// 版本化文件名 knowflick-backup-YYYYMMDD-NN.kfbackup + SHA-256 sidecar。
// 明确是备份不是同步：一次性的完整快照。
func (s *PreviewService) CopyBackupToDirectory(ctx context.Context, targetDir, archiveB64 string) (BackupCopyResult, error) {
	archiveBytes, err := base64.StdEncoding.DecodeString(archiveB64)
	if err != nil {
		return BackupCopyResult{}, errors.New("备份字节无效，无法解码")
	}
	info, err := os.Stat(targetDir)
	if err != nil || !info.IsDir() {
		return BackupCopyResult{}, fmt.Errorf("目标目录不存在：%s", targetDir)
	}
	now := time.Now()
	date := now.Format("20060102")
	seq := 1
	for ; seq <= 99; seq++ {
		candidate := filepath.Join(targetDir, fmt.Sprintf("knowflick-backup-%s-%02d.kfbackup", date, seq))
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			break
		}
	}
	if seq > 99 {
		return BackupCopyResult{}, errors.New("同一天已备份 99 次——请先清理目标目录")
	}
	fileName := fmt.Sprintf("knowflick-backup-%s-%02d.kfbackup", date, seq)
	out := filepath.Join(targetDir, fileName)
	// **原子写**（2026-12-14 修，独立审查发现）：原来直接 os.WriteFile 到最终文件名，
	// 磁盘满 / 进程被杀 / 断电时会留下一个**叫完整名字的残缺 .kfbackup**，
	// 而 sidecar 还没写——用户按文件名判断「这是今天的备份」，实际打不开。
	// 仓里 card_export.go 早就是 CreateTemp + Sync + Rename，这里没对齐。
	// 先写临时文件再改名：改名是原子的，读者只会看到「不存在」或「完整」。
	tmp, err := os.CreateTemp(targetDir, ".knowflick-backup-*.tmp")
	if err != nil {
		return BackupCopyResult{}, errtext.Wrap("无法创建备份临时文件", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // 成功改名后这一步是空操作
	if _, err := tmp.Write(archiveBytes); err != nil {
		tmp.Close()
		return BackupCopyResult{}, errtext.Wrap("备份写入失败", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return BackupCopyResult{}, errtext.Wrap("备份没有写完整", err)
	}
	if err := tmp.Close(); err != nil {
		return BackupCopyResult{}, errtext.Wrap("备份没有写完整", err)
	}
	if err := os.Rename(tmpName, out); err != nil {
		return BackupCopyResult{}, errtext.Wrap("备份保存失败", err)
	}
	digest := sha256.Sum256(archiveBytes)
	hexDigest := hex.EncodeToString(digest[:])
	// SHA-256 sidecar：跨设备校验用（包内 FNV 校验和保持兼容）。
	sidecar := out + ".sha256"
	if err := os.WriteFile(sidecar, []byte(hexDigest+"  "+fileName+"\n"), 0o644); err != nil {
		return BackupCopyResult{}, errtext.Wrap("备份校验文件写入失败", err)
	}
	return BackupCopyResult{FileName: fileName, SHA256: hexDigest, Bytes: len(archiveBytes), Sidecar: sidecar}, nil
}
