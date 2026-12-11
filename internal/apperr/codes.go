package apperr

import "librikit/libricore"

// Code 是 LibriKit 桌面端和内核共享的稳定错误码。
type Code string

// Reason 是区分同错误码下具体失败原因的细粒度标识。
type Reason string

const (
	// 通用与配置错误码。
	CodeInternal           Code = "internal_error"
	CodeInvalidConfig      Code = "invalid_config"
	CodeNotFound           Code = "not_found"
	CodeBusy               Code = "busy"
	CodeElevationRequired  Code = "elevation_required"
	CodeElevationCancelled Code = "elevation_cancelled"

	// 受管书库与章节编辑错误码。
	CodeBookBusy                  Code = "book.busy"
	CodeBookRevisionConflict      Code = "book.revision_conflict"
	CodeChapterTooLargeToEdit     Code = "book.chapter_too_large"
	CodeLastChapterProtected      Code = "book.last_chapter"
	CodeResetConfirmationRequired Code = "book.reset_confirmation_required"

	// 任务与预设错误码。
	CodeTaskInterrupted Code = "task.interrupted"
	CodeTaskQueueFull   Code = "task.queue_full"
	CodeTaskStorage     Code = "task.storage"
	CodePresetReadOnly  Code = "preset.read_only"
	CodePresetInUse     Code = "preset.in_use"
	CodePresetInvalid   Code = "preset.invalid"

	// 应用内更新错误码。
	CodeUpdateCheckFailed    Code = "update_check_failed"
	CodeUpdateDownloadFailed Code = "update_download_failed"
	CodeUpdateVerifyFailed   Code = "update_verify_failed"
	CodeUpdateInstallFailed  Code = "update_install_failed"
	CodeUpdateUnsupported    Code = "update_unsupported"
	CodeUpdateBusy           Code = "update_busy"
	CodeUpdateCancelled      Code = "update_cancelled"

	// 映射自 libricore 的内核错误码。
	CodeInputNotFound         Code = Code(libricore.CodeInputNotFound)
	CodeInputIsDirectory      Code = Code(libricore.CodeInputIsDirectory)
	CodeInputEmpty            Code = Code(libricore.CodeInputEmpty)
	CodeInputChanged          Code = Code(libricore.CodeInputChanged)
	CodeInputTooLarge         Code = Code(libricore.CodeInputTooLarge)
	CodeMarkdownTooLarge      Code = Code(libricore.CodeMarkdownTooLarge)
	CodeTextIODecodeFailed    Code = Code(libricore.CodeTextIODecodeFailed)
	CodeTextIOUnsupported     Code = Code(libricore.CodeTextIOUnsupported)
	CodeRuleInvalidRegex      Code = Code(libricore.CodeRuleInvalidRegex)
	CodeRuleTimeout           Code = Code(libricore.CodeRuleTimeout)
	CodeRuleTooLong           Code = Code(libricore.CodeRuleTooLong)
	CodeRecipeInvalid         Code = Code(libricore.CodeRecipeInvalid)
	CodeRecipeVersionMismatch Code = Code(libricore.CodeRecipeVersionMismatch)
	CodePlanNoChapters        Code = Code(libricore.CodePlanNoChapters)
	CodePlanFilterEmpty       Code = Code(libricore.CodePlanFilterEmpty)
	CodePlanEditsUnmapped     Code = Code(libricore.CodePlanEditsUnmapped)
	CodePlanDanglingAttach    Code = Code(libricore.CodePlanDanglingAttach)
	CodeOutputSameAsInput     Code = Code(libricore.CodeOutputSameAsInput)
	CodeOutputConflict        Code = Code(libricore.CodeOutputConflict)
	CodeOutputUnsafeName      Code = Code(libricore.CodeOutputUnsafeName)
	CodeOutputDiskFull        Code = Code(libricore.CodeOutputDiskFull)
	CodeCanceled              Code = Code(libricore.CodeCanceled)
)

const (
	ReasonInvalidLanguage        Reason = "invalid_language"
	ReasonInvalidTheme           Reason = "invalid_theme"
	ReasonInvalidAccent          Reason = "invalid_accent"
	ReasonInvalidReading         Reason = "invalid_reading"
	ReasonInvalidCloseAction     Reason = "invalid_close_action"
	ReasonInvalidOutputMode      Reason = "invalid_output_mode"
	ReasonInvalidOutputPath      Reason = "invalid_output_path"
	ReasonPathInsideDataDir      Reason = "path_inside_data_dir"
	ReasonInvalidConflictPolicy  Reason = "invalid_conflict_policy"
	ReasonInvalidTaskConcurrency Reason = "invalid_task_concurrency"
	ReasonUpdateNoRelease        Reason = "update_no_release"
	ReasonUpdateInvalidVersion   Reason = "update_invalid_version"
	ReasonUpdateNotReady         Reason = "update_not_ready"
	ReasonUpdateRollbackFailed   Reason = "update_rollback_failed"
	ReasonPresetExampleMismatch  Reason = "preset_example_mismatch"
)

// AllCodes 返回所有受支持的错误码，供 i18n 词典完整性测试覆盖校验。
func AllCodes() []Code {
	return []Code{
		CodeInternal,
		CodeInvalidConfig,
		CodeNotFound,
		CodeBusy,
		CodeElevationRequired,
		CodeElevationCancelled,
		CodeBookBusy,
		CodeBookRevisionConflict,
		CodeChapterTooLargeToEdit,
		CodeLastChapterProtected,
		CodeResetConfirmationRequired,
		CodeTaskInterrupted,
		CodeTaskQueueFull,
		CodeTaskStorage,
		CodePresetReadOnly,
		CodePresetInUse,
		CodePresetInvalid,
		CodeUpdateCheckFailed,
		CodeUpdateDownloadFailed,
		CodeUpdateVerifyFailed,
		CodeUpdateInstallFailed,
		CodeUpdateUnsupported,
		CodeUpdateBusy,
		CodeUpdateCancelled,
		CodeInputNotFound,
		CodeInputIsDirectory,
		CodeInputEmpty,
		CodeInputChanged,
		CodeInputTooLarge,
		CodeMarkdownTooLarge,
		CodeTextIODecodeFailed,
		CodeTextIOUnsupported,
		CodeRuleInvalidRegex,
		CodeRuleTimeout,
		CodeRuleTooLong,
		CodeRecipeInvalid,
		CodeRecipeVersionMismatch,
		CodePlanNoChapters,
		CodePlanFilterEmpty,
		CodePlanEditsUnmapped,
		CodePlanDanglingAttach,
		CodeOutputSameAsInput,
		CodeOutputConflict,
		CodeOutputUnsafeName,
		CodeOutputDiskFull,
		CodeCanceled,
	}
}

// AllReasons 返回所有细粒度原因码，供 i18n 词典完整性测试覆盖校验。
func AllReasons() []Reason {
	return []Reason{
		ReasonInvalidLanguage,
		ReasonInvalidTheme,
		ReasonInvalidAccent,
		ReasonInvalidReading,
		ReasonInvalidCloseAction,
		ReasonInvalidOutputMode,
		ReasonInvalidOutputPath,
		ReasonPathInsideDataDir,
		ReasonInvalidConflictPolicy,
		ReasonInvalidTaskConcurrency,
		ReasonUpdateNoRelease,
		ReasonUpdateInvalidVersion,
		ReasonUpdateNotReady,
		ReasonUpdateRollbackFailed,
		ReasonPresetExampleMismatch,
	}
}
