package crud

import (
	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/storage"
	"webtyp.com/time"
)

// recordCreator is the one way crud stores a new record: the plain Create and the Create of an entity with a file field
// both go through createOne, so the key, the stamps, the rule, the external calls and the insert are written once.
type recordCreator struct {
	entity         StoredEntity
	publisher      eventPublisher
	schemaFields   []model.Field
	keyFields      []int
	createdAtField int
	updatedAtField int
	revisionField  int
	files          FileStore // nil unless the entity has a file field
	hist           *history
}

// createdRecord is what createOne did with one record.
type createdRecord struct {
	alreadyStored bool // the key existed: rec now holds the stored row, nothing was written (a retried create)
	answer        RuleAnswer
	replies       []pendingReply
}

// createOne stores rec inside tx. beforeInsert (nil for a plain record) runs after the rule accepted the record and
// right before the insert: the file path writes its bytes there, so a refused record never writes a file.
func (c *recordCreator) createOne(tx Tx, user CurrentUser, rec model.Model, now int64, w written, beforeInsert func() error) (createdRecord, error) {
	if keyHasSeparator(rec, c.keyFields) {
		return createdRecord{}, ErrKeyHasSeparator
	}
	id := keyValueOf(rec, c.keyFields)
	if id == "" {
		if len(c.keyFields) > 1 {
			return createdRecord{}, &model.FieldError{Field: c.schemaFields[c.keyFields[0]].Name, Err: model.Invalid("required")}
		}
		id = c.entity.Store.NewID()
		setTextField(rec, c.keyFields[0], id)
	} else {
		stored := c.entity.NewList().Append().(model.Model)
		if err := tx.ReadOne(stored, id); err == nil {
			if err := tx.ReadOne(rec, id); err != nil {
				return createdRecord{}, err
			}
			return createdRecord{alreadyStored: true}, nil
		} else if model.KindOf(err) != model.ErrorNotFound {
			return createdRecord{}, err
		}
	}

	if model.HasOneRecordPerTenant(c.entity.Model) {
		if err := c.refuseASecondRecord(tx); err != nil {
			return createdRecord{}, err
		}
	}
	if c.revisionField >= 0 {
		setIntField(rec, c.revisionField, 1)
	}
	if c.createdAtField >= 0 {
		setIntField(rec, c.createdAtField, now)
	}
	if c.updatedAtField >= 0 {
		setIntField(rec, c.updatedAtField, now)
	}

	answer := ApplyAndPublish() // a HaveNoBusinessRule action is plain storage: it always announces
	if c.entity.Create != nil {
		res, err := c.entity.Create(user, tx, rec)
		if err != nil {
			return createdRecord{}, err
		}
		if !res.valid() {
			return createdRecord{}, ErrNoAnswer
		}
		answer = res
	}
	replies, err := enqueueCalls(c.entity, tx, c.publisher, rec, id, c.schemaFields, answer)
	if err != nil {
		return createdRecord{}, err
	}
	if beforeInsert != nil {
		if err := beforeInsert(); err != nil {
			return createdRecord{}, err
		}
	}
	if err := tx.Create(rec); err != nil {
		if storage.IsDuplicate(err) {
			return createdRecord{}, ErrAlreadyExists
		}
		return createdRecord{}, err
	}
	if c.hist != nil {
		if err := c.hist.record(tx, versionCreate, id, user.UserID, w, fieldNames(c.schemaFields), nil, rec, now); err != nil {
			return createdRecord{}, err
		}
	}
	return createdRecord{answer: answer, replies: replies}, nil
}

// refuseASecondRecord answers ErrOneRecordOnly when the tenant already has the one record of a table declared
// OneRecordPerTenant (tx is scoped to the tenant).
func (c *recordCreator) refuseASecondRecord(tx Tx) error {
	exists := false
	newRow := func() model.Model { return c.entity.NewList().Append().(model.Model) }
	if err := tx.ReadAll(newRow, Query{Limit: 1}, func(model.Model) { exists = true }); err != nil {
		return err
	}
	if exists {
		return ErrOneRecordOnly
	}
	return nil
}

func createRecordsHandler(module string, c *recordCreator) func(ctx router.Context) {
	return func(ctx router.Context) {
		request := createRequest{list: c.entity.NewList()}
		if err := ctx.Decode(&request); err != nil {
			router.WriteError(ctx, ErrCannotRead)
			return
		}
		if err := validateCreateBatch(c.schemaFields, request.list, request.tooMany, func(rec model.Model) {
			if len(c.keyFields) == 1 && !c.schemaFields[c.keyFields[0]].IsAutoInc() && c.schemaFields[c.keyFields[0]].Type.Storage() == model.FieldText && keyValueOf(rec, c.keyFields) == "" {
				setTextField(rec, c.keyFields[0], c.entity.Store.NewID())
			}
		}); err != nil {
			c.publisher.rejected(ctx, err)
			return
		}

		if request.list.Len() > 1 {
			if _, ok := c.entity.Store.(Transactional); !ok {
				router.WriteError(ctx, ErrBatchNotAtomic)
				return
			}
		}

		currentUser := currentUserOf(ctx, module)
		if currentUser.Use == model.SeesOwnRecords {
			if err := validateHiddenCreateBatch(c.schemaFields, request.list); err != nil {
				c.publisher.rejected(ctx, err)
				return
			}
		}
		results := make([]createdRecord, request.list.Len())
		var allReplies []pendingReply
		now := int64(time.NowNano())
		w := writtenOf(ctx, now)

		simple := request.list.Len() == 1 && c.entity.Create == nil && c.hist == nil
		err := runWrite(c.entity.Store, simple, func(tx Tx) error {
			allReplies = allReplies[:0]
			for i := 0; i < request.list.Len(); i++ {
				res, err := c.createOne(tx, currentUser, request.list.At(i).(model.Model), now, w, nil)
				if err != nil {
					return err
				}
				results[i] = res
				allReplies = append(allReplies, res.replies...)
			}
			return nil
		})

		if err != nil {
			router.WriteError(ctx, err)
			return
		}

		for i := 0; i < request.list.Len(); i++ {
			if !results[i].alreadyStored && results[i].answer.publish {
				c.publisher.publish(model.Create, &Change{Record: request.list.At(i).(model.Model), UserID: currentUser.UserID})
			}
		}
		if err := executeReplies(c.entity, currentUser, allReplies); err != nil {
			router.WriteError(ctx, err)
			return
		}

		last := request.list.At(request.list.Len() - 1).(model.Encodable)
		if err := ctx.Encode(last); err != nil {
			router.WriteError(ctx, err)
		}
	}
}
