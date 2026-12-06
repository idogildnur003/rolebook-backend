package main

import (
	"reflect"
	"testing"

	"github.com/elad/rolebook-backend/internal/catalog"
	"github.com/elad/rolebook-backend/internal/model"
)

var testMappings = []idMapping{
	{Old: "gold-pieces", New: "gold-piece"},
	{Old: "arrows", New: "arrows-20"},
	{Old: "oil-flask", New: "oil"},
	{Old: "oil-flask-shop", New: "oil"},
}

func name(id string) string { return "N:" + id }

func TestRewriteInventory(t *testing.T) {
	tests := []struct {
		name        string
		in, want    []model.PlayerInventoryItem
		wantChanges int
	}{
		{
			name:        "renames, sets catalog name, keeps quantity",
			in:          []model.PlayerInventoryItem{{EquipmentID: "gold-pieces", Name: "Gold Pieces", Quantity: 118}},
			want:        []model.PlayerInventoryItem{{EquipmentID: "gold-piece", Name: "N:gold-piece", Quantity: 118}},
			wantChanges: 1,
		},
		{
			name:        "keeps the exact count when the new entry is a pack",
			in:          []model.PlayerInventoryItem{{EquipmentID: "arrows", Quantity: 36}},
			want:        []model.PlayerInventoryItem{{EquipmentID: "arrows-20", Name: "N:arrows-20", Quantity: 36}},
			wantChanges: 1,
		},
		{
			name: "merges two old ids that map to one new id",
			in: []model.PlayerInventoryItem{
				{EquipmentID: "oil-flask", Quantity: 1},
				{EquipmentID: "dagger", Name: "Dagger", Quantity: 2},
				{EquipmentID: "oil-flask-shop", Quantity: 4},
			},
			want: []model.PlayerInventoryItem{
				{EquipmentID: "oil", Name: "N:oil", Quantity: 5},
				{EquipmentID: "dagger", Name: "Dagger", Quantity: 2},
			},
			wantChanges: 2,
		},
		{
			name: "merges into an existing entry for the new id",
			in: []model.PlayerInventoryItem{
				{EquipmentID: "gold-pieces", Quantity: 3},
				{EquipmentID: "gold-piece", Name: "Gold Piece", Quantity: 10},
			},
			want:        []model.PlayerInventoryItem{{EquipmentID: "gold-piece", Name: "N:gold-piece", Quantity: 13}},
			wantChanges: 2,
		},
		{
			name: "untouched inventory reports no changes",
			in:   []model.PlayerInventoryItem{{EquipmentID: "dagger", Name: "Dagger", Quantity: 1}},
			want: []model.PlayerInventoryItem{{EquipmentID: "dagger", Name: "Dagger", Quantity: 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changes := rewriteInventory(tt.in, testMappings, name)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("inventory = %+v, want %+v", got, tt.want)
			}
			if len(changes) != tt.wantChanges {
				t.Errorf("changes = %q, want %d", changes, tt.wantChanges)
			}
		})
	}
}

func TestRewriteIDList(t *testing.T) {
	got, changes := rewriteIDList([]string{"arrows", "dagger", "oil-flask", "oil-flask-shop"}, testMappings)
	want := []string{"arrows-20", "dagger", "oil"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
	if len(changes) != 3 {
		t.Errorf("changes = %q, want 3", changes)
	}
	if _, changes := rewriteIDList([]string{"dagger"}, testMappings); len(changes) != 0 {
		t.Errorf("untouched list reported changes: %q", changes)
	}
}

// TestMappingsMatchCatalog guards the real mapping table against the embedded
// catalog: every target exists and every source is really gone.
func TestMappingsMatchCatalog(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateMappings(idMappings, func(id string) bool { return c.GetEquipment(id) != nil }); err != nil {
		t.Fatal(err)
	}
}
