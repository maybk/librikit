package preset

import (
	"maps"
	"time"

	"librikit/internal/apperr"
)

// Reorder 批量原子更新指定类别预设的顺序（内置覆盖表合并写盘一次，失败时完整回滚内存与磁盘）。
func (s *Store) Reorder(kind string, orderedIDs []string) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !isValidKind(kind) {
		return nil, apperr.New(apperr.CodePresetInvalid, "invalid preset kind")
	}

	existing := s.listLocked(kind)
	if len(existing) == 0 {
		return existing, nil
	}

	byID := make(map[string]Item, len(existing))
	for _, item := range existing {
		byID[item.ID] = item
	}

	// 按入参去重保留合法 ID，再补齐同类别未列出的其余预设，避免漏项或乱序丢失。
	finalOrder := make([]string, 0, len(existing))
	seen := make(map[string]bool, len(existing))
	for _, id := range orderedIDs {
		if len(finalOrder) == len(existing) {
			break
		}
		if seen[id] {
			continue
		}
		if _, ok := byID[id]; !ok {
			continue
		}
		seen[id] = true
		finalOrder = append(finalOrder, id)
	}
	for _, item := range existing {
		if !seen[item.ID] {
			finalOrder = append(finalOrder, item.ID)
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	prevOverrides := maps.Clone(s.overrides)
	prevUserItems := make(map[string]Item)
	changedUserItems := make([]Item, 0)
	overridesDirty := false

	for idx, id := range finalOrder {
		cur := byID[id]
		nextOrder := (idx + 1) * 10
		if cur.Order == nextOrder {
			continue
		}
		if base, isBuiltin := s.builtinByID[id]; isBuiltin {
			if cur.Enabled == base.Enabled && nextOrder == base.Order {
				delete(s.overrides, id)
			} else {
				en := cur.Enabled
				ord := nextOrder
				s.overrides[id] = builtinOverride{Enabled: &en, Order: &ord}
			}
			overridesDirty = true
			continue
		}
		if userItem, ok := s.userItems[id]; ok {
			prevUserItems[id] = userItem
			updated := userItem
			updated.Order = nextOrder
			updated.UpdatedAt = now
			changedUserItems = append(changedUserItems, updated)
		}
	}

	if !overridesDirty && len(changedUserItems) == 0 {
		return existing, nil
	}

	writtenUsers := make([]string, 0, len(changedUserItems))
	rollback := func() {
		s.overrides = prevOverrides
		for _, id := range writtenUsers {
			if prev, ok := prevUserItems[id]; ok {
				s.userItems[id] = prev
				_ = s.writeUserItemLocked(prev)
			}
		}
	}

	for _, updated := range changedUserItems {
		if err := s.writeUserItemLocked(updated); err != nil {
			rollback()
			return nil, apperr.Wrap(apperr.CodeInternal, "persist reordered user preset", err)
		}
		s.userItems[updated.ID] = updated
		writtenUsers = append(writtenUsers, updated.ID)
	}

	if overridesDirty {
		if err := s.saveOverridesLocked(); err != nil {
			rollback()
			return nil, apperr.Wrap(apperr.CodeInternal, "save builtin overrides", err)
		}
	}

	return s.listLocked(kind), nil
}
