package publish

import (
	"errors"
	"hash/fnv"
	"os"
	"path/filepath"
	"sync"
)

var outputDirLocks [64]sync.Mutex

func lockOutputDir(dir string) *sync.Mutex {
	h := fnv.New32a()
	_, _ = h.Write([]byte(normalizePathKey(dir)))
	return &outputDirLocks[h.Sum32()%uint32(len(outputDirLocks))]
}

// commitWithoutReplace 优先使用 os.Root.Link 实现跨进程原子不覆盖提交（支持 APFS / ext4 / NTFS 等主流卷）；
// 当目标文件系统不支持硬链接（如 exFAT / FAT32 外置盘或部分网络挂载卷）时，自动降级为同目录互斥锁 + Lstat + Rename。
func commitWithoutReplace(root *os.Root, finalDir, staged, dest string, linkFn func(*os.Root, string, string) error) error {
	if linkFn == nil {
		linkFn = (*os.Root).Link
	}
	err := linkFn(root, staged, dest)
	if err == nil {
		_ = root.Remove(staged)
		return nil
	}
	if errors.Is(err, os.ErrExist) {
		return os.ErrExist
	}
	if _, statErr := root.Lstat(dest); statErr == nil {
		return os.ErrExist
	}

	// 目标并不存在但硬链接失败，说明目标卷或策略不支持硬链接；退回同目录进程内互斥锁 + Rename 保障兼容性。
	mu := lockOutputDir(filepath.Join(finalDir, filepath.Dir(dest)))
	mu.Lock()
	defer mu.Unlock()

	if _, statErr := root.Lstat(dest); statErr == nil {
		return os.ErrExist
	}
	return root.Rename(staged, dest)
}
