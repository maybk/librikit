package library

import (
	"os"
	"path/filepath"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

// bookStage 管理受管书籍目录的临时暂存与原子发布/替换事务。
type bookStage struct {
	dir       string
	published bool
}

func (m *Manager) newBookStage(prefix string) (*bookStage, error) {
	if err := os.MkdirAll(m.booksDir, 0o700); err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "prepare books directory", err)
	}
	dir, err := os.MkdirTemp(m.booksDir, prefix)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "create book staging directory", err)
	}
	if err := ensureBookSubdirs(dir); err != nil {
		_ = os.RemoveAll(dir)
		return nil, apperr.Wrap(apperr.CodeInternal, "prepare book staging subdirectories", err)
	}
	return &bookStage{dir: dir}, nil
}

func (s *bookStage) cleanup() {
	if s != nil && !s.published && s.dir != "" {
		_ = os.RemoveAll(s.dir)
	}
}

func (s *bookStage) path(elems ...string) string {
	parts := make([]string, 0, len(elems)+1)
	parts = append(parts, s.dir)
	parts = append(parts, elems...)
	return filepath.Join(parts...)
}

func (s *bookStage) writeMetadata(manifest BookManifest, outline BookOutline) error {
	if err := writeJSONPrivate(filepath.Join(s.dir, outlineFileName), outline); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "write book outline", err)
	}
	if err := writeJSONPrivate(filepath.Join(s.dir, manifestFileName), manifest); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "write book manifest", err)
	}
	return nil
}

func (s *bookStage) publishNew(targetDir string) error {
	if err := os.Rename(s.dir, targetDir); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "publish book directory", err)
	}
	s.published = true
	return nil
}

func (s *bookStage) replaceExisting(targetDir string) error {
	tx, err := storage.NewDirectoryReplacement(s.dir, targetDir)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "prepare book directory replacement", err)
	}
	if err := tx.Commit(); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "commit book directory replacement", err)
	}
	s.published = true
	return nil
}
