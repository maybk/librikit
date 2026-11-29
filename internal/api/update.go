package api

import (
	"context"

	"librikit/internal/apperr"
	"librikit/internal/service"
	"librikit/internal/update"
)

// UpdateInfo 表示版本更新检查结果。
type UpdateInfo = update.ReleaseInfo

// UpdateState 表示版本更新检查与自更新状态机快照。
type UpdateState = update.State

// UpdateAPI 暴露版本更新状态、独立更新窗口触发、两段式自更新与官方发布页打开接口。
type UpdateAPI struct {
	checker    *update.Checker
	openWindow func()
	openURL    func(string) error
}

// NewUpdateAPI 创建 UpdateAPI 实例。
func NewUpdateAPI(
	checker *update.Checker,
	svc *service.Service,
	openWindow func(),
	openURL func(string) error,
) *UpdateAPI {
	if checker == nil {
		version := ""
		if svc != nil {
			version = svc.GetAppInfo().Version
		}
		checker = update.NewChecker(version)
	}
	return &UpdateAPI{
		checker:    checker,
		openWindow: openWindow,
		openURL:    openURL,
	}
}

// State 返回当前版本检查与自更新状态快照。
func (a *UpdateAPI) State() UpdateState {
	return a.checker.State()
}

// OpenWindow 按需创建或前置聚焦独立更新窗口。
func (a *UpdateAPI) OpenWindow() {
	if a.openWindow != nil {
		a.openWindow()
	}
}

// Check 检查 GitHub Releases 最新正式版本。
func (a *UpdateAPI) Check(ctx context.Context) (UpdateInfo, error) {
	return a.checker.Check(ctx)
}

// Download 下载并校验最新正式版更新安装包；使用 WithoutCancel，中止请显式调用 Cancel。
func (a *UpdateAPI) Download(ctx context.Context) error {
	_, err := a.checker.Download(context.WithoutCancel(ctx), nil)
	return err
}

// Cancel 取消进行中的更新安装包下载并清理临时文件；未处于下载阶段时返回 false。
func (a *UpdateAPI) Cancel() bool {
	return a.checker.CancelDownload()
}

// Install 对已下载的更新包二次校验 SHA-256、暂停后台任务队列、原地替换并自动重启应用。
// 使用 WithoutCancel，避免窗口关闭或调用上下文结束中断安装与回滚临界区。
func (a *UpdateAPI) Install(ctx context.Context) error {
	return a.checker.InstallAndRestart(context.WithoutCancel(ctx))
}

// OpenRelease 在系统默认浏览器中打开受白名单保护的官方 GitHub Release 页面；tag 为空时打开发布列表。
func (a *UpdateAPI) OpenRelease(tag string) error {
	targetURL, err := update.ReleaseTagURL(tag)
	if err != nil {
		return apperr.New(apperr.CodeInvalidConfig, "invalid release tag")
	}
	if a.openURL == nil {
		return apperr.New(apperr.CodeInternal, "browser opener is not configured")
	}
	return a.openURL(targetURL)
}
