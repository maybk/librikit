package service

import (
	"strings"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/merge"
)

// guardExternalPath 拒绝外部导入、预览或导出路径落入应用内部受管数据目录（含符号链接与悬空链接逃逸）。
func (s *Service) guardExternalPath(rawPath string) error {
	root := strings.TrimSpace(s.rootDir)
	target := strings.TrimSpace(rawPath)
	if root == "" || target == "" {
		return nil
	}
	inside, err := storage.IsWithinDir(root, target)
	if err != nil {
		return apperr.WrapWithReason(
			apperr.CodeInvalidConfig,
			apperr.ReasonPathInsideDataDir,
			"cannot verify external path boundary",
			err,
		)
	}
	if inside {
		return apperr.NewWithReason(
			apperr.CodeInvalidConfig,
			apperr.ReasonPathInsideDataDir,
			"external path cannot be inside managed data directory",
		)
	}
	return nil
}

func (s *Service) guardExternalPaths(paths []string) error {
	for _, p := range paths {
		if err := s.guardExternalPath(p); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) guardScannedFiles(files []merge.ScannedFile) error {
	for _, f := range files {
		if err := s.guardExternalPath(f.Path); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) guardOutputLocation(loc libricore.OutputLocation) error {
	if loc.Mode != libricore.OutputLocationCustom {
		return nil
	}
	return s.guardExternalPath(loc.Path)
}

func (s *Service) isInsideDataDir(rawPath string) bool {
	root := strings.TrimSpace(s.rootDir)
	target := strings.TrimSpace(rawPath)
	if root == "" || target == "" {
		return false
	}
	inside, err := storage.IsWithinDir(root, target)
	return err != nil || inside
}
