package tests

import (
	"testing"

	"webtyp.com/crud"
	"webtyp.com/crud/migrate"
	"webtyp.com/ddl"
)

// Migrate creates record_version.
func TestMigrate_CreatesRecordVersion(t *testing.T) {
	tables, err := ddl.Capture([]ddl.Step{{Name: "migrate", Run: migrate.Migrate}})
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if len(tables) != 1 || tables[0].Model.ModelName() != crud.VersionModel.Name {
		t.Fatalf("got %+v, want record_version", tables)
	}
}
