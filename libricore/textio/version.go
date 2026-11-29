package textio

import (
	"os"
	"time"

	"librikit/libricore"
)

// SourceVersion 记录打开或校验时采集的普通文件元信息快照。
type SourceVersion struct {
	Path         string    `json:"path"`
	Size         int64     `json:"size"`
	ModifiedTime time.Time `json:"modifiedTime"`
}

// CaptureSourceVersions 按输入顺序采集普通源文件的体积与修改时间快照。
func CaptureSourceVersions(paths []string) ([]SourceVersion, error) {
	versions := make([]SourceVersion, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, libricore.WrapError(libricore.CodeInputNotFound, "stat input file failed", err)
		}
		if info.IsDir() {
			return nil, libricore.NewError(libricore.CodeInputIsDirectory, "input path is a directory")
		}
		if !info.Mode().IsRegular() {
			return nil, libricore.NewError(libricore.CodeInputNotFound, "input is not a regular file")
		}
		versions = append(versions, SourceVersion{Path: path, Size: info.Size(), ModifiedTime: info.ModTime()})
	}
	return versions, nil
}

// CheckSourceVersions 校验源文件在采集后是否被替换、删除或修改。
func CheckSourceVersions(versions []SourceVersion) error {
	for _, version := range versions {
		info, err := os.Stat(version.Path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != version.Size || !info.ModTime().Equal(version.ModifiedTime) {
			return libricore.WrapError(libricore.CodeInputChanged, "source file changed after inspection", err)
		}
	}
	return nil
}
