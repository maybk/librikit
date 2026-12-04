package preset

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/outline/builtin"
)

type builtinOverride struct {
	Enabled *bool `json:"enabled,omitempty"`
	Order   *int  `json:"order,omitempty"`
}

// Store 管理内置只读预设与 ~/.librikit/config/presets/ 下全部用户预设。
type Store struct {
	mu           sync.RWMutex
	rootDir      string
	builtins     []Item
	builtinByID  map[string]Item
	overrides    map[string]builtinOverride
	userItems    map[string]Item
	corruptFiles []string
}

// NewStore 初始化预设库并加载磁盘上已有用户预设与内置启停覆盖。
func NewStore(rootDir string) *Store {
	builtins := builtinCatalog()
	byID := make(map[string]Item, len(builtins))
	for _, b := range builtins {
		byID[b.ID] = b
	}
	s := &Store{
		rootDir:     rootDir,
		builtins:    builtins,
		builtinByID: byID,
		overrides:   make(map[string]builtinOverride),
		userItems:   make(map[string]Item),
	}
	s.reloadLocked()
	return s
}

// CorruptFiles 返回加载时因损坏被备份的预设文件路径列表。
func (s *Store) CorruptFiles() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.corruptFiles)
}

// List 按类别（为空时返回全部）返回内置与用户预设，自动计算配方引用完整性并按 Order 排序。
func (s *Store) List(kind string) []Item {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listLocked(kind)
}

// Get 按 ID 获取单条预设（含内置与用户）。
func (s *Store) Get(id string) (Item, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if item, ok := s.getLocked(id); ok {
		return item, nil
	}
	return Item{}, apperr.New(apperr.CodeNotFound, "preset not found").WithParam("id", id)
}

// ExtraRuleDefs 返回用户识别规则与内置识别规则的覆盖状态。
func (s *Store) ExtraRuleDefs() []builtin.RuleDef {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ruleDefsLocked()
}

func (s *Store) ruleDefsLocked() []builtin.RuleDef {
	var rules []builtin.RuleDef
	for _, b := range s.builtins {
		if b.Kind != KindRule {
			continue
		}
		if _, overridden := s.overrides[b.ID]; overridden {
			rules = append(rules, s.applyBuiltinOverrideLocked(b).ToRuleDef())
		}
	}
	for _, u := range s.userItems {
		if u.Kind == KindRule {
			rules = append(rules, u.ToRuleDef())
		}
	}
	slices.SortFunc(rules, func(a, b builtin.RuleDef) int {
		if a.Order != b.Order {
			return a.Order - b.Order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return rules
}

// ResolveRecipe 将配方中的引用（清洗规则组 ID、命名模板 ID）展开为内核可直接执行的 libricore.Recipe。
func (s *Store) ResolveRecipe(r libricore.Recipe) (libricore.Recipe, []builtin.RuleDef, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	resolved := r
	// 展开清洗规则组引用。
	if resolved.Clean.Set != "" && len(resolved.Clean.Rules) == 0 {
		item, ok := s.getLocked(resolved.Clean.Set)
		if !ok || item.Kind != KindCleanSet {
			return libricore.Recipe{}, nil, apperr.New(apperr.CodePresetInvalid, "referenced cleanset not found").WithParam("id", resolved.Clean.Set)
		}
		resolved.Clean.Rules = slices.Clone(item.Rules)
	}
	// 展开命名模板引用。
	if resolved.Output.Naming.PresetID != "" && strings.TrimSpace(resolved.Output.Naming.Template) == "" {
		item, ok := s.getLocked(resolved.Output.Naming.PresetID)
		if !ok || item.Kind != KindNaming {
			return libricore.Recipe{}, nil, apperr.New(apperr.CodePresetInvalid, "referenced naming preset not found").WithParam("id", resolved.Output.Naming.PresetID)
		}
		resolved.Output.Naming.Template = item.Template
	}

	return resolved, s.ruleDefsLocked(), nil
}

// Save 创建或更新用户预设；若修改内置预设的启停/顺序，仅更新覆盖表；若试图修改内置正文则报错提示复制。
func (s *Store) Save(in Item) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !isValidKind(in.Kind) {
		return Item{}, apperr.New(apperr.CodePresetInvalid, "invalid preset kind")
	}

	// 若针对内置预设仅调整启用状态与排序，记录到 builtin-overrides.json。
	if base, isBuiltin := s.builtinByID[in.ID]; isBuiltin {
		if builtinContentModified(base, in) {
			return Item{}, apperr.New(apperr.CodePresetReadOnly, "builtin presets are read-only; duplicate to edit")
		}
		en := in.Enabled
		ord := in.Order
		prevOverride, hadOverride := s.overrides[in.ID]
		s.overrides[in.ID] = builtinOverride{Enabled: &en, Order: &ord}
		if err := s.saveOverridesLocked(); err != nil {
			if hadOverride {
				s.overrides[in.ID] = prevOverride
			} else {
				delete(s.overrides, in.ID)
			}
			return Item{}, apperr.Wrap(apperr.CodeInternal, "save builtin overrides", err)
		}
		return s.applyBuiltinOverrideLocked(base), nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	item := in
	item.Schema = SchemaPreset
	item.Version = SchemaVersion
	item.Builtin = false
	item.BrokenRefs = nil
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" {
		return Item{}, apperr.New(apperr.CodePresetInvalid, "preset name is required")
	}

	if item.ID == "" {
		item.ID = "user:" + uuid.NewV7().String()
		item.CreatedAt = now
	} else {
		if !isValidUserPresetID(item.ID) {
			return Item{}, apperr.New(apperr.CodePresetInvalid, "invalid user preset id")
		}
		if existing, ok := s.userItems[item.ID]; ok && existing.CreatedAt != "" {
			item.CreatedAt = existing.CreatedAt
		} else if item.CreatedAt == "" {
			item.CreatedAt = now
		}
	}
	item.UpdatedAt = now

	if err := validateItem(item); err != nil {
		return Item{}, err
	}
	if err := s.writeUserItemLocked(item); err != nil {
		return Item{}, apperr.Wrap(apperr.CodeInternal, "persist user preset", err)
	}
	s.userItems[item.ID] = item
	return s.decorateLocked(item), nil
}

// Duplicate 将任意内置或用户预设复制为新的可编辑用户副本。
func (s *Store) Duplicate(id, newName string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	src, ok := s.getLocked(id)
	if !ok {
		return Item{}, apperr.New(apperr.CodeNotFound, "preset not found").WithParam("id", id)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	copyItem := src
	copyItem.ID = "user:" + uuid.NewV7().String()
	copyItem.Builtin = false
	copyItem.NameKey = ""
	if strings.TrimSpace(newName) != "" {
		copyItem.Name = strings.TrimSpace(newName)
	} else if copyItem.Name != "" {
		copyItem.Name += " (Copy)"
	} else {
		copyItem.Name = strings.TrimPrefix(src.ID, "builtin:") + " (Copy)"
	}
	copyItem.CreatedAt = now
	copyItem.UpdatedAt = now
	copyItem.BrokenRefs = nil

	if err := s.writeUserItemLocked(copyItem); err != nil {
		return Item{}, apperr.Wrap(apperr.CodeInternal, "persist duplicated preset", err)
	}
	s.userItems[copyItem.ID] = copyItem
	return s.decorateLocked(copyItem), nil
}

// Delete 删除用户预设（内置预设拒绝删除；被配方引用的预设仍可删除，引用方会自动标记 brokenRefs）。
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, isBuiltin := s.builtinByID[id]; isBuiltin {
		return apperr.New(apperr.CodePresetReadOnly, "cannot delete builtin preset")
	}
	item, ok := s.userItems[id]
	if !ok {
		return apperr.New(apperr.CodeNotFound, "preset not found").WithParam("id", id)
	}
	p := s.userItemPath(item.Kind, item.ID)
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return apperr.Wrap(apperr.CodeInternal, "delete preset file", err)
	}
	delete(s.userItems, id)
	return nil
}

// RestoreDefaults 只重置内置预设的启用状态与顺序，完全不触碰任何用户预设。
func (s *Store) RestoreDefaults() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.overrides = make(map[string]builtinOverride)
	p := s.overridesPath()
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return apperr.Wrap(apperr.CodeInternal, "remove builtin overrides", err)
	}
	return nil
}

func (s *Store) reloadLocked() {
	s.overrides = make(map[string]builtinOverride)
	s.userItems = make(map[string]Item)
	s.corruptFiles = nil

	if raw, err := storage.ReadRegularFileBounded(s.overridesPath(), MaxImportFileBytes); err == nil {
		if uErr := json.Unmarshal(storage.StripUTF8BOM(raw), &s.overrides); uErr != nil {
			s.backupCorrupt(s.overridesPath())
		}
	}

	for _, sub := range []struct {
		kind string
		dir  string
	}{
		{KindRule, "rules"},
		{KindCleanSet, "cleansets"},
		{KindNaming, "naming"},
		{KindRecipe, "recipes"},
	} {
		dir := filepath.Join(storage.PresetsDir(s.rootDir), sub.dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			full := filepath.Join(dir, e.Name())
			raw, rErr := storage.ReadRegularFileBounded(full, MaxImportFileBytes)
			if rErr != nil {
				continue
			}
			item, migErr := decodeAndMigratePreset(raw, full)
			if migErr != nil {
				s.backupCorrupt(full)
				continue
			}
			item.Builtin = false
			s.userItems[item.ID] = item
		}
	}
}

func (s *Store) listLocked(kind string) []Item {
	var out []Item
	for _, b := range s.builtins {
		if kind != "" && b.Kind != kind {
			continue
		}
		out = append(out, s.decorateLocked(s.applyBuiltinOverrideLocked(b)))
	}
	for _, u := range s.userItems {
		if kind != "" && u.Kind != kind {
			continue
		}
		out = append(out, s.decorateLocked(u))
	}
	slices.SortStableFunc(out, func(a, b Item) int {
		if a.Kind != b.Kind {
			return strings.Compare(a.Kind, b.Kind)
		}
		if a.Order != b.Order {
			return a.Order - b.Order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (s *Store) getLocked(id string) (Item, bool) {
	if b, ok := s.builtinByID[id]; ok {
		return s.decorateLocked(s.applyBuiltinOverrideLocked(b)), true
	}
	if u, ok := s.userItems[id]; ok {
		return s.decorateLocked(u), true
	}
	return Item{}, false
}

func (s *Store) applyBuiltinOverrideLocked(b Item) Item {
	ov, ok := s.overrides[b.ID]
	if !ok {
		return b
	}
	if ov.Enabled != nil {
		b.Enabled = *ov.Enabled
	}
	if ov.Order != nil {
		b.Order = *ov.Order
	}
	return b
}

func (s *Store) decorateLocked(item Item) Item {
	if item.Kind != KindRecipe {
		return item
	}
	var broken []string
	exists := func(id, wantKind string) bool {
		if b, ok := s.builtinByID[id]; ok && b.Kind == wantKind {
			return true
		}
		if u, ok := s.userItems[id]; ok && u.Kind == wantKind {
			return true
		}
		return false
	}
	if item.Recognition != nil {
		for _, rid := range item.Recognition.Rules {
			if !exists(rid, KindRule) {
				broken = append(broken, rid)
			}
		}
	}
	if item.Clean != nil && item.Clean.Set != "" && !exists(item.Clean.Set, KindCleanSet) {
		broken = append(broken, item.Clean.Set)
	}
	if item.Output != nil && item.Output.Naming.PresetID != "" && !exists(item.Output.Naming.PresetID, KindNaming) {
		broken = append(broken, item.Output.Naming.PresetID)
	}
	item.BrokenRefs = broken
	return item
}

func (s *Store) writeUserItemLocked(item Item) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return storage.WriteManagedPrivateFile(s.rootDir, s.userItemPath(item.Kind, item.ID), raw)
}

func (s *Store) saveOverridesLocked() error {
	raw, err := json.Marshal(s.overrides)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return storage.WriteManagedPrivateFile(s.rootDir, s.overridesPath(), raw)
}

func (s *Store) overridesPath() string {
	return filepath.Join(storage.PresetsDir(s.rootDir), "builtin-overrides.json")
}

func isValidUserPresetID(id string) bool {
	if !strings.HasPrefix(id, "user:") {
		return false
	}
	suffix := strings.TrimPrefix(id, "user:")
	if suffix == "" || len(suffix) > 96 || strings.Contains(suffix, "..") {
		return false
	}
	for _, r := range suffix {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
		if !ok {
			return false
		}
	}
	return true
}

func (s *Store) userItemPath(kind, id string) string {
	sub := kindDirName(kind)
	safeID := strings.ReplaceAll(id, ":", "_")
	return filepath.Join(storage.PresetsDir(s.rootDir), sub, safeID+".json")
}

func (s *Store) backupCorrupt(path string) {
	if corrupt, err := storage.QuarantineFile(path, "corrupt", time.Now()); err == nil && corrupt != "" {
		s.corruptFiles = append(s.corruptFiles, corrupt)
	}
}
