package update

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// InstallMode 描述当前进程运行环境的自更新执行形态。
type InstallMode string

const (
	// InstallModeInPlace 表示可通过压缩包或镜像直接原地替换当前安装目录（macOS .app、Linux 可写目录、Windows 可写便携版）。
	InstallModeInPlace InstallMode = "in_place"
	// InstallModeWindowsInstaller 表示 Windows 官方 NSIS 安装版，应用内下载 setup.exe 后由安装程序被动升级。
	InstallModeWindowsInstaller InstallMode = "windows_installer"
	// InstallModeUnsupported 表示当前处于包管理器托管或只读受保护路径，仅提示更新并引导前往下载页。
	InstallModeUnsupported InstallMode = "unsupported"
)

// resolvePOSIXInstallMode 判定 macOS 与 Linux 下的安装形态。
func resolvePOSIXInstallMode(goos, exePath, appImageEnv, flatpakEnv string) InstallMode {
	cleaned := strings.TrimSpace(exePath)
	if cleaned == "" {
		return InstallModeUnsupported
	}
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "darwin":
		bundlePath, ok := ResolveMacAppBundlePath(cleaned)
		if !ok {
			return InstallModeUnsupported
		}
		norm := path.Clean(bundlePath)
		// 只读 DMG 挂载卷与 Gatekeeper App Translocation 路径不可原地覆盖。
		if strings.HasPrefix(norm, "/Volumes/") || strings.Contains(norm, "/AppTranslocation/") {
			return InstallModeUnsupported
		}
		return InstallModeInPlace
	case "linux":
		// AppImage 与 Flatpak 运行在只读容器/FUSE 挂载中，系统发行包目录归包管理器托管，均不支持按 tar.gz 原地替换。
		if strings.TrimSpace(appImageEnv) != "" || strings.TrimSpace(flatpakEnv) != "" {
			return InstallModeUnsupported
		}
		norm := path.Clean(strings.ReplaceAll(cleaned, `\`, "/"))
		for _, prefix := range []string{
			"/usr/bin/",
			"/bin/",
			"/sbin/",
			"/usr/sbin/",
			"/snap/",
			"/nix/store/",
			"/app/",
			"/home/linuxbrew/",
		} {
			if strings.HasPrefix(norm, prefix) {
				return InstallModeUnsupported
			}
		}
		return InstallModeInPlace
	default:
		return InstallModeUnsupported
	}
}

// windowsInstallProbe 以惰性回调封装 Windows 系统探测原语，保证运行期与跨平台单测共用同一套短路判定。
type windowsInstallProbe struct {
	scoopEnv               string
	scoopGlobalEnv         string
	hasScoopMarkerFiles    func() bool
	isUninstallExeRegular  func() bool
	readUninstallLocations func() []string
	isDirWritable          func() bool
}

// resolveWindowsInstallMode 按四级惰性短路判定 Windows 自更新形态：
// 1. Scoop 托管目录（路径、环境变量或标记文件）统一禁止应用内自更新；
// 2. 同目录存在常规非重解析文件 uninstall.exe 且与 64 位卸载注册表 InstallLocation 一致，判定为 NSIS 安装版；
// 3. 其余场景若目录对当前用户可写，判定为便携版原地更新；否则降级为手动下载提示。
func resolveWindowsInstallMode(exePath string, probe windowsInstallProbe) InstallMode {
	exeDir := windowsPathDir(exePath)
	if exeDir == "" {
		return InstallModeUnsupported
	}
	if isScoopManagedPath(exeDir, probe.scoopEnv, probe.scoopGlobalEnv) ||
		(probe.hasScoopMarkerFiles != nil && probe.hasScoopMarkerFiles()) {
		return InstallModeUnsupported
	}
	if probe.isUninstallExeRegular != nil && probe.isUninstallExeRegular() {
		var locations []string
		if probe.readUninstallLocations != nil {
			locations = probe.readUninstallLocations()
		}
		if matchesRegisteredWindowsDir(exeDir, locations) {
			return InstallModeWindowsInstaller
		}
	}
	if probe.isDirWritable != nil && probe.isDirWritable() {
		return InstallModeInPlace
	}
	return InstallModeUnsupported
}

func matchesRegisteredWindowsDir(exeDir string, registered []string) bool {
	want := normalizeWindowsPath(exeDir)
	if want == "" {
		return false
	}
	for _, raw := range registered {
		if norm := normalizeWindowsPath(raw); norm != "" && norm == want {
			return true
		}
	}
	return false
}

func isScoopManagedPath(exeDir, scoopEnv, scoopGlobalEnv string) bool {
	dir := normalizeWindowsPath(exeDir)
	if dir == "" {
		return false
	}
	if strings.Contains(dir, "/scoop/apps/") {
		return true
	}
	for _, envRoot := range []string{scoopEnv, scoopGlobalEnv} {
		root := normalizeWindowsPath(envRoot)
		if root == "" {
			continue
		}
		appsPrefix := strings.TrimRight(root, "/") + "/apps/"
		if strings.HasPrefix(dir, appsPrefix) {
			return true
		}
	}
	return false
}

func windowsPathDir(raw string) string {
	norm := normalizeWindowsPath(raw)
	if norm == "" {
		return ""
	}
	idx := strings.LastIndexByte(norm, '/')
	if idx <= 0 {
		return ""
	}
	if idx == 2 && norm[1] == ':' {
		return norm[:3]
	}
	return norm[:idx]
}

func stripWindowsExtendedPrefix(s string) string {
	switch {
	case len(s) >= 8 && strings.EqualFold(s[:8], `\\?\UNC\`):
		return `\\` + s[8:]
	case strings.HasPrefix(s, `\\?\`):
		return s[4:]
	case len(s) >= 8 && strings.EqualFold(s[:8], "//?/unc/"):
		return "//" + s[8:]
	case strings.HasPrefix(s, "//?/"):
		return s[4:]
	default:
		return s
	}
}

// normalizeWindowsPath 将任意 Windows 路径规范化为小写正斜杠形式，去除包裹引号、\\?\ 前缀与尾部斜杠。
func normalizeWindowsPath(raw string) string {
	s := strings.Trim(strings.TrimSpace(raw), `"`)
	if s == "" {
		return ""
	}
	s = stripWindowsExtendedPrefix(strings.ReplaceAll(s, `\`, "/"))

	var cleaned string
	if strings.HasPrefix(s, "//") {
		rest := strings.TrimLeft(s, "/")
		if rest == "" {
			return ""
		}
		cleaned = "//" + strings.TrimPrefix(path.Clean("/"+rest), "/")
	} else {
		cleaned = path.Clean(s)
	}
	if cleaned == "." {
		return ""
	}
	if len(cleaned) == 2 && cleaned[1] == ':' {
		cleaned += "/"
	} else if len(cleaned) > 3 || (len(cleaned) > 1 && cleaned[1] != ':') {
		cleaned = strings.TrimRight(cleaned, "/")
	}
	return strings.ToLower(cleaned)
}

// buildWindowsInstallerArgs 构造官方 NSIS 安装器被动升级命令行参数。
// 遵循 NSIS 规范：/D= 必须位于参数末尾且不带引号，支持包含空格的绝对安装路径。
func buildWindowsInstallerArgs(parentPID int, targetDir string) (string, error) {
	if parentPID <= 0 {
		return "", errors.New("invalid parent PID")
	}
	dir := strings.TrimSpace(targetDir)
	if dir == "" || strings.ContainsAny(dir, "\"\r\n\x00") {
		return "", errors.New("invalid target install directory")
	}
	dir = stripWindowsExtendedPrefix(strings.ReplaceAll(dir, "/", `\`))
	for len(dir) > 3 && strings.HasSuffix(dir, `\`) {
		dir = strings.TrimSuffix(dir, `\`)
	}
	isDriveAbs := len(dir) >= 3 &&
		((dir[0] >= 'a' && dir[0] <= 'z') || (dir[0] >= 'A' && dir[0] <= 'Z')) &&
		dir[1] == ':' && dir[2] == '\\'
	isUNCAbs := strings.HasPrefix(dir, `\\`) && len(dir) > 2
	if !isDriveAbs && !isUNCAbs {
		return "", errors.New("target install directory must be absolute")
	}
	return fmt.Sprintf("/UPDATE /P /WAITPID=%d /D=%s", parentPID, dir), nil
}
