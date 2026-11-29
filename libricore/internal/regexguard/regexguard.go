// Package regexguard 为 libricore 内部子包提供统一的安全正则编译与匹配护栏。
// 强制施加表达式长度上限、单次匹配超时与待匹配行截断，防止 ReDoS 攻击或病态回溯。
package regexguard

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dlclark/regexp2/v2"

	"librikit/libricore"
)

const (
	// MaxPatternBytes 是允许编译的正则表达式最大字节长度（2 KB）。
	MaxPatternBytes = 2048
	// DefaultMatchTimeout 是单次正则匹配的默认超时时间（50 ms）。
	DefaultMatchTimeout = 50 * time.Millisecond
	// MaxMatchLineBytes 是送入正则匹配前单行的最大字节长度（512 B）。
	MaxMatchLineBytes = 512
)

func init() {
	// 缩短全局超时检查周期（默认 100ms），使 50ms MatchTimeout 可及时生效。
	regexp2.SetTimeoutCheckPeriod(10 * time.Millisecond)
}

// Options 控制正则编译与匹配行为。
type Options struct {
	IgnoreCase bool
	Multiline  bool
	Timeout    time.Duration
}

// Compile 按统一安全策略编译 regexp2 表达式。
func Compile(pattern string, opts Options) (*regexp2.Regexp, error) {
	if pattern == "" {
		return nil, libricore.NewError(libricore.CodeRuleInvalidRegex, "empty regular expression")
	}
	if len(pattern) > MaxPatternBytes {
		return nil, libricore.NewError(
			libricore.CodeRuleTooLong,
			"regular expression exceeds maximum length",
			"limit", "2048",
		)
	}

	flags := regexp2.Unicode
	if opts.IgnoreCase {
		flags |= regexp2.IgnoreCase
	}
	if opts.Multiline {
		flags |= regexp2.Multiline
	}

	re, err := regexp2.Compile(pattern, flags)
	if err != nil {
		return nil, libricore.WrapError(libricore.CodeRuleInvalidRegex, "invalid regular expression", err)
	}

	timeout := opts.Timeout
	if timeout <= 0 || timeout > DefaultMatchTimeout {
		timeout = DefaultMatchTimeout
	}
	re.MatchTimeout = timeout
	return re, nil
}

// TruncateLine 在 UTF-8 字符边界处将输入截断至不超过 maxBytes 字节。
func TruncateLine(line string, maxBytes int) string {
	if maxBytes <= 0 {
		maxBytes = MaxMatchLineBytes
	}
	if len(line) <= maxBytes {
		return line
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(line[end]) {
		end--
	}
	return line[:end]
}

// MatchLine 对单行执行安全截断后的正则匹配，并将超时转换为结构化错误。
func MatchLine(re *regexp2.Regexp, line string) (bool, error) {
	if re == nil {
		return false, libricore.NewError(libricore.CodeRuleInvalidRegex, "nil regexp")
	}
	ok, err := re.MatchString(TruncateLine(line, MaxMatchLineBytes))
	if err != nil {
		return false, classifyExecError(err)
	}
	return ok, nil
}

// FindLineMatch 对单行执行安全截断后的正则查找并返回首个匹配结果。
func FindLineMatch(re *regexp2.Regexp, line string) (*regexp2.Match, error) {
	if re == nil {
		return nil, libricore.NewError(libricore.CodeRuleInvalidRegex, "nil regexp")
	}
	m, err := re.FindStringMatch(TruncateLine(line, MaxMatchLineBytes))
	if err != nil {
		return nil, classifyExecError(err)
	}
	return m, nil
}

// ReplaceAll 对单行（超过上限时仅替换前 MaxMatchLineBytes 部分并保留尾部）执行安全正则替换。
func ReplaceAll(re *regexp2.Regexp, line, replacement string) (string, bool, error) {
	if re == nil {
		return line, false, libricore.NewError(libricore.CodeRuleInvalidRegex, "nil regexp")
	}
	head := TruncateLine(line, MaxMatchLineBytes)
	tail := line[len(head):]
	replaced, err := re.Replace(head, replacement, -1, -1)
	if err != nil {
		return line, false, classifyExecError(err)
	}
	if replaced == head {
		return line, false, nil
	}
	return replaced + tail, true, nil
}

func classifyExecError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "timeout") {
		return libricore.WrapError(libricore.CodeRuleTimeout, "regular expression match timed out", err)
	}
	return libricore.WrapError(libricore.CodeRuleInvalidRegex, "regular expression execution failed", err)
}
