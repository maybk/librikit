package app

import (
	"strings"

	"librikit/internal/i18n"
	"librikit/internal/update"
)

type trayCheckNotice uint8

const (
	trayNoticeNone trayCheckNotice = iota
	trayNoticeUpToDate
	trayNoticeNoRelease
	trayNoticeFailed
)

type trayUpdateAction uint8

const (
	trayActionNone trayUpdateAction = iota
	trayActionCheck
	trayActionOpen
)

type trayUpdateMenuItem struct {
	label   string
	enabled bool
	action  trayUpdateAction
}

func normalizeVersionTag(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > 1 && (trimmed[0] == 'v' || trimmed[0] == 'V') {
		return trimmed[1:]
	}
	return trimmed
}

func isVersionSkipped(latestVersion, skippedVersion string) bool {
	latest := normalizeVersionTag(latestVersion)
	skipped := normalizeVersionTag(skippedVersion)
	return latest != "" && skipped != "" && strings.EqualFold(latest, skipped)
}

func idleTrayUpdateMenuItem(notice trayCheckNotice, labels i18n.TrayLabels) trayUpdateMenuItem {
	switch notice {
	case trayNoticeUpToDate:
		return trayUpdateMenuItem{
			label:   labels.UpToDate,
			enabled: false,
			action:  trayActionNone,
		}
	case trayNoticeNoRelease:
		return trayUpdateMenuItem{
			label:   labels.NoPublishedRelease,
			enabled: false,
			action:  trayActionNone,
		}
	case trayNoticeFailed:
		return trayUpdateMenuItem{
			label:   labels.CheckUpdateFailed,
			enabled: false,
			action:  trayActionNone,
		}
	default:
		return trayUpdateMenuItem{
			label:   labels.CheckUpdate,
			enabled: true,
			action:  trayActionCheck,
		}
	}
}

// buildTrayUpdateMenuItem 将更新状态快照、已忽略版本、瞬态回执与当前语言词典映射为系统托盘菜单项。
func buildTrayUpdateMenuItem(
	state update.State,
	skippedVersion string,
	notice trayCheckNotice,
	labels i18n.TrayLabels,
) trayUpdateMenuItem {
	version := ""
	if state.Info != nil {
		version = normalizeVersionTag(state.Info.LatestVersion)
	}

	switch state.Phase {
	case update.PhaseAvailable:
		if isVersionSkipped(version, skippedVersion) {
			return idleTrayUpdateMenuItem(notice, labels)
		}
		if version != "" {
			return trayUpdateMenuItem{
				label:   i18n.Interpolate(labels.UpdateAvailable, map[string]string{"version": "v" + version}),
				enabled: true,
				action:  trayActionOpen,
			}
		}
		return trayUpdateMenuItem{
			label:   labels.UpdateAvailableGeneric,
			enabled: true,
			action:  trayActionOpen,
		}
	case update.PhaseDownloading, update.PhaseVerifying:
		return trayUpdateMenuItem{
			label:   labels.DownloadingUpdate,
			enabled: true,
			action:  trayActionOpen,
		}
	case update.PhaseReady:
		if version != "" {
			return trayUpdateMenuItem{
				label:   i18n.Interpolate(labels.InstallUpdate, map[string]string{"version": "v" + version}),
				enabled: true,
				action:  trayActionOpen,
			}
		}
		return trayUpdateMenuItem{
			label:   labels.InstallUpdateGeneric,
			enabled: true,
			action:  trayActionOpen,
		}
	case update.PhaseInstalling:
		return trayUpdateMenuItem{
			label:   labels.InstallingUpdate,
			enabled: false,
			action:  trayActionNone,
		}
	case update.PhaseChecking:
		return trayUpdateMenuItem{
			label:   labels.CheckingUpdate,
			enabled: false,
			action:  trayActionNone,
		}
	default:
		return idleTrayUpdateMenuItem(notice, labels)
	}
}
