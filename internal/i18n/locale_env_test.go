package i18n

import (
	"runtime"
	"testing"
)

func TestEnvironmentLanguagePriority(t *testing.T) {
	for _, tc := range []struct {
		language, all, messages, lang string
		want                          Locale
	}{
		{language: "zh_CN:en_US", lang: "en_US.UTF-8", want: LocaleZhCN},
		{language: "en_US:zh_CN", lang: "zh_CN.UTF-8", want: LocaleEnUS},
		{language: "zh_CN:en_US", all: "en_US.UTF-8", want: LocaleZhCN},
		{messages: "en_US.UTF-8", lang: "zh_CN.UTF-8", want: LocaleEnUS},
		{language: "zh_CN", all: "C", lang: "zh_CN.UTF-8", want: LocaleEnUS},
		{language: "zh_CN", lang: "C.UTF-8", want: LocaleEnUS},
		{language: "zh_CN", messages: "POSIX", want: LocaleEnUS},
		{language: "fr:en_US:zh_CN", lang: "zh_CN.UTF-8", want: LocaleEnUS},
	} {
		t.Run(tc.language+tc.all+tc.messages+tc.lang, func(t *testing.T) {
			t.Setenv("LANGUAGE", tc.language)
			t.Setenv("LC_ALL", tc.all)
			t.Setenv("LC_MESSAGES", tc.messages)
			t.Setenv("LANG", tc.lang)
			if got := ResolveLocaleFromTags(detectEnvLocaleTags()); got != tc.want {
				t.Fatalf("environment locale = %s, want %s", got, tc.want)
			}
			if runtime.GOOS == "linux" {
				if got := DetectOSLocale(); got != tc.want {
					t.Fatalf("Linux system locale = %s, want %s", got, tc.want)
				}
			}
		})
	}
}
