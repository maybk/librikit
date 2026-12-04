package library

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

const (
	readingFileName = "reading.json"
	maxReadingBytes = 16 * 1024
)

// ReadingPosition 记录单本受管书籍最近一次阅读或校对停驻的章节与 0-based 视口首行锚点。
type ReadingPosition struct {
	ChapterID string `json:"chapterId"`
	Line      int    `json:"line"`
	UpdatedAt string `json:"updatedAt"`
}

// LoadReadingPosition 读取书籍的续读位置；文件不存在、损坏或内容非法时静默返回 nil，不阻断打开书籍。
func (m *Manager) LoadReadingPosition(bookID string) (*ReadingPosition, error) {
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	dir, err := m.bookDir(bookID)
	if err != nil {
		return nil, err
	}
	raw, err := storage.ReadRegularFileBounded(filepath.Join(dir, readingFileName), maxReadingBytes)
	if err != nil {
		// 文件不存在、损坏或超限时静默降级，避免续读断点阻断正常打开书籍。
		return nil, nil
	}
	var pos ReadingPosition
	if err := json.Unmarshal(storage.StripUTF8BOM(raw), &pos); err != nil {
		return nil, nil
	}
	chapterID, idErr := validateID(pos.ChapterID, "chapterId")
	if idErr != nil || pos.Line < 0 {
		return nil, nil
	}
	pos.ChapterID = chapterID
	return &pos, nil
}

// SaveReadingPosition 原子持久化单本书的续读位置（不递增书籍 Revision，不触发导出缓存失效）。
func (m *Manager) SaveReadingPosition(bookID, chapterID string, line int) (ReadingPosition, error) {
	validChapterID, err := validateID(chapterID, "chapterId")
	if err != nil {
		return ReadingPosition{}, err
	}
	if line < 0 {
		return ReadingPosition{}, apperr.New(apperr.CodeInvalidConfig, "reading line must not be negative")
	}
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return ReadingPosition{}, err
	}
	defer unlock()
	dir, err := m.bookDir(bookID)
	if err != nil {
		return ReadingPosition{}, err
	}
	if _, err := os.Lstat(filepath.Join(dir, manifestFileName)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ReadingPosition{}, apperr.New(apperr.CodeNotFound, "book not found").WithParam("bookId", bookID)
		}
		return ReadingPosition{}, apperr.Wrap(apperr.CodeInternal, "stat book manifest", err)
	}
	pos := ReadingPosition{
		ChapterID: validChapterID,
		Line:      line,
		UpdatedAt: m.nowRFC3339(),
	}
	if err := writeJSONPrivate(filepath.Join(dir, readingFileName), pos); err != nil {
		return ReadingPosition{}, apperr.Wrap(apperr.CodeInternal, "save reading position", err)
	}
	return pos, nil
}
