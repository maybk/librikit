package update

import (
	"fmt"
	"slices"
	"strings"
)

func winJoin(dir, name string) string {
	trimmed := strings.TrimRight(strings.ReplaceAll(dir, "/", `\`), `\`)
	if trimmed == "" {
		return name
	}
	return trimmed + `\` + name
}

// cmdQuote 配合禁用延迟展开，保留 Windows 路径中的百分号和感叹号并剥离非法控制字符。
func cmdQuote(s string) string {
	sanitized := strings.NewReplacer("\r", "", "\n", "", `"`, "").Replace(s)
	return `"` + strings.ReplaceAll(sanitized, "%", "%%") + `"`
}

// buildWindowsFileUpdateVerified 先拷贝至管理员保护目录 *.new，再校验 SHA-256 并原子替换，失败按逆序恢复。
func buildWindowsFileUpdateVerified(stageDir, targetDir string, names []string, okFile, errFile string, expectedSums map[string]string) string {
	lines := []string{"@echo off", "setlocal DisableDelayedExpansion"}
	for i := range names {
		lines = append(lines,
			fmt.Sprintf("set staged_%d=0", i),
			fmt.Sprintf("set backed_%d=0", i),
			fmt.Sprintf("set installed_%d=0", i),
		)
	}
	for i, name := range names {
		dstNew := winJoin(targetDir, name+".new")
		lines = append(lines,
			fmt.Sprintf("set staged_%d=1", i),
			"copy /y "+cmdQuote(winJoin(stageDir, name))+" "+cmdQuote(dstNew)+" >nul || goto rollback",
		)
	}
	for _, name := range names {
		sum := strings.ToLower(strings.TrimSpace(expectedSums[name]))
		if sum == "" {
			continue
		}
		dstNew := cmdQuote(winJoin(targetDir, name+".new"))
		lines = append(lines,
			`"%SystemRoot%\System32\certutil.exe" -hashfile `+dstNew+` SHA256 | "%SystemRoot%\System32\findstr.exe" /i /l /x `+cmdQuote(sum)+` >nul || goto rollback`,
		)
	}
	for i, name := range names {
		dst := winJoin(targetDir, name)
		lines = append(lines,
			"if exist "+cmdQuote(dst)+" (",
			"if exist "+cmdQuote(dst+".old")+" del /f /q "+cmdQuote(dst+".old")+" || goto rollback",
			"move /y "+cmdQuote(dst)+" "+cmdQuote(dst+".old")+" >nul || goto rollback",
			fmt.Sprintf("set backed_%d=1", i),
			") else if exist "+cmdQuote(dst+".old")+" (",
			fmt.Sprintf("set backed_%d=1", i),
			")",
		)
	}
	for i, name := range names {
		dst := winJoin(targetDir, name)
		lines = append(lines,
			fmt.Sprintf("set installed_%d=1", i),
			"move /y "+cmdQuote(dst+".new")+" "+cmdQuote(dst)+" >nul || goto rollback",
			fmt.Sprintf("set staged_%d=0", i),
		)
	}
	lines = append(lines, "echo ok > "+cmdQuote(okFile), "exit /b 0", ":rollback")
	for i, name := range slices.Backward(names) {
		dst := winJoin(targetDir, name)
		lines = append(lines,
			fmt.Sprintf(`if "%%staged_%d%%"=="1" del /f /q %s >nul 2>&1`, i, cmdQuote(dst+".new")),
			fmt.Sprintf(`if "%%installed_%d%%"=="1" del /f /q %s >nul 2>&1`, i, cmdQuote(dst)),
			fmt.Sprintf(`if "%%backed_%d%%"=="1" move /y %s %s >nul`, i, cmdQuote(dst+".old"), cmdQuote(dst)),
		)
	}
	lines = append(lines, "echo fail > "+cmdQuote(errFile), "exit /b 1")
	return strings.Join(lines, "\r\n") + "\r\n"
}
