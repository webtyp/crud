package tests

import (
	"testing"

	"webtyp.com/crud"
	"webtyp.com/model"
)

// tenantFilter is the filter that let a caller read another tenant's clinical records (audit A6): the client wrote
// tenant_id and the read rule trusted it.
type tenantFilter struct {
	TenantId string
}

func (f *tenantFilter) ModelName() string { return "tenant_filter" }
func (f *tenantFilter) IsNil() bool       { return f == nil }
func (f *tenantFilter) Schema() []model.Field {
	return []model.Field{{Name: "tenant_id", Type: model.Text(), OmitEmpty: true}}
}
func (f *tenantFilter) Pointers() []any                  { return []any{&f.TenantId} }
func (f *tenantFilter) EncodeFields(w model.FieldWriter) { w.String("tenant_id", f.TenantId) }
func (f *tenantFilter) DecodeFields(r model.FieldReader) { f.TenantId, _ = r.String("tenant_id") }

type clientTenantModule struct{}

func (m *clientTenantModule) ModelName() string { return "filtertest" }
func (m *clientTenantModule) MountOperations(reg crud.Registry) {
	reg.AddReadOnlyEntity(&mockRecord{}, func() model.Model { return &tenantFilter{} }, func(c crud.CurrentUser, args crud.ReadArgs, filter model.Model) (model.ModelSlice, error) {
		return &mockRecordList{}, nil
	})
}
func (m *clientTenantModule) Definition() model.ModuleDefinition {
	return model.ModuleDefinition{Name: "filtertest", Entities: []model.Definition{{
		Name: "mock", Wire: true, Allow: model.Read, Rules: model.Rules{Read: model.AddMyBusinessRule}}}}
}

// TestMount_FilterWithTenantFails: the tenant is the installation's (Deps.TenantID), never the caller's. A read model
// whose filter carries tenant_id must not mount: a rule that trusts it serves any tenant's rows to anyone.
func TestMount_FilterWithTenantFails(t *testing.T) {
	err := crud.Mount(nil, nil, nil, &clientTenantModule{})
	if err != crud.ErrClientTenant {
		t.Fatalf("a read-only entity whose filter carries tenant_id must fail to mount with ErrClientTenant, got %v", err)
	}
}
