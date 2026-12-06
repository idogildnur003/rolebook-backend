package main

import (
	"fmt"

	"github.com/elad/rolebook-backend/internal/model"
)

// idMapping maps a removed catalog id to its replacement.
type idMapping struct {
	Old string
	New string
}

// idMappings covers every removed id still referenced in prod (checked
// 2026-12-07), plus the other coin types alongside gold and silver.
// Quantities are kept as they are.
var idMappings = []idMapping{
	{Old: "gold-pieces", New: "gold-piece"},
	{Old: "silver-pieces", New: "silver-piece"},
	{Old: "copper-pieces", New: "copper-piece"},
	{Old: "electrum-pieces", New: "electrum-piece"},
	{Old: "platinum-pieces", New: "platinum-piece"},
	{Old: "crossbow-bolts-20", New: "bolts-20"},
	{Old: "arrows", New: "arrow"},
	{Old: "playing-card-set", New: "playing-cards-set"},
	{Old: "oil-flask-shop", New: "oil"},
	{Old: "oil-flask", New: "oil"},
	{Old: "perfume-vial", New: "perfume"},
	{Old: "ink-1-ounce-bottle", New: "ink"},
	{Old: "studded-leather", New: "studded-leather-armor"},
	{Old: "clothes-costume", New: "costume"},
	{Old: "mirror-steel", New: "mirror"},
	{Old: "crystal", New: "crystal-arcane-focus"},
	{Old: "plate", New: "plate-armor"},
}

func mappingIndex(ms []idMapping) map[string]idMapping {
	idx := make(map[string]idMapping, len(ms))
	for _, m := range ms {
		idx[m.Old] = m
	}
	return idx
}

func oldIDs(ms []idMapping) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Old
	}
	return out
}

// validateMappings checks that every target exists in the catalog and no old
// id is still a catalog entry (it would then not be broken).
func validateMappings(ms []idMapping, inCatalog func(string) bool) error {
	for _, m := range ms {
		if !inCatalog(m.New) {
			return fmt.Errorf("mapping %s -> %s: target not in catalog", m.Old, m.New)
		}
		if inCatalog(m.Old) {
			return fmt.Errorf("mapping %s -> %s: old id is still in the catalog", m.Old, m.New)
		}
	}
	return nil
}

// rewriteInventory returns the inventory with old ids replaced and names set to
// the new catalog name; quantities are unchanged. An item whose new id is
// already in the inventory is merged into that entry (quantities summed), since
// inventory holds one entry per equipmentId. Changes describes each rewrite;
// it is empty when nothing changed.
func rewriteInventory(inv []model.PlayerInventoryItem, ms []idMapping, newName func(string) string) ([]model.PlayerInventoryItem, []string) {
	idx := mappingIndex(ms)
	out := make([]model.PlayerInventoryItem, 0, len(inv))
	pos := make(map[string]int, len(inv))
	var changes []string
	for _, item := range inv {
		if m, ok := idx[item.EquipmentID]; ok {
			qty := item.Quantity
			desc := fmt.Sprintf("%s -> %s x%d", item.EquipmentID, m.New, qty)
			item = model.PlayerInventoryItem{EquipmentID: m.New, Name: newName(m.New), Quantity: qty}
			if i, dup := pos[m.New]; dup {
				out[i].Quantity += qty
				desc += fmt.Sprintf(" (merged, now x%d)", out[i].Quantity)
				changes = append(changes, desc)
				continue
			}
			changes = append(changes, desc)
		} else if i, dup := pos[item.EquipmentID]; dup {
			// An untouched item that a rewritten one already claimed.
			out[i].Quantity += item.Quantity
			changes = append(changes, fmt.Sprintf("%s x%d merged, now x%d", item.EquipmentID, item.Quantity, out[i].Quantity))
			continue
		}
		pos[item.EquipmentID] = len(out)
		out = append(out, item)
	}
	return out, changes
}

// rewriteIDList replaces old ids in a plain id list, dropping any duplicate the
// rewrite creates.
func rewriteIDList(ids []string, ms []idMapping) ([]string, []string) {
	idx := mappingIndex(ms)
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	var changes []string
	for _, id := range ids {
		if m, ok := idx[id]; ok {
			changes = append(changes, id+" -> "+m.New)
			id = m.New
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, changes
}
