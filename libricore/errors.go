package libricore

import (
	"fmt"
	"maps"
)

// Code 表示内核稳定错误码；自然语言文案由桌面端按当前语言本地化。
type Code string

const (
	CodeInputNotFound         Code = "input.not_found"
	CodeInputIsDirectory      Code = "input.is_directory"
	CodeInputEmpty            Code = "input.empty"
	CodeInputChanged          Code = "input.changed"
	CodeInputTooLarge         Code = "input.too_large"
	CodeMarkdownTooLarge      Code = "input.markdown_too_large"
	CodeTextIODecodeFailed    Code = "textio.decode_failed"
	CodeTextIOUnsupported     Code = "textio.unsupported_charset"
	CodeRuleInvalidRegex      Code = "rule.invalid_regex"
	CodeRuleTimeout           Code = "rule.timeout"
	CodeRuleTooLong           Code = "rule.too_long"
	CodeRecipeInvalid         Code = "recipe.invalid"
	CodeRecipeVersionMismatch Code = "recipe.version_unsupported"
	CodePlanNoChapters        Code = "plan.no_chapters"
	CodePlanFilterEmpty       Code = "plan.filter_empty"
	CodePlanEditsUnmapped     Code = "plan.edits_unmapped"
	CodePlanDanglingAttach    Code = "plan.dangling_attach"
	CodeOutputSameAsInput     Code = "output.same_as_input"
	CodeOutputConflict        Code = "output.conflict"
	CodeOutputUnsafeName      Code = "output.unsafe_name"
	CodeOutputDiskFull        Code = "output.disk_full"
	CodeCanceled              Code = "canceled"
)

// Error 是内核返回的结构化错误，仅携带机器可读错误码、插值参数和英文诊断上下文。
type Error struct {
	Code   Code              `json:"code"`
	Params map[string]string `json:"params,omitempty"`
	Detail string            `json:"-"`
	Err    error             `json:"-"`
}

// Error 返回面向日志的英文诊断描述。
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	msg := e.Detail
	if msg == "" {
		msg = string(e.Code)
	}
	if e.Err != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, msg, e.Err)
	}
	return fmt.Sprintf("[%s] %s", e.Code, msg)
}

// Unwrap 返回底层根因，供 errors.Is / errors.AsType 透传检查。
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Is 按错误码比对结构化错误。
func (e *Error) Is(target error) bool {
	if e == nil || target == nil {
		return false
	}
	t, ok := target.(*Error)
	if !ok || t == nil {
		return false
	}
	return e.Code != "" && e.Code == t.Code
}

// Clone 复制错误码、参数与根因，避免外部修改污染原始实例。
func (e *Error) Clone() *Error {
	if e == nil {
		return nil
	}
	return &Error{
		Code:   e.Code,
		Params: maps.Clone(e.Params),
		Detail: e.Detail,
		Err:    e.Err,
	}
}

// NewError 构造带英文诊断信息的内核结构化错误。
func NewError(code Code, detail string, kv ...string) *Error {
	return &Error{
		Code:   code,
		Detail: detail,
		Params: buildParams(kv...),
	}
}

// WrapError 构造包装底层错误的内核结构化错误。
func WrapError(code Code, detail string, err error, kv ...string) *Error {
	return &Error{
		Code:   code,
		Detail: detail,
		Params: buildParams(kv...),
		Err:    err,
	}
}

func buildParams(kv ...string) map[string]string {
	if len(kv) < 2 {
		return nil
	}
	out := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i] != "" {
			out[kv[i]] = kv[i+1]
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
