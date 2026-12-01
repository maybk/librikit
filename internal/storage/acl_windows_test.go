//go:build windows

package storage

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsProtectedDACLAndBroadPermissionDetection(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "secrets.json")

	if err := WritePrivateFile(target, []byte(`{"p1":{"nonce":"n","ciphertext":"c"}}`+"\n")); err != nil {
		t.Fatalf("WritePrivateFile failed: %v", err)
	}
	h, err := openRegularHandleNoFollow(target, windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		t.Fatalf("openRegularHandleNoFollow failed: %v", err)
	}
	supportsACL := volumeSupportsPersistentACLs(h)
	_ = windows.CloseHandle(h)
	if !supportsACL {
		t.Skip("temporary volume does not support persistent NTFS ACLs")
	}

	if HasBroadPermissions(target) {
		t.Fatal("expected newly created private file not to have broad Windows ACLs")
	}
	if err := RestrictPrivateFile(dir); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("RestrictPrivateFile(dir) err = %v, want os.ErrInvalid", err)
	}

	// 1. 向目标文件注入 BUILTIN\Users 读权限，验证宽权限检测能够精确捕获。
	usersSID, err := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	if err != nil {
		t.Fatalf("CreateWellKnownSid(Users): %v", err)
	}
	var pinner runtime.Pinner
	defer pinner.Unpin()
	pinner.Pin(usersSID)
	sd, err := windows.GetNamedSecurityInfo(target, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("GetNamedSecurityInfo: %v", err)
	}
	oldDACL, _, err := sd.DACL()
	if err != nil {
		t.Fatalf("sd.DACL: %v", err)
	}
	broadDACL, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.FILE_GENERIC_READ,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_ALIAS,
			TrusteeValue: windows.TrusteeValueFromSID(usersSID),
		},
	}}, oldDACL)
	if err != nil {
		t.Fatalf("ACLFromEntries: %v", err)
	}
	if err := windows.SetNamedSecurityInfo(
		target,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, broadDACL, nil,
	); err != nil {
		t.Fatalf("SetNamedSecurityInfo(broad): %v", err)
	}
	if !HasBroadPermissions(target) {
		t.Fatal("expected file with BUILTIN\\Users read ACE to report broad permissions")
	}

	// 若当前环境支持创建符号链接，验证重解析点被拒绝且不篡改目标文件 ACL。
	linkPath := filepath.Join(dir, "link-secrets.json")
	if err := os.Symlink(target, linkPath); err == nil {
		if HasBroadPermissions(linkPath) {
			t.Fatal("expected symlink not to report broad Windows ACLs")
		}
		if err := RestrictPrivateFile(linkPath); !errors.Is(err, os.ErrInvalid) {
			t.Fatalf("RestrictPrivateFile(symlink) err = %v, want os.ErrInvalid", err)
		}
		if !HasBroadPermissions(target) {
			t.Fatal("RestrictPrivateFile(symlink) must not mutate symlink target ACL")
		}
	}

	// 2. 直接调用 RestrictPrivateFile 必须阻断继承并消除宽权限暴露。
	if err := RestrictPrivateFile(target); err != nil {
		t.Fatalf("RestrictPrivateFile failed: %v", err)
	}
	if HasBroadPermissions(target) {
		t.Fatal("expected HasBroadPermissions=false after RestrictPrivateFile")
	}
	sdAfter, err := windows.GetNamedSecurityInfo(target, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("GetNamedSecurityInfo after restrict: %v", err)
	}
	ctrl, _, err := sdAfter.Control()
	if err != nil {
		t.Fatalf("sd.Control: %v", err)
	}
	if (ctrl & windows.SE_DACL_PROTECTED) == 0 {
		t.Fatal("expected SE_DACL_PROTECTED to be set on restricted file")
	}

	// 3. 模拟从只读介质复制后带有只读属性与宽权限的目标文件，验证原子重写可覆盖并重新收紧 ACL。
	if err := windows.SetNamedSecurityInfo(
		target,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, broadDACL, nil,
	); err != nil {
		t.Fatalf("SetNamedSecurityInfo(re-broad): %v", err)
	}
	if err := os.Chmod(target, 0o400); err != nil {
		t.Fatalf("Chmod readonly: %v", err)
	}
	if err := WritePrivateFile(target, []byte(`{"p1":{"nonce":"n2","ciphertext":"c2"}}`+"\n")); err != nil {
		t.Fatalf("WritePrivateFile over readonly target failed: %v", err)
	}
	if HasBroadPermissions(target) {
		t.Fatal("expected re-saved private file ACL to be tightened back to trusted SIDs only")
	}

	// 4. 验证 EnsurePrivateDir 为目录应用可继承 Protected DACL，内部新建文件天然私有且无需逐文件 SetSecurityInfo。
	privDir := filepath.Join(dir, "private-books")
	if err := EnsurePrivateDir(privDir); err != nil {
		t.Fatalf("EnsurePrivateDir failed: %v", err)
	}
	if err := RestrictPrivateDir(target); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("RestrictPrivateDir(file) err = %v, want os.ErrInvalid", err)
	}
	child := filepath.Join(privDir, "chapter.txt")
	if err := os.WriteFile(child, []byte("inherited private chapter\n"), 0o600); err != nil {
		t.Fatalf("WriteFile inside EnsurePrivateDir: %v", err)
	}
	if HasBroadPermissions(child) {
		t.Fatal("expected file created inside EnsurePrivateDir to inherit non-broad Windows ACL")
	}

	// 5. 验证二次调用 RestrictPrivateDir 命中幂等快路径，且 MarkDataDirNoIndex 独立设置并幂等保留 FILE_ATTRIBUTE_NOT_CONTENT_INDEXED。
	dh, err := openRegularDirHandleNoFollow(privDir, windows.FILE_READ_ATTRIBUTES|windows.READ_CONTROL)
	if err != nil {
		t.Fatalf("openRegularDirHandleNoFollow: %v", err)
	}
	trusted, err := trustedPrivateSIDs()
	if err != nil {
		_ = windows.CloseHandle(dh)
		t.Fatalf("trustedPrivateSIDs: %v", err)
	}
	alreadyPrivate := isPrivateProtectedDir(dh, trusted)
	_ = windows.CloseHandle(dh)
	if !alreadyPrivate {
		t.Fatal("expected isPrivateProtectedDir=true after EnsurePrivateDir")
	}
	if err := RestrictPrivateDir(privDir); err != nil {
		t.Fatalf("second RestrictPrivateDir failed: %v", err)
	}
	if err := MarkDataDirNoIndex(privDir); err != nil {
		t.Fatalf("MarkDataDirNoIndex(first) failed: %v", err)
	}
	if err := MarkDataDirNoIndex(privDir); err != nil {
		t.Fatalf("MarkDataDirNoIndex(idempotent) failed: %v", err)
	}
	if err := MarkDataDirNoIndex(target); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("MarkDataDirNoIndex(file) err = %v, want os.ErrInvalid", err)
	}
	if err := MarkDataDirNoIndex(filepath.Join(dir, "missing-dir")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("MarkDataDirNoIndex(missing) err = %v, want os.ErrNotExist", err)
	}
	dirLink := filepath.Join(dir, "dir-link")
	if err := os.Symlink(privDir, dirLink); err == nil {
		if err := MarkDataDirNoIndex(dirLink); !errors.Is(err, os.ErrInvalid) {
			t.Fatalf("MarkDataDirNoIndex(symlink) err = %v, want os.ErrInvalid", err)
		}
	}
	pDir, err := windows.UTF16PtrFromString(privDir)
	if err != nil {
		t.Fatalf("UTF16PtrFromString: %v", err)
	}
	attrs, err := windows.GetFileAttributes(pDir)
	if err != nil {
		t.Fatalf("GetFileAttributes: %v", err)
	}
	if attrs&windows.FILE_ATTRIBUTE_NOT_CONTENT_INDEXED == 0 {
		t.Fatal("expected FILE_ATTRIBUTE_NOT_CONTENT_INDEXED after MarkDataDirNoIndex")
	}
	inheritedChild := filepath.Join(privDir, "chapter-noindex.txt")
	if err := os.WriteFile(inheritedChild, []byte("inherited no-index\n"), 0o600); err != nil {
		t.Fatalf("WriteFile inside no-index dir: %v", err)
	}
	pChild, err := windows.UTF16PtrFromString(inheritedChild)
	if err != nil {
		t.Fatalf("UTF16PtrFromString(child): %v", err)
	}
	childAttrs, err := windows.GetFileAttributes(pChild)
	if err != nil {
		t.Fatalf("GetFileAttributes(child): %v", err)
	}
	if childAttrs&windows.FILE_ATTRIBUTE_NOT_CONTENT_INDEXED == 0 {
		t.Fatal("expected newly created child file to inherit FILE_ATTRIBUTE_NOT_CONTENT_INDEXED")
	}
}
