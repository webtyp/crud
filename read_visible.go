package crud

import (
	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/storage"
)

// ErrRecordNotFound answers a read by id of a record that does not exist or that the entity's Read rule does not
// show to this user: the two look the same, so a hidden record cannot be told apart from a missing one.
const ErrRecordNotFound model.NotFound = "record not found"

// readVisible reads into row the record with id, only when the entity's Read rule would list it for the caller. The
// rule gets the stored record as its filter (a rule that needs the patient or the visit finds it there), and the
// store answers with the rule's conditions plus the record's own key: no row back means the rule hides it.
func readVisible(ctx router.Context, module string, entity StoredEntity, schemaFields []model.Field, id string, row model.Model) error {
	if err := entity.Store.ReadOne(row, id); err != nil {
		return err
	}
	if entity.Search == nil {
		return nil
	}
	conds, err := entity.Search(currentUserOf(ctx, module), row)
	if err != nil {
		return err
	}
	for _, c := range conds {
		if c.Logic() == "OR" {
			return ErrOrCondition
		}
	}
	ptrs := row.Pointers()
	for i, f := range schemaFields {
		if !f.IsPK() {
			continue
		}
		switch v := ptrs[i].(type) {
		case *string:
			conds = append(conds, storage.Eq(f.Name, *v))
		case *int64:
			conds = append(conds, storage.Eq(f.Name, *v))
		}
	}
	found := false
	err = entity.Store.ReadAll(
		func() model.Model { return entity.NewList().Append().(model.Model) },
		Query{Conditions: conds, Limit: 1},
		func(model.Model) { found = true },
	)
	if err != nil {
		return err
	}
	if !found {
		return ErrRecordNotFound
	}
	return nil
}
