package preset

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"
	"time"
	"uuid"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/outline"
)

// Bundle 是预设批量导出的标准交换格式。
type Bundle struct {
	Schema  string `json:"schema"`
	Version int    `json:"version"`
	Items   []Item `json:"items"`
}

// RuleMatchHit 描述 TestRule 在示例文本中命中的单行结果。
type RuleMatchHit struct {
	Line    int    `json:"line"`
	Raw     string `json:"raw"`
	Display string `json:"display"`
	Ordinal *int   `json:"ordinal,omitempty"`
}

// ImportPreviewEntry 展示导入前每条候选项的新增/重名与自检状态。
type ImportPreviewEntry struct {
	Item          Item   `json:"item"`
	Status        string `json:"status"`            // new | conflict | invalid
	SourceKind    string `json:"sourceKind"`        // librikit | legado
	Warning       string `json:"warning,omitempty"` // 本地化校验错误或告警文案
	err           error
	warningReason apperr.Reason
}

// Err 返回候选项校验或编译失败时的原始结构化错误，供服务层在出站边界本地化。
func (e ImportPreviewEntry) Err() error { return e.err }

// WarningReason 返回非阻断告警的结构化原因码，供服务层在出站边界本地化。
func (e ImportPreviewEntry) WarningReason() apperr.Reason { return e.warningReason }

// ImportResult 汇总确认导入后的新增、重命名与跳过计数。
type ImportResult struct {
	Imported []Item `json:"imported"`
	Skipped  int    `json:"skipped"`
}

type legadoRule struct {
	Name         string `json:"name"`
	Rule         string `json:"rule"`
	Example      string `json:"example"`
	Enable       *bool  `json:"enable"`
	SerialNumber int    `json:"serialNumber"`
}

// TestRule 在预设编辑器中实时测试识别规则在示例文本上的命中行与解析序号。
func TestRule(item Item, sampleText string) ([]RuleMatchHit, error) {
	item.Kind = KindRule
	cr, err := outline.CompileRuleDef(item.ToRuleDef())
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.ReplaceAll(sampleText, "\r\n", "\n"), "\n")
	var hits []RuleMatchHit
	for i, raw := range lines {
		cleaned := strings.TrimSpace(outline.StripInvisible(raw))
		if cleaned == "" {
			continue
		}
		matched, mErr := cr.Regex.MatchString(cleaned)
		if mErr != nil {
			return nil, apperr.Wrap(apperr.CodeRuleTimeout, "rule test timed out", mErr)
		}
		if !matched {
			continue
		}
		var ordPtr *int
		if ord, ok := outline.ExtractOrdinal(cleaned); ok {
			v := ord
			ordPtr = &v
		}
		hits = append(hits, RuleMatchHit{
			Line:    i,
			Raw:     raw,
			Display: outline.CleanDisplayTitle(raw),
			Ordinal: ordPtr,
		})
	}
	return hits, nil
}

// Export 将选中的预设（配方可选携带引用的规则/清洗组/命名模板）导出为标准 JSON 字节。
func (s *Store) Export(ids []string, includeRefs bool) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	seen := make(map[string]bool)
	var items []Item
	add := func(id string) {
		if seen[id] {
			return
		}
		item, ok := s.getLocked(id)
		if !ok {
			return
		}
		seen[id] = true
		item.BrokenRefs = nil
		items = append(items, item)
	}

	for _, id := range ids {
		item, ok := s.getLocked(id)
		if !ok {
			continue
		}
		if includeRefs && item.Kind == KindRecipe {
			if item.Recognition != nil {
				for _, rid := range item.Recognition.Rules {
					if !strings.HasPrefix(rid, "builtin:") {
						add(rid)
					}
				}
			}
			if item.Clean != nil && item.Clean.Set != "" && !strings.HasPrefix(item.Clean.Set, "builtin:") {
				add(item.Clean.Set)
			}
			if item.Output != nil && item.Output.Naming.PresetID != "" && !strings.HasPrefix(item.Output.Naming.PresetID, "builtin:") {
				add(item.Output.Naming.PresetID)
			}
		}
		add(id)
	}
	if len(items) == 0 {
		return nil, apperr.New(apperr.CodeNotFound, "no presets matched export ids")
	}

	if len(items) == 1 {
		raw, err := json.Marshal(items[0])
		if err != nil {
			return nil, err
		}
		return append(raw, '\n'), nil
	}
	raw, err := json.Marshal(Bundle{
		Schema:  SchemaBundle,
		Version: SchemaVersion,
		Items:   items,
	})
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// PreviewImport 解析不可信外部 JSON（支持单个 preset、bundle 或 Legado 目录规则数组）并给出冲突与校验预览。
func (s *Store) PreviewImport(raw []byte) ([]ImportPreviewEntry, error) {
	if len(raw) == 0 || len(raw) > MaxImportFileBytes {
		return nil, apperr.New(apperr.CodePresetInvalid, "import payload empty or exceeds 1 MB limit")
	}
	trimmed := strings.TrimSpace(string(storage.StripUTF8BOM(raw)))
	if trimmed == "" {
		return nil, apperr.New(apperr.CodePresetInvalid, "empty import payload")
	}

	var parsed []ImportPreviewEntry
	if strings.HasPrefix(trimmed, "[") {
		var err error
		parsed, err = parseLegadoArray([]byte(trimmed))
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		parsed, err = parseLibriKitImport([]byte(trimmed))
		if err != nil {
			return nil, err
		}
	}

	if len(parsed) > MaxRulesPerCleanSet {
		return nil, apperr.New(apperr.CodePresetInvalid, "import contains more than 200 items")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	existingNames := make(map[string]bool)
	for _, u := range s.userItems {
		existingNames[u.Kind+"\x00"+strings.ToLower(u.Name)] = true
	}

	for i := range parsed {
		if parsed[i].Status == "invalid" {
			continue
		}
		key := parsed[i].Item.Kind + "\x00" + strings.ToLower(parsed[i].Item.Name)
		if existingNames[key] {
			parsed[i].Status = "conflict"
		} else {
			parsed[i].Status = "new"
		}
	}
	return parsed, nil
}

// ConfirmImport 按用户选择的重名策略（"rename" | "skip"）落盘导入全部合法项。
func (s *Store) ConfirmImport(raw []byte, onConflict string) (ImportResult, error) {
	if onConflict == "" {
		onConflict = "rename"
	}
	entries, err := s.PreviewImport(raw)
	if err != nil {
		return ImportResult{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	existingNames := make(map[string]bool)
	for _, u := range s.userItems {
		existingNames[u.Kind+"\x00"+strings.ToLower(u.Name)] = true
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res := ImportResult{}
	for _, e := range entries {
		if e.Status == "invalid" {
			res.Skipped++
			continue
		}
		item := e.Item
		key := item.Kind + "\x00" + strings.ToLower(item.Name)
		if existingNames[key] {
			if onConflict == "skip" {
				res.Skipped++
				continue
			}
			baseName := item.Name
			for seq := 2; ; seq++ {
				cand := fmt.Sprintf("%s (%d)", baseName, seq)
				if !existingNames[item.Kind+"\x00"+strings.ToLower(cand)] {
					item.Name = cand
					break
				}
			}
		}
		item.Schema = SchemaPreset
		item.Version = SchemaVersion
		item.ID = "user:" + uuid.NewV7().String()
		item.Builtin = false
		item.NameKey = ""
		item.CreatedAt = now
		item.UpdatedAt = now
		if err := s.writeUserItemLocked(item); err != nil {
			return res, apperr.Wrap(apperr.CodeInternal, "save imported preset", err)
		}
		s.userItems[item.ID] = item
		existingNames[item.Kind+"\x00"+strings.ToLower(item.Name)] = true
		res.Imported = append(res.Imported, s.decorateLocked(item))
	}
	return res, nil
}

func parseLibriKitImport(raw []byte) ([]ImportPreviewEntry, error) {
	var header struct {
		Schema  string `json:"schema"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, apperr.Wrap(apperr.CodePresetInvalid, "invalid preset JSON", err)
	}
	if header.Version > SchemaVersion {
		return nil, libricore.NewError(libricore.CodeRecipeVersionMismatch, "preset version newer than supported")
	}

	var items []Item
	switch header.Schema {
	case SchemaBundle:
		var bundle Bundle
		if err := json.Unmarshal(raw, &bundle, json.RejectUnknownMembers(true)); err != nil {
			return nil, apperr.Wrap(apperr.CodePresetInvalid, "invalid bundle schema", err)
		}
		items = bundle.Items
	case SchemaPreset:
		var single Item
		if err := json.Unmarshal(raw, &single, json.RejectUnknownMembers(true)); err != nil {
			return nil, apperr.Wrap(apperr.CodePresetInvalid, "invalid preset schema", err)
		}
		items = []Item{single}
	default:
		return nil, apperr.New(apperr.CodePresetInvalid, "unrecognized preset schema")
	}

	out := make([]ImportPreviewEntry, 0, len(items))
	for _, it := range items {
		entry := ImportPreviewEntry{Item: it, SourceKind: "librikit", Status: "new"}
		if err := validateItem(it); err != nil {
			entry.Status = "invalid"
			entry.Warning = err.Error()
			entry.err = err
		}
		out = append(out, entry)
	}
	return out, nil
}

// parseLegadoArray 兼容解析 Legado 目录规则 JSON 数组，逐条转换为高级正则并做示例自检。
func parseLegadoArray(raw []byte) ([]ImportPreviewEntry, error) {
	var rules []legadoRule
	if err := json.Unmarshal(raw, &rules); err != nil {
		return nil, apperr.Wrap(apperr.CodePresetInvalid, "invalid legado rule array", err)
	}
	if len(rules) == 0 {
		return nil, apperr.New(apperr.CodePresetInvalid, "empty legado rule array")
	}

	out := make([]ImportPreviewEntry, 0, len(rules))
	for i, lr := range rules {
		if strings.TrimSpace(lr.Rule) == "" {
			continue
		}
		name := strings.TrimSpace(lr.Name)
		if name == "" {
			name = fmt.Sprintf("Legado Rule %d", i+1)
		}
		enabled := true
		if lr.Enable != nil {
			enabled = *lr.Enable
		}
		item := Item{
			Schema:        SchemaPreset,
			Version:       SchemaVersion,
			Kind:          KindRule,
			Name:          name,
			Level:         "chapter",
			Syntax:        libricore.RuleSyntaxRegex,
			Pattern:       lr.Rule,
			Example:       strings.TrimSpace(lr.Example),
			MaxTitleRunes: 80,
			Enabled:       enabled,
			Order:         100 + lr.SerialNumber,
		}

		entry := ImportPreviewEntry{Item: item, SourceKind: "legado", Status: "new"}
		cr, cErr := outline.CompileRuleDef(item.ToRuleDef())
		if cErr != nil {
			entry.Status = "invalid"
			entry.Warning = cErr.Error()
			entry.err = cErr
		} else if item.Example != "" {
			if ok, mErr := cr.Regex.MatchString(item.Example); mErr != nil || !ok {
				// 示例自检未通过的规则默认标为禁用并附带结构化告警原因码。
				entry.Item.Enabled = false
				entry.Warning = string(apperr.ReasonPresetExampleMismatch)
				entry.warningReason = apperr.ReasonPresetExampleMismatch
			}
		}
		out = append(out, entry)
	}
	if len(out) == 0 {
		return nil, apperr.New(apperr.CodePresetInvalid, "no valid legado rules found")
	}
	return out, nil
}

// decodeAndMigratePreset 按版本链解码并迁移单个用户预设，升级前备份 .v<old>.bak。
func decodeAndMigratePreset(raw []byte, path string) (Item, error) {
	cleanRaw := storage.StripUTF8BOM(raw)
	var header struct {
		Schema  string `json:"schema"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(cleanRaw, &header); err != nil {
		return Item{}, err
	}
	if header.Schema != SchemaPreset {
		return Item{}, apperr.New(apperr.CodePresetInvalid, "invalid preset schema")
	}
	if header.Version > SchemaVersion {
		return Item{}, libricore.NewError(libricore.CodeRecipeVersionMismatch, "preset version unsupported")
	}
	if header.Version < SchemaVersion {
		backup := fmt.Sprintf("%s.v%d.bak", path, header.Version)
		_ = os.WriteFile(backup, raw, 0o600)
		// 未来版本升级在此按序串联 migrateVn(cleanRaw)。
	}
	var item Item
	if err := json.Unmarshal(cleanRaw, &item, json.RejectUnknownMembers(true)); err != nil {
		return Item{}, err
	}
	return item, nil
}
