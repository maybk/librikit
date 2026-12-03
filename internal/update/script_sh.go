package update

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

// buildPOSIXFileUpdateVerified 先将暂存文件拷贝至受 root 保护的 targetDir/*.new，再对受保护文件校验 SHA-256，最后原子替换。
func buildPOSIXFileUpdateVerified(stageDir, targetDir string, names []string, installBin string, expectedSums map[string]string) string {
	lines := []string{"set -eu"}
	for i := range names {
		lines = append(lines, fmt.Sprintf("staged_%d=0; backed_%d=0; installed_%d=0", i, i, i))
	}
	lines = append(lines, "rollback() {", "status=$?", "trap - EXIT HUP INT TERM", "if [ \"$status\" -ne 0 ]; then")
	for i, name := range slices.Backward(names) {
		dst := path.Join(targetDir, name)
		lines = append(lines,
			fmt.Sprintf("if [ \"$staged_%d\" -eq 1 ]; then rm -f %s || status=1; fi", i, shellQuote(dst+".new")),
			fmt.Sprintf("if [ \"$installed_%d\" -eq 1 ]; then rm -f %s || status=1; fi", i, shellQuote(dst)),
			fmt.Sprintf("if [ \"$backed_%d\" -eq 1 ]; then mv -f %s %s || status=1; fi", i, shellQuote(dst+".old"), shellQuote(dst)))
	}
	lines = append(lines, "fi", "exit \"$status\"", "}", "trap rollback EXIT", "trap 'exit 1' HUP INT TERM")
	// 1. Copy staged binaries into root-protected targetDir/<name>.new first so non-privileged processes cannot swap them.
	for i, name := range names {
		dstNew := path.Join(targetDir, name+".new")
		lines = append(lines,
			fmt.Sprintf("staged_%d=1", i),
			shellQuote(installBin)+" -m 0755 "+shellQuote(path.Join(stageDir, name))+" "+shellQuote(dstNew),
		)
	}
	// 2. Verify SHA-256 directly on the root-protected targetDir/<name>.new copies before touching existing binaries.
	for _, name := range names {
		sum := strings.ToLower(strings.TrimSpace(expectedSums[name]))
		if sum == "" {
			continue
		}
		dstNewQ := shellQuote(path.Join(targetDir, name+".new"))
		lines = append(lines,
			fmt.Sprintf("actual=$(/usr/bin/sha256sum %s 2>/dev/null || /bin/sha256sum %s) || exit 1", dstNewQ, dstNewQ),
			fmt.Sprintf("actual=${actual%%%% *}; actual=${actual#\\\\}; [ \"$actual\" = %s ] || exit 1", shellQuote(sum)),
		)
	}
	// 3. Back up originals and atomically commit verified *.new files.
	for i, name := range names {
		dst := path.Join(targetDir, name)
		dstQ := shellQuote(dst)
		oldQ := shellQuote(dst + ".old")
		lines = append(lines,
			fmt.Sprintf("if [ -e %s ]; then rm -f %s; mv %s %s; backed_%d=1; elif [ -e %s ]; then backed_%d=1; fi", dstQ, oldQ, dstQ, oldQ, i, oldQ, i))
	}
	for i, name := range names {
		dst := path.Join(targetDir, name)
		lines = append(lines,
			fmt.Sprintf("installed_%d=1", i),
			"mv -f "+shellQuote(dst+".new")+" "+shellQuote(dst),
			fmt.Sprintf("staged_%d=0", i),
		)
	}
	lines = append(lines, "trap - EXIT HUP INT TERM")
	for _, name := range names {
		oldQ := shellQuote(path.Join(targetDir, name+".old"))
		lines = append(lines, "rm -f "+oldQ+" || true")
	}
	return strings.Join(lines, "\n")
}

func buildMacElevatedUpdateVerified(srcAppPath, dstAppPath, backupPath string, expectedSums map[string]string) string {
	srcQ := shellQuote(srcAppPath)
	dstQ := shellQuote(dstAppPath)
	stageDst := dstAppPath + ".new"
	stageQ := shellQuote(stageDst)
	bakQ := shellQuote(backupPath)
	lines := []string{
		"set -eu",
		"backed=0; installed=0",
		"rollback() {",
		"  status=$?",
		"  trap - EXIT HUP INT TERM",
		"  if [ \"$status\" -ne 0 ]; then",
		"    /bin/rm -rf " + stageQ,
		"    if [ \"$installed\" -eq 1 ]; then /bin/rm -rf " + dstQ + " || status=1; fi",
		"    if [ \"$backed\" -eq 1 ]; then /bin/mv -f " + bakQ + " " + dstQ + " || status=1; fi",
		"  fi",
		"  exit \"$status\"",
		"}",
		"trap rollback EXIT",
		"trap 'exit 1' HUP INT TERM",
		"/bin/rm -rf " + stageQ,
		"/usr/bin/ditto " + srcQ + " " + stageQ,
		`if [ "$(/usr/bin/id -u)" -eq 0 ]; then /usr/sbin/chown -R 0:0 ` + stageQ + `; fi`,
		"/usr/bin/xattr -dr com.apple.quarantine " + stageQ + " || true",
	}
	// Verify SHA-256 on the root-owned .new copy inside targetDir before moving existing app aside.
	for _, rel := range []string{"Contents/MacOS/librikit"} {
		sum := strings.ToLower(strings.TrimSpace(expectedSums[rel]))
		if sum == "" {
			continue
		}
		fileQ := shellQuote(path.Join(stageDst, rel))
		lines = append(lines,
			fmt.Sprintf("actual=$(/usr/bin/shasum -a 256 %s)", fileQ),
			fmt.Sprintf("actual=${actual%%%% *}; [ \"$actual\" = %s ]", shellQuote(sum)),
		)
	}
	lines = append(lines,
		"if [ -e "+dstQ+" ]; then /bin/rm -rf "+bakQ+"; /bin/mv "+dstQ+" "+bakQ+"; backed=1; elif [ -e "+bakQ+" ]; then backed=1; else exit 1; fi",
		"installed=1",
		"/bin/mv "+stageQ+" "+dstQ,
		"trap - EXIT HUP INT TERM",
		"/usr/bin/touch "+dstQ+" || true",
		"/bin/rm -rf "+bakQ,
	)
	return strings.Join(lines, "\n")
}

// buildMacRelaunchShellCmd 生成等待旧进程退出及 LaunchServices 注销后重新打开 .app 的后台脚本。
// 位置参数：$1=旧进程 PID，$2=.app 路径，可选 $3=open 路径、$4=lsappinfo 路径、$5=排空等待秒数。
func buildMacRelaunchShellCmd() string {
	return strings.Join([]string{
		"set -eu",
		`old_pid="$1"`,
		`bundle_path="$2"`,
		`open_bin="${3:-/usr/bin/open}"`,
		`lsappinfo_bin="${4:-/usr/bin/lsappinfo}"`,
		`settle_delay="${5:-0.15}"`,
		`sleep_bin="/bin/sleep"`,
		`if [ ! -x "$sleep_bin" ]; then sleep_bin="sleep"; fi`,
		`case "$old_pid" in ''|*[!0-9]*) exit 1 ;; esac`,
		`if [ "$old_pid" -le 1 ] || [ -z "$bundle_path" ]; then exit 1; fi`,
		`i=0`,
		`while kill -0 "$old_pid" 2>/dev/null; do`,
		`  i=$((i + 1))`,
		`  if [ "$i" -ge 1200 ]; then exit 0; fi`,
		`  "$sleep_bin" 0.05`,
		`done`,
		`if [ -x "$lsappinfo_bin" ]; then`,
		`  j=0`,
		`  while [ -n "$("$lsappinfo_bin" find pid="$old_pid" 2>/dev/null || true)" ]; do`,
		`    j=$((j + 1))`,
		`    if [ "$j" -ge 100 ]; then break; fi`,
		`    "$sleep_bin" 0.05`,
		`  done`,
		`fi`,
		`"$sleep_bin" "$settle_delay"`,
		`exec "$open_bin" "$bundle_path"`,
	}, "\n")
}
