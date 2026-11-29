// Package builtin 维护 LibriKit 内置章节识别规则的单一事实源（通过 go:embed 加载）。
package builtin

import (
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"slices"

	"librikit/libricore"
)

//go:embed rules.json
var rawRulesJSON []byte

// RuleDef 描述一条内置章节识别规则的静态元数据。
type RuleDef struct {
	ID            string `json:"id"`
	NameKey       string `json:"nameKey"`
	Level         string `json:"level"` // part | volume | chapter | section | special
	Syntax        string `json:"syntax"`
	Pattern       string `json:"pattern"`
	Example       string `json:"example"`
	MaxTitleRunes int    `json:"maxTitleRunes"`
	Strong        bool   `json:"strong"`
	Enabled       bool   `json:"enabled"`
	Order         int    `json:"order"`
	IgnoreCase    bool   `json:"ignoreCase,omitempty"`
}

// ParsedLevel 返回规则对应的结构层级，special 规则返回 LevelChapter 作为默认占位并由层级判定器自适应。
func (r RuleDef) ParsedLevel() (libricore.Level, bool) {
	if r.Level == "special" {
		return libricore.LevelChapter, true
	}
	return libricore.ParseLevel(r.Level)
}

// IsSpecial 报告该规则是否匹配特殊章节（序章、后记等）。
func (r RuleDef) IsSpecial() bool {
	return r.Level == "special"
}

type ruleBundle struct {
	Version int       `json:"version"`
	Rules   []RuleDef `json:"rules"`
}

var (
	loadedRules []RuleDef
	rulesByID   map[string]RuleDef
)

func init() {
	var bundle ruleBundle
	if err := json.Unmarshal(rawRulesJSON, &bundle, json.RejectUnknownMembers(true)); err != nil {
		panic(fmt.Sprintf("libricore/outline/builtin: invalid embedded rules.json: %v", err))
	}
	if bundle.Version != 1 || len(bundle.Rules) == 0 {
		panic("libricore/outline/builtin: unexpected rules.json version or empty rules")
	}
	rulesByID = make(map[string]RuleDef, len(bundle.Rules))
	loadedRules = make([]RuleDef, len(bundle.Rules))
	copy(loadedRules, bundle.Rules)
	for _, r := range loadedRules {
		if r.ID == "" || r.Pattern == "" {
			panic(fmt.Sprintf("libricore/outline/builtin: invalid rule entry %+v", r))
		}
		if _, dup := rulesByID[r.ID]; dup {
			panic(fmt.Sprintf("libricore/outline/builtin: duplicate rule id %q", r.ID))
		}
		rulesByID[r.ID] = r
	}
}

// Rules 返回全部内置规则的副本（按 order 升序）。
func Rules() []RuleDef {
	out := slices.Clone(loadedRules)
	slices.SortStableFunc(out, func(a, b RuleDef) int {
		if a.Order != b.Order {
			return a.Order - b.Order
		}
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return out
}

// ByID 按规则 ID 查询内置规则定义。
func ByID(id string) (RuleDef, bool) {
	r, ok := rulesByID[id]
	return r, ok
}
