// Package preset 管理四类预设（识别规则、清洗规则组、命名模板、配方）的内置加载、用户持久化、引用完整性与导入导出。
package preset

import (
	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/outline/builtin"
)

const (
	SchemaPreset  = "librikit/preset"
	SchemaBundle  = "librikit/bundle"
	SchemaVersion = 1

	KindRule     = "rule"
	KindCleanSet = "cleanset"
	KindNaming   = "naming"
	KindRecipe   = "recipe"

	MaxImportFileBytes  = 1 << 20 // 1 MB
	MaxRulesPerCleanSet = 200
)

// Item 是四类预设在磁盘持久化与跨层传递的统一结构，JSON 字段统一使用 camelCase。
type Item struct {
	Schema    string `json:"schema"`
	Version   int    `json:"version"`
	Kind      string `json:"kind"` // rule | cleanset | naming | recipe
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	NameKey   string `json:"nameKey,omitempty"`
	Builtin   bool   `json:"builtin,omitempty"`
	Enabled   bool   `json:"enabled"`
	Order     int    `json:"order,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`

	// Kind == "rule"
	Level         string `json:"level,omitempty"`
	Syntax        string `json:"syntax,omitempty"` // template | regex
	Pattern       string `json:"pattern,omitempty"`
	Example       string `json:"example,omitempty"`
	MaxTitleRunes int    `json:"maxTitleRunes,omitempty"`
	IgnoreCase    bool   `json:"ignoreCase,omitempty"`

	// Kind == "cleanset"
	Rules []libricore.CleanRuleSpec `json:"rules,omitempty"`

	// Kind == "naming"
	Template string `json:"template,omitempty"`

	// Kind == "recipe"
	Recognition *libricore.RecognitionSpec `json:"recognition,omitempty"`
	Clean       *libricore.CleanSpec       `json:"clean,omitempty"`
	Filter      *libricore.FilterSpec      `json:"filter,omitempty"`
	Split       *libricore.SplitSpec       `json:"split,omitempty"`
	Output      *libricore.OutputSpec      `json:"output,omitempty"`

	// 运行时派生字段：引用完整性失效列表（不持久化，仅用于展示与拦截执行）。
	BrokenRefs []string `json:"brokenRefs,omitempty"`
}

// ToRuleDef 将识别规则预设转换为内核 outline 可用的 RuleDef。
func (i Item) ToRuleDef() builtin.RuleDef {
	strong := true
	if def, ok := builtin.ByID(i.ID); ok {
		strong = def.Strong
	}
	return builtin.RuleDef{
		ID:            i.ID,
		NameKey:       i.NameKey,
		Level:         i.Level,
		Syntax:        i.Syntax,
		Pattern:       i.Pattern,
		Example:       i.Example,
		MaxTitleRunes: i.MaxTitleRunes,
		Strong:        strong,
		Enabled:       i.Enabled,
		Order:         i.Order,
		IgnoreCase:    i.IgnoreCase,
	}
}

// ToRecipe 将配方预设转换为内核 libricore.Recipe（缺失子段补默认值）。
func (i Item) ToRecipe() libricore.Recipe {
	def := libricore.DefaultRecipe()
	if i.Recognition != nil {
		def.Recognition = *i.Recognition
	}
	if i.Clean != nil {
		def.Clean = *i.Clean
	}
	if i.Filter != nil {
		f := *i.Filter
		def.Filter = &f
	}
	if i.Split != nil {
		def.Split = *i.Split
	}
	if i.Output != nil {
		def.Output = *i.Output
	}
	return def
}

// builtinCatalog 构建全部只读内置预设（唯一事实源：识别规则源自 libricore/outline/builtin）。
func builtinCatalog() []Item {
	var items []Item

	// 1. 内置识别规则（11 条）
	for _, r := range builtin.Rules() {
		items = append(items, Item{
			Schema:        SchemaPreset,
			Version:       SchemaVersion,
			Kind:          KindRule,
			ID:            r.ID,
			NameKey:       r.NameKey,
			Builtin:       true,
			Enabled:       r.Enabled,
			Order:         r.Order,
			Level:         r.Level,
			Syntax:        r.Syntax,
			Pattern:       r.Pattern,
			Example:       r.Example,
			MaxTitleRunes: r.MaxTitleRunes,
			IgnoreCase:    r.IgnoreCase,
		})
	}

	// 2. 内置清洗规则组
	defaultClean := clean.DefaultSpec().Rules
	webnovelClean := make([]libricore.CleanRuleSpec, 0, len(defaultClean))
	ebookClean := make([]libricore.CleanRuleSpec, 0, len(defaultClean))
	for _, r := range defaultClean {
		w := r
		if w.Ref == clean.RuleAdLines {
			w.Enabled = true
		}
		webnovelClean = append(webnovelClean, w)

		e := r
		if e.Ref == clean.RuleUnwrap {
			e.Enabled = true
		}
		ebookClean = append(ebookClean, e)
	}
	items = append(items,
		Item{
			Schema:  SchemaPreset,
			Version: SchemaVersion,
			Kind:    KindCleanSet,
			ID:      "builtin:clean-default",
			NameKey: "presets.builtin.cleanDefault",
			Builtin: true,
			Enabled: true,
			Order:   10,
			Rules:   defaultClean,
		},
		Item{
			Schema:  SchemaPreset,
			Version: SchemaVersion,
			Kind:    KindCleanSet,
			ID:      "builtin:clean-webnovel",
			NameKey: "presets.builtin.cleanWebnovel",
			Builtin: true,
			Enabled: true,
			Order:   20,
			Rules:   webnovelClean,
		},
		Item{
			Schema:  SchemaPreset,
			Version: SchemaVersion,
			Kind:    KindCleanSet,
			ID:      "builtin:clean-ebook",
			NameKey: "presets.builtin.cleanEbook",
			Builtin: true,
			Enabled: true,
			Order:   30,
			Rules:   ebookClean,
		},
	)

	// 3. 内置命名模板
	items = append(items,
		Item{
			Schema:   SchemaPreset,
			Version:  SchemaVersion,
			Kind:     KindNaming,
			ID:       "builtin:naming-book",
			NameKey:  "presets.builtin.namingBook",
			Builtin:  true,
			Enabled:  true,
			Order:    10,
			Template: "{name}",
		},
		Item{
			Schema:   SchemaPreset,
			Version:  SchemaVersion,
			Kind:     KindNaming,
			ID:       "builtin:naming-chunk",
			NameKey:  "presets.builtin.namingChunk",
			Builtin:  true,
			Enabled:  true,
			Order:    20,
			Template: "{name}_{index}",
		},
		Item{
			Schema:   SchemaPreset,
			Version:  SchemaVersion,
			Kind:     KindNaming,
			ID:       "builtin:naming-chapter",
			NameKey:  "presets.builtin.namingChapter",
			Builtin:  true,
			Enabled:  true,
			Order:    30,
			Template: "{index}_{title}",
		},
		Item{
			Schema:   SchemaPreset,
			Version:  SchemaVersion,
			Kind:     KindNaming,
			ID:       "builtin:naming-volume-chapter",
			NameKey:  "presets.builtin.namingVolumeChapter",
			Builtin:  true,
			Enabled:  true,
			Order:    35,
			Template: "{index}_{volume}_{title}",
		},
		Item{
			Schema:   SchemaPreset,
			Version:  SchemaVersion,
			Kind:     KindNaming,
			ID:       "builtin:naming-range",
			NameKey:  "presets.builtin.namingRange",
			Builtin:  true,
			Enabled:  true,
			Order:    40,
			Template: "{index}_{title_range}",
		},
	)

	// 4. 内置配方（默认命名留空，自动随切分模式选择最佳命名）
	defRec := libricore.DefaultRecipe()
	defRec.Clean = libricore.CleanSpec{Set: "builtin:clean-default"}

	mdRec := libricore.DefaultRecipe()
	mdRec.Clean = libricore.CleanSpec{Set: "builtin:clean-default"}
	mdRec.Output.Format = libricore.FormatMarkdown
	mdRec.Output.LineEnding = libricore.LineEndingLF
	mdRec.Output.Markdown.SeparateTOC = true

	splitRec := libricore.DefaultRecipe()
	splitRec.Clean = libricore.CleanSpec{Set: "builtin:clean-default"}
	splitRec.Split = libricore.SplitSpec{Mode: libricore.SplitModeEveryN, N: 50}

	items = append(items,
		recipeItem("builtin:default", "presets.builtin.recipeDefault", 10, defRec),
		recipeItem("builtin:to-markdown", "presets.builtin.recipeToMarkdown", 20, mdRec),
		recipeItem("builtin:split-50", "presets.builtin.recipeSplit50", 30, splitRec),
	)
	return items
}

func recipeItem(id, nameKey string, order int, r libricore.Recipe) Item {
	rec := r.Recognition
	cl := r.Clean
	sp := r.Split
	out := r.Output
	return Item{
		Schema:      SchemaPreset,
		Version:     SchemaVersion,
		Kind:        KindRecipe,
		ID:          id,
		NameKey:     nameKey,
		Builtin:     true,
		Enabled:     true,
		Order:       order,
		Recognition: &rec,
		Clean:       &cl,
		Filter:      r.Filter,
		Split:       &sp,
		Output:      &out,
	}
}
