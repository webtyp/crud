package tests

import (
	"errors"
	"testing"

	"webtyp.com/crud"
	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/time"
)

type vRec struct {
	ID   string
	Name string
	Note string
	keep model.Days
}

func (m *vRec) ModelName() string        { return "v" }
func (m *vRec) Allow() model.Action      { return model.AllActions }
func (m *vRec) IsNil() bool              { return m == nil }
func (m *vRec) KeepVersions() model.Days { return m.keep }
func (m *vRec) EncodeFields(w model.FieldWriter) {
	w.String("id", m.ID)
	w.String("name", m.Name)
	w.String("note", m.Note)
}
func (m *vRec) DecodeFields(r model.FieldReader) {
	if v, ok := r.String("id"); ok {
		m.ID = v
	}
	if v, ok := r.String("name"); ok {
		m.Name = v
	}
	if v, ok := r.String("note"); ok {
		m.Note = v
	}
}
func (m *vRec) Schema() []model.Field {
	return []model.Field{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true, AutoInc: true}},
		{Name: "name", Type: model.Text()},
		{Name: "note", Type: model.Text()},
	}
}
func (m *vRec) Pointers() []any { return []any{&m.ID, &m.Name, &m.Note} }

type vRecList []*vRec

func (l *vRecList) Len() int         { return len(*l) }
func (l *vRecList) At(i int) model.Fielder     { return (*l)[i] }
func (l *vRecList) Append() model.Fielder      { r := &vRec{keep: 30}; *l = append(*l, r); return r }
func (l *vRecList) IsNil() bool      { return l == nil }
func (l *vRecList) EncodeFields(model.FieldWriter) {}
func (l *vRecList) DecodeFields(model.FieldReader) {}

type vRecWithRev struct {
	vRec
	Revision int64
}

func (m *vRecWithRev) Schema() []model.Field {
	return append(m.vRec.Schema(), model.Field{Name: "revision", Type: model.Int(), DB: &model.FieldDB{Revision: true}})
}
func (m *vRecWithRev) Pointers() []any { return append(m.vRec.Pointers(), &m.Revision) }

func vOp(a model.Action) router.Operation {
	return router.Operation{Module: "tmod", Entity: "v", Action: a}
}

func mountVersioned(store crud.Store) router.Caller {
	mod := &testModule{table: crud.StoredEntity{
		Model:   &vRec{keep: 30},
		NewList: func() model.ModelSlice { return &vRecList{} },
		Store:   store,
		Rules:   declareRules(model.AllActions, 0),
	}}
	return crud.LoopbackActingAs(nil, "u1", mod)
}

func keyAt(ns int64, replica uint32) string {
	return fmt.Convert(ns).String() + "." + fmt.Convert(replica).String()
}

func allVersions(t *testing.T, store *memStore) []*crud.Version {
	t.Helper()
	var out []*crud.Version
	if err := store.ReadAll(func() model.Model { return &crud.Version{} }, crud.Query{}, func(m model.Model) {
		out = append(out, m.(*crud.Version))
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// Create plus two unkeyed updates to different fields fold into two versions: create and one coalesced update (D18).
func TestVersionsKeepEveryChange(t *testing.T) {
	store := newMemStore()
	caller := mountVersioned(store)
	var saved vRec
	var err error
	caller.Call(vOp(model.Create), &crud.CreateArgs{Records: []model.Model{&vRec{Name: "A", Note: "N1"}}}, &saved, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	caller.Call(vOp(model.Update), &crud.UpdateArgs{IDs: []string{saved.ID}, Fields: []string{"name"}, Record: &vRec{Name: "B"}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	caller.Call(vOp(model.Update), &crud.UpdateArgs{IDs: []string{saved.ID}, Fields: []string{"note"}, Record: &vRec{Note: "N2"}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	vers := allVersions(t, store)
	if len(vers) != 2 {
		t.Fatalf("got %d versions, want 2 (create + coalesced update)", len(vers))
	}
	if vers[1].Action != "update" || vers[1].Fields != "name,note" {
		t.Fatalf("second version = %+v, want update with fields name,note", vers[1])
	}
}

// Later written wins per field; an older edit delivered later stays in history with late_fields set (D23).
func TestLaterWrittenWinsPerField(t *testing.T) {
	store := newMemStore()
	caller := mountVersioned(store)
	keyed := caller.(crud.KeyedCaller)
	var saved vRec
	var err error
	t0 := int64(time.NowNano()) - 10e9
	keyed.CallWithKey(vOp(model.Create), keyAt(t0, 1), &crud.CreateArgs{Records: []model.Model{&vRec{Name: "A", Note: "initial"}}}, &saved, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	keyed.CallWithKey(vOp(model.Update), keyAt(t0+2e9, 7), &crud.UpdateArgs{IDs: []string{saved.ID}, Fields: []string{"note"}, Record: &vRec{Note: "newer"}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	keyed.CallWithKey(vOp(model.Update), keyAt(t0+1e9, 8), &crud.UpdateArgs{IDs: []string{saved.ID}, Fields: []string{"note"}, Record: &vRec{Note: "older"}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	var got vRec
	if err := store.ReadOne(&got, saved.ID); err != nil {
		t.Fatal(err)
	}
	if got.Note != "newer" {
		t.Fatalf("row Note = %q, want newer", got.Note)
	}
	vers := allVersions(t, store)
	if len(vers) != 3 || vers[2].LateFields != "note" {
		t.Fatalf("versions = %+v, want 3rd version with LateFields=note", vers)
	}
}

// Concurrent updates to different fields from different devices both apply regardless of arrival order (D23).
func TestDifferentFieldsBothApply(t *testing.T) {
	store := newMemStore()
	caller := mountVersioned(store)
	keyed := caller.(crud.KeyedCaller)
	var saved vRec
	var err error
	t0 := int64(time.NowNano()) - 10e9
	keyed.CallWithKey(vOp(model.Create), keyAt(t0, 1), &crud.CreateArgs{Records: []model.Model{&vRec{Name: "A", Note: "N1"}}}, &saved, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	keyed.CallWithKey(vOp(model.Update), keyAt(t0+2e9, 7), &crud.UpdateArgs{IDs: []string{saved.ID}, Fields: []string{"name"}, Record: &vRec{Name: "B"}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	keyed.CallWithKey(vOp(model.Update), keyAt(t0+1e9, 8), &crud.UpdateArgs{IDs: []string{saved.ID}, Fields: []string{"note"}, Record: &vRec{Note: "N2"}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	var got vRec
	if err := store.ReadOne(&got, saved.ID); err != nil {
		t.Fatal(err)
	}
	if got.Name != "B" || got.Note != "N2" {
		t.Fatalf("row = %+v, want Name=B and Note=N2", got)
	}
}

// An Idempotency-Key from the future is accepted and clamped to received_at with adjusted=true (D25).
func TestFutureKeyIsAdjusted(t *testing.T) {
	store := newMemStore()
	caller := mountVersioned(store)
	keyed := caller.(crud.KeyedCaller)
	var saved vRec
	var err error
	t0 := int64(time.NowNano()) - 10e9
	keyed.CallWithKey(vOp(model.Create), keyAt(t0, 1), &crud.CreateArgs{Records: []model.Model{&vRec{Name: "A"}}}, &saved, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	keyed.CallWithKey(vOp(model.Update), keyAt(t0+3600e9, 7), &crud.UpdateArgs{IDs: []string{saved.ID}, Fields: []string{"name"}, Record: &vRec{Name: "Future"}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	vers := allVersions(t, store)
	if len(vers) != 2 || !vers[1].Adjusted || vers[1].WrittenAt > vers[1].ReceivedAt {
		t.Fatalf("version = %+v, want Adjusted=true and WrittenAt <= ReceivedAt", vers[1])
	}
}

// Mounting a versioned table that also has a Revision field is refused (D23).
func TestVersionsRefuseRevision(t *testing.T) {
	mod := &testModule{table: crud.StoredEntity{
		Model:   &vRecWithRev{vRec: vRec{keep: 30}},
		NewList: func() model.ModelSlice { return &vRecList{} },
		Store:   newMemStore(),
		Rules:   declareRules(model.AllActions, 0),
	}}
	if err := crud.Mount(nil, nil, nil, mod); !errors.Is(err, crud.ErrVersionsWithRevision) {
		t.Fatalf("mountErr = %v, want ErrVersionsWithRevision", err)
	}
}

// Mounting a versioned table with KeepVersions <= 0 is refused (D24).
func TestVersionsNeedKeep(t *testing.T) {
	mod := &testModule{table: crud.StoredEntity{
		Model:   &vRec{keep: 0},
		NewList: func() model.ModelSlice { return &vRecList{} },
		Store:   newMemStore(),
		Rules:   declareRules(model.AllActions, 0),
	}}
	if err := crud.Mount(nil, nil, nil, mod); !errors.Is(err, crud.ErrVersionsNoKeep) {
		t.Fatalf("mountErr = %v, want ErrVersionsNoKeep", err)
	}
}

// PurgeVersions deletes only expired versions and leaves the current row intact (D24).
func TestPurgeKeepsTheRow(t *testing.T) {
	store := newMemStore()
	caller := mountVersioned(store)
	keyed := caller.(crud.KeyedCaller)
	var saved vRec
	var err error
	now := int64(time.NowNano())
	day := int64(24 * 60 * 60 * 1e9)
	keyed.CallWithKey(vOp(model.Create), keyAt(now-40*day, 1), &crud.CreateArgs{Records: []model.Model{&vRec{Name: "A"}}}, &saved, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	keyed.CallWithKey(vOp(model.Update), keyAt(now, 1), &crud.UpdateArgs{IDs: []string{saved.ID}, Fields: []string{"name"}, Record: &vRec{Name: "B"}}, nil, func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	if err := crud.PurgeVersions(store, "v", now-30*day); err != nil {
		t.Fatal(err)
	}
	vers := allVersions(t, store)
	if len(vers) != 1 || vers[0].Action != "update" {
		t.Fatalf("versions after purge = %+v, want only today's update", vers)
	}
	var got vRec
	if err := store.ReadOne(&got, saved.ID); err != nil || got.Name != "B" {
		t.Fatalf("row after purge = %+v (%v), want Name=B", got, err)
	}
}
