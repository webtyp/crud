package crud

import (

	"webtyp.com/fmt"
	"webtyp.com/model"
)

// validateIDs centralizes ID boundary security for Update and Delete:
// enforces batch size limits, non-empty IDs, trims whitespace, caps ID length, and rejects duplicate IDs.
func validateIDs(ids []string, hasEmpty, tooMany bool) error {
	if tooMany || len(ids) > MaxPage {
		return ErrBatchTooLarge
	}
	if hasEmpty {
		return ErrInvalidID
	}
	if len(ids) == 0 {
		return ErrNoIDs
	}
	for i := 0; i < len(ids); i++ {
		trimmed := fmt.TrimSpace(ids[i])
		if trimmed == "" || len(trimmed) > MaxID {
			return ErrInvalidID
		}
	}
	return nil
}

// validateReadArgs rejects oversized arguments (never truncates them), caps the limit
// and validates the typed filter against its schema.
func validateReadArgs(a *ReadArgs) error {
	if len(a.ID) > MaxID {
		return ErrInvalidID
	}
	if len(a.Search) > MaxSearch || len(a.After) > MaxAfter {
		return ErrArgTooLong
	}
	a.Limit = Cap(a.Limit)
	if a.Filter == nil {
		return nil
	}
	return validateFilter(a.Filter)
}

// validateFilter checks the fields a caller sent as a filter. A filter is a record of the entity with only some fields set, so nothing
// is required (no key, no NotNull): only a field that carries a value is checked against its limits, and a server-only field must be empty.
func validateFilter(f model.Model) error {
	schema := f.Schema()
	if err := serverOnlyFieldWritten(schema, f); err != nil {
		return err
	}
	ptrs := f.Pointers()
	for i, field := range schema {
		if field.ServerOnly || field.Type == nil {
			continue
		}
		switch field.Type.Storage() {
		case model.FieldText, model.FieldRaw:
			val, _ := model.ReadStringPtr(ptrs[i])
			if val == "" {
				continue
			}
			if err := field.Validate(val); err != nil {
				return err
			}
		}
	}
	return nil
}

// serverOnlyFieldWritten answers ErrServerOnlyField on the first server-only field rec carries a value in, naming that field.
func serverOnlyFieldWritten(schema []model.Field, rec model.Fielder) error {
	return restrictedFieldWritten(schema, rec, func(f model.Field) bool { return f.ServerOnly }, ErrServerOnlyField)
}

// hiddenFieldWritten answers ErrHiddenField on the first field hidden from the record owner that rec carries a value in, naming that field.
func hiddenFieldWritten(schema []model.Field, rec model.Fielder) error {
	return restrictedFieldWritten(schema, rec, func(f model.Field) bool { return f.HiddenFromRecordOwner }, ErrHiddenField)
}

func restrictedFieldWritten(schema []model.Field, rec model.Fielder, match func(model.Field) bool, cause model.Invalid) error {
	ptrs := rec.Pointers()
	for i := range schema {
		if !match(schema[i]) {
			continue
		}
		ft := schema[i].Type.Storage()
		switch ft {
		case model.FieldText, model.FieldRaw:
			if v, _ := model.ReadStringPtr(ptrs[i]); v != "" {
				return &model.FieldError{Field: schema[i].Name, Err: cause}
			}
		default:
			if !model.IsZeroPtr(ptrs[i], ft) {
				return &model.FieldError{Field: schema[i].Name, Err: cause}
			}
		}
	}
	return nil
}

func validateHiddenCreateBatch(schema []model.Field, list model.ModelSlice) error {
	for i := 0; i < list.Len(); i++ {
		if err := hiddenFieldWritten(schema, list.At(i)); err != nil {
			return err
		}
	}
	return nil
}

func validateHiddenUpdateFields(schema []model.Field, fields []string) error {
	for _, f := range fields {
		for k := range schema {
			if schema[k].Name == f && schema[k].HiddenFromRecordOwner {
				return &model.FieldError{Field: f, Err: ErrHiddenField}
			}
		}
	}
	return nil
}

// validateCreateBatch checks batch size limits and executes declarative schema validation
// on every record in the batch prior to database persistence. fillKey runs after ServerOnly
// is checked so server-minted single keys do not trip ServerOnly or fail ValidateInput.
func validateCreateBatch(schema []model.Field, list model.ModelSlice, tooMany bool, fillKey func(model.Model)) error {
	if tooMany || list.Len() > MaxPage {
		return ErrBatchTooLarge
	}
	if list.Len() == 0 {
		return ErrNoRecords
	}
	for i := 0; i < list.Len(); i++ {
		elem := list.At(i)
		if err := serverOnlyFieldWritten(schema, elem); err != nil {
			return err
		}
		if fillKey != nil {
			fillKey(elem.(model.Model))
		}
		if err := model.ValidateInput(model.ActionCreate, elem); err != nil {
			return err
		}
	}
	return nil
}

// validateUpdateFields verifies that fields are specified, not duplicated, exist in schema,
// are not immutable (id/PK/tenant_id), and validates the carrier record's updated field values.
func validateUpdateFields(schema []model.Field, fields []string, rec model.Model) error {
	if len(fields) == 0 {
		return ErrNoFields
	}
	ptrs := rec.Pointers()
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if f == "id" || f == FieldTenant {
			return ErrInvalidField
		}
		for j := 0; j < i; j++ {
			if fields[j] == f {
				return ErrInvalidField
			}
		}
		idx := -1
		for k := range schema {
			if schema[k].Name == f {
				idx = k
				break
			}
		}
		if idx == -1 {
			return ErrUnknownField
		}
		field := &schema[idx]
		if field.IsPK() || field.IsRevision() {
			return ErrInvalidField
		}
		if field.ServerOnly {
			return &model.FieldError{Field: field.Name, Err: ErrServerOnlyField}
		}
		ft := field.Type.Storage()
		switch ft {
		case model.FieldText, model.FieldRaw:
			val, _ := model.ReadStringPtr(ptrs[idx])
			if err := field.Validate(val); err != nil {
				return err
			}
		default:
			if field.NotNull && model.IsZeroPtr(ptrs[idx], ft) {
				return &model.FieldError{Field: field.Name, Err: fmt.Err(field.Name, "required")}
			}
		}
	}
	return nil
}
