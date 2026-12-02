package task

import (
	"encoding/json/v2"
	"path/filepath"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore/pipeline"
)

const (
	bookSnapshotMetaFile = "snapshot.json"
	maxBookSnapshotBytes = 32 * 1024 * 1024
)

// WriteBookSnapshot 将冻结的受管书籍导出输入清单原子落盘到独立快照目录。
func WriteBookSnapshot(snapshotDir string, input pipeline.ChaptersInput) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "marshal book export snapshot", err)
	}
	if err := storage.WritePrivateFile(filepath.Join(snapshotDir, bookSnapshotMetaFile), append(raw, '\n')); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "write book export snapshot", err)
	}
	return nil
}

// ReadBookSnapshot 从快照目录读取冻结的受管书籍导出输入清单。
func ReadBookSnapshot(snapshotDir string) (pipeline.ChaptersInput, error) {
	raw, err := storage.ReadRegularFileBounded(filepath.Join(snapshotDir, bookSnapshotMetaFile), maxBookSnapshotBytes)
	if err != nil {
		return pipeline.ChaptersInput{}, err
	}
	var input pipeline.ChaptersInput
	if err := json.Unmarshal(storage.StripUTF8BOM(raw), &input); err != nil {
		return pipeline.ChaptersInput{}, apperr.Wrap(apperr.CodeInternal, "parse book export snapshot", err)
	}
	return input, nil
}

func cleanupBookSnapshotDir(rootDir, dir string) {
	if !isManagedSnapshotDir(rootDir, dir) {
		return
	}
	_ = storage.RemoveAllWithRetry(dir)
}
