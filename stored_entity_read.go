package crud

import (
	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/storage"
)

func readRecordsHandler(module string, entity StoredEntity, schemaFields []model.Field) func(ctx router.Context) {
	return func(ctx router.Context) {
		args := ReadArgs{}
		if entity.Search != nil {
			args.Filter = entity.NewList().Append().(model.Model) // the entity is its own filter
		}
		if err := ctx.Decode(&args); err != nil {
			router.WriteError(ctx, ErrCannotRead)
			return
		}
		if err := validateReadArgs(&args); err != nil {
			router.WriteError(ctx, err)
			return
		}

		if args.ID != "" {
			list := entity.NewList()
			r2 := list.Append().(model.Model)
			if err := readVisible(ctx, module, entity, schemaFields, args.ID, r2); err != nil {
				router.WriteError(ctx, err)
				return
			}
			if currentUserOf(ctx, module).Use == model.SeesOwnRecords {
				clearHiddenFields(schemaFields, r2)
			}
			if enc, ok := list.(model.Encodable); ok {
				if err := ctx.Encode(enc); err != nil {
					router.WriteError(ctx, err)
				}
			}
			return
		}

		textConds := textSearchConditions(args.Search)
		if len(textConds) == 0 && listsOnlyAfterSearch(entity.Model) {
			if enc, ok := entity.NewList().(model.Encodable); ok {
				if err := ctx.Encode(enc); err != nil {
					router.WriteError(ctx, err)
				}
			}
			return
		}
		if len(textConds) > 0 && len(model.TextSearchFields(schemaFields)) == 0 {
			router.WriteError(ctx, ErrNoSearchField)
			return
		}

		var conds []storage.Condition
		if entity.Search != nil {
			hooks, err := entity.Search(currentUserOf(ctx, module), args.Filter)
			if err != nil {
				router.WriteError(ctx, err)
				return
			}
			for _, c := range hooks {
				if c.Logic() == "OR" {
					router.WriteError(ctx, ErrOrCondition)
					return
				}
			}
			conds = append(conds, hooks...)
		}
		conds = append(conds, textConds...)

		limit := Cap(args.Limit)
		q := Query{
			Conditions: conds,
			After:      args.After,
			Limit:      limit,
		}

		list := entity.NewList()

		hideInternal := currentUserOf(ctx, module).Use == model.SeesOwnRecords
		err := entity.Store.ReadAll(
			func() model.Model { return entity.NewList().Append().(model.Model) },
			q,
			func(m model.Model) {
				row := list.Append().(model.Model)
				copyRecord(m, row)
				if hideInternal {
					clearHiddenFields(schemaFields, row)
				}
			},
		)

		if err != nil {
			router.WriteError(ctx, err)
			return
		}

		if enc, ok := list.(model.Encodable); ok {
			if err := ctx.Encode(enc); err != nil {
				router.WriteError(ctx, err)
			}
		}
	}
}

func copyRecord(src, dst model.Model) {
	n := len(src.Pointers())
	for i := 0; i < n; i++ {
		copyField(src, dst, i)
	}
}

// copyNamed copies the fields named in names from src to dst (same model).
func copyNamed(src, dst model.Model, names []string) {
	for i, f := range src.Schema() {
		if contains(names, f.Name) {
			copyField(src, dst, i)
		}
	}
}

func copyField(src, dst model.Model, i int) {
	srcPtrs := src.Pointers()
	dstPtrs := dst.Pointers()
	if i >= len(srcPtrs) || i >= len(dstPtrs) {
		return
	}
	if true {
		switch s := srcPtrs[i].(type) {
		case *string:
			*dstPtrs[i].(*string) = *s
		case *int64:
			*dstPtrs[i].(*int64) = *s
		case *int:
			*dstPtrs[i].(*int) = *s
		case *bool:
			*dstPtrs[i].(*bool) = *s
		case *float64:
			*dstPtrs[i].(*float64) = *s
		case *float32:
			*dstPtrs[i].(*float32) = *s
		case *[]string:
			*dstPtrs[i].(*[]string) = *s
		case *[]int:
			*dstPtrs[i].(*[]int) = *s
		case *[]int64:
			*dstPtrs[i].(*[]int64) = *s
		case *[]float64:
			*dstPtrs[i].(*[]float64) = *s
		case *[]byte:
			*dstPtrs[i].(*[]byte) = *s
		}
	}
}

func clearHiddenFields(schema []model.Field, dst model.Model) {
	ptrs := dst.Pointers()
	for i := range schema {
		if !schema[i].HiddenFromRecordOwner || i >= len(ptrs) {
			continue
		}
		switch p := ptrs[i].(type) {
		case *string:
			*p = ""
		case *int64:
			*p = 0
		case *int:
			*p = 0
		case *bool:
			*p = false
		case *float64:
			*p = 0
		case *float32:
			*p = 0
		case *[]string:
			*p = nil
		case *[]int:
			*p = nil
		case *[]int64:
			*p = nil
		case *[]float64:
			*p = nil
		case *[]byte:
			*p = nil
		}
	}
}
