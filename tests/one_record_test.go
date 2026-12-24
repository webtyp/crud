package tests

import (
	"strings"
	"testing"

	"webtyp.com/crud"
	"webtyp.com/model"
)

// oneRecordRec is tRec declared with OneRecordPerTenant (definitionc generates this method).
type oneRecordRec struct{ tRec }

func (*oneRecordRec) OneRecordPerTenant() bool { return true }

// A table that keeps one record per organization takes its first record and refuses a second: the person edits the
// one it has.
func TestCreate_ATableWithOneRecordPerTenantRefusesASecond(t *testing.T) {
	mod := searchModule(&oneRecordRec{}, newMemStore(), nil)
	caller := crud.LoopbackActingAs(nil, "u1", mod)
	var err error
	caller.Call(operationOf(model.Create), &crud.CreateArgs{Records: []model.Model{&tRec{Name: "first"}}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatalf("first record: %v", err)
	}
	caller.Call(operationOf(model.Create), &crud.CreateArgs{Records: []model.Model{&tRec{Name: "second"}}}, nil, func(e error) { err = e })
	if err == nil || !strings.Contains(err.Error(), string(crud.ErrOneRecordOnly)) {
		t.Fatalf("second record: err = %v, want %q", err, crud.ErrOneRecordOnly)
	}
}
