//go:build !windows

package storage

import "os"

// RestrictPrivateFile 以不跟随符号链接的句柄将类 Unix 常规文件权限收紧至 0600。
func RestrictPrivateFile(path string) error {
	f, _, err := OpenRegularFileNoFollow(path)
	if err != nil {
		return err
	}
	chmodErr := f.Chmod(0o600)
	closeErr := f.Close()
	if chmodErr != nil {
		return chmodErr
	}
	return closeErr
}

// RestrictPrivateDir 以防符号链接替换的句柄方式将类 Unix 常规目录权限幂等收紧至 0700，
// 拒绝普通文件与符号链接，避免篡改符号链接指向的目标目录。
func RestrictPrivateDir(path string) error {
	linfo, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if linfo.Mode()&os.ModeSymlink != 0 || !linfo.IsDir() {
		return &os.PathError{Op: "open", Path: path, Err: os.ErrInvalid}
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	finfo, statErr := f.Stat()
	if statErr != nil {
		_ = f.Close()
		return statErr
	}
	if !os.SameFile(linfo, finfo) || !finfo.IsDir() {
		_ = f.Close()
		return &os.PathError{Op: "open", Path: path, Err: os.ErrInvalid}
	}
	var chmodErr error
	if finfo.Mode().Perm() != 0o700 {
		chmodErr = f.Chmod(0o700)
	}
	closeErr := f.Close()
	if chmodErr != nil {
		return chmodErr
	}
	return closeErr
}

// HasBroadPermissions 检查类 Unix 常规私有文件是否向当前用户以外的主体暴露了读写执行权限。
func HasBroadPermissions(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false
	}
	return (info.Mode().Perm() & 0o077) != 0
}
