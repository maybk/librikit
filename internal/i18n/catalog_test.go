package i18n

import (
	"slices"
	"strings"
	"testing"

	"librikit/internal/apperr"
)

func TestCatalogCompletenessAndParity(t *testing.T) {
	zh := CatalogForLocale(LocaleZhCN)
	en := CatalogForLocale(LocaleEnUS)

	for _, loc := range SupportedLocales() {
		cat := CatalogForLocale(loc)
		for _, code := range apperr.AllCodes() {
			entry, ok := cat.Errors[code]
			if !ok || entry.Title == "" || entry.Hint == "" {
				t.Errorf("locale %s missing error text for code %q", loc, code)
			}
		}
		for _, reason := range apperr.AllReasons() {
			if msg := cat.Reasons[reason]; msg == "" {
				t.Errorf("locale %s missing reason text for %q", loc, reason)
			}
		}
		for field, val := range map[string]string{
			"openWindow":             cat.Tray.OpenWindow,
			"checkUpdate":            cat.Tray.CheckUpdate,
			"checkingUpdate":         cat.Tray.CheckingUpdate,
			"updateAvailable":        cat.Tray.UpdateAvailable,
			"updateAvailableGeneric": cat.Tray.UpdateAvailableGeneric,
			"downloadingUpdate":      cat.Tray.DownloadingUpdate,
			"installUpdate":          cat.Tray.InstallUpdate,
			"installUpdateGeneric":   cat.Tray.InstallUpdateGeneric,
			"installingUpdate":       cat.Tray.InstallingUpdate,
			"upToDate":               cat.Tray.UpToDate,
			"noPublishedRelease":     cat.Tray.NoPublishedRelease,
			"checkUpdateFailed":      cat.Tray.CheckUpdateFailed,
			"updaterWindowTitle":     cat.Tray.UpdaterWindowTitle,
			"quit":                   cat.Tray.Quit,
			"tooltip":                cat.Tray.Tooltip,
		} {
			if strings.TrimSpace(val) == "" {
				t.Errorf("locale %s has empty tray.%s", loc, field)
			}
		}
		if cat.Dialogs.PickFilesTitle == "" || cat.Dialogs.TextFilesFilter == "" ||
			cat.Dialogs.PickDirectoryTitle == "" || cat.Dialogs.QuitConfirmTitle == "" ||
			cat.Dialogs.QuitConfirmMessage == "" || cat.Dialogs.Cancel == "" {
			t.Errorf("locale %s has incomplete dialog labels: %#v", loc, cat.Dialogs)
		}
	}

	for _, pair := range []struct {
		key string
		zh  string
		en  string
	}{
		{"tray.updateAvailable", zh.Tray.UpdateAvailable, en.Tray.UpdateAvailable},
		{"tray.installUpdate", zh.Tray.InstallUpdate, en.Tray.InstallUpdate},
	} {
		if !slices.Equal(extractVersionPlaceholders(pair.zh), extractVersionPlaceholders(pair.en)) {
			t.Errorf("%s placeholder mismatch: zh=%q en=%q", pair.key, pair.zh, pair.en)
		}
	}
}

func extractVersionPlaceholders(text string) []string {
	var out []string
	if strings.Contains(text, "{version}") {
		out = append(out, "version")
	}
	return out
}

func TestLocalizeAndFormatError(t *testing.T) {
	err := apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidTaskConcurrency, "concurrency out of range")
	zh := LocalizeError(err, string(LocaleZhCN))
	en := LocalizeError(err, string(LocaleEnUS))
	if zh.Title == "" || zh.Message == "" || zh.Title == en.Title {
		t.Fatalf("expected distinct localized errors, zh=%#v en=%#v", zh, en)
	}
	if formatted := FormatError(err, string(LocaleEnUS)); formatted != en.Title+"\n"+en.Message {
		t.Fatalf("unexpected FormatError output: %q", formatted)
	}
	if got := FormatInlineError(err, string(LocaleZhCN)); got != zh.Title+"："+zh.Message {
		t.Fatalf("unexpected zh FormatInlineError output: %q", got)
	}
	if got := FormatInlineError(err, string(LocaleEnUS)); got != en.Title+": "+en.Message {
		t.Fatalf("unexpected en FormatInlineError output: %q", got)
	}
	if got := FormatInlineError(nil, string(LocaleZhCN)); got != "" {
		t.Fatalf("expected empty string for nil FormatInlineError, got %q", got)
	}
	if got := ReasonText(apperr.ReasonPresetExampleMismatch, string(LocaleZhCN)); got == "" ||
		got == ReasonText(apperr.ReasonPresetExampleMismatch, string(LocaleEnUS)) {
		t.Fatalf("expected distinct localized ReasonText, got %q", got)
	}
}
