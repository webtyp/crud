package crud

import (
	"webtyp.com/files"
	"webtyp.com/filetype"
	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/time"
)

// FileOperationSuffix names the download operation of an entity with a file field: entity "logo" is downloaded with
// router.Operation{Module: m, Entity: "logo" + crud.FileOperationSuffix, Action: model.Read} and the query "id=<id>".
const FileOperationSuffix = "_file"

// createFileHandler is the Create of an entity with a file field: the body is the raw file, the record's other fields
// come in the query. The server mints the file key; the type comes from the bytes, never from the client. The record
// itself is stored by recordCreator.createOne, like any Create; this handler only adds the file around it.
func createFileHandler(module string, c *recordCreator, meta fileMetaFields) func(ctx router.Context) {
	kind := c.schemaFields[meta.file].Type.(fileField)
	return func(ctx router.Context) {
		data := ctx.Body()
		if len(data) > kind.MaxBytes() {
			c.publisher.rejected(ctx, ErrFileTooLarge)
			return
		}
		detected, err := kind.ValidateFile(data)
		if err != nil {
			c.publisher.rejected(ctx, ErrFileRejected)
			return
		}

		rec := c.entity.NewList().Append().(model.Model)
		rec.(model.Decodable).DecodeFields(router.QueryReader(ctx.RawQuery()))
		if err := serverOnlyFieldWritten(c.schemaFields, rec); err != nil { // before the server fills <field>_type and <field>_size
			c.publisher.rejected(ctx, err)
			return
		}
		currentUser := currentUserOf(ctx, module)
		if currentUser.Use == model.SeesOwnRecords {
			if err := hiddenFieldWritten(c.schemaFields, rec); err != nil {
				c.publisher.rejected(ctx, err)
				return
			}
		}
		if len(c.keyFields) == 1 && keyValueOf(rec, c.keyFields) == "" { // each dropped file is a new row: the browser has no id to give it
			setTextField(rec, c.keyFields[0], c.entity.Store.NewID())
		}
		fileKey := c.entity.Store.NewID() + detected.Ext
		meta.set(rec, fileKey, detected.MIME, len(data))
		if err := model.ValidateInput(model.ActionCreate, rec); err != nil {
			c.publisher.rejected(ctx, err)
			return
		}

		var res createdRecord
		written := false
		writeFile := func() error {
			if err := c.files.WriteFile(fileKey, data); err != nil {
				return err
			}
			written = true
			return nil
		}
		now := int64(time.NowNano())
		w := writtenOf(ctx, now)
		err = runWrite(c.entity.Store, c.entity.Create == nil && c.hist == nil, func(tx Tx) error {
			var err error
			res, err = c.createOne(tx, currentUser, rec, now, w, writeFile)
			return err
		})
		if err != nil {
			if written {
				_ = c.files.RemoveFile(fileKey) // no orphan: the record was not stored
			}
			router.WriteError(ctx, err)
			return
		}

		if !res.alreadyStored && res.answer.publish {
			c.publisher.publish(model.Create, &Change{Record: rec, UserID: currentUser.UserID})
		}
		if err := executeReplies(c.entity, currentUser, res.replies); err != nil {
			router.WriteError(ctx, err)
			return
		}

		if err := ctx.Encode(rec.(model.Encodable)); err != nil {
			router.WriteError(ctx, err)
		}
	}
}

// fileArgs is the query of a download: the id of the record whose file is asked for.
type fileArgs struct{ id string }

func (a *fileArgs) DecodeFields(r model.FieldReader) { a.id, _ = r.String("id") }

// downloadFileHandler serves the bytes of a record's file with the type read from the bytes when they were stored.
// It uses the entity's Read permission and its Read rule: whoever may list the record may read its file.
func downloadFileHandler(module string, entity StoredEntity, store FileStore, schemaFields []model.Field, meta fileMetaFields) func(ctx router.Context) {
	return func(ctx router.Context) {
		var args fileArgs
		args.DecodeFields(router.QueryReader(ctx.RawQuery()))
		if args.id == "" || len(args.id) > MaxID {
			router.WriteError(ctx, ErrInvalidID)
			return
		}
		row := entity.NewList().Append().(model.Model)
		if err := readVisible(ctx, module, entity, schemaFields, args.id, row); err != nil { // whoever cannot list the record cannot fetch its file
			router.WriteError(ctx, err)
			return
		}
		if currentUserOf(ctx, module).Use == model.SeesOwnRecords && schemaFields[meta.file].HiddenFromRecordOwner {
			router.WriteError(ctx, ErrFileMissing)
			return
		}
		key := meta.key(row)
		if key == "" {
			router.WriteError(ctx, ErrFileMissing)
			return
		}
		data, err := store.ReadFile(key)
		if err == files.ErrNotExist { // files promises the value itself, never wrapped
			router.WriteError(ctx, ErrFileMissing)
			return
		}
		if err != nil {
			router.WriteError(ctx, err)
			return
		}
		mime := ""
		if meta.mime >= 0 {
			mime = *row.Pointers()[meta.mime].(*string)
		}
		if mime == "" {
			if t, ok := filetype.Detect(data); ok {
				mime = t.MIME
			}
		}
		if mime == "" {
			mime = contentTypeUnknown
		}
		ctx.SetHeader(router.HeaderContentType, mime)
		ctx.SetHeader(headerNoSniff, valueNoSniff)
		ctx.SetHeader(headerDisposition, valueInline)
		ctx.WriteStatus(statusOK)
		_, _ = ctx.Write(data)
	}
}

const (
	headerNoSniff      = "X-Content-Type-Options"
	valueNoSniff       = "nosniff"
	headerDisposition  = "Content-Disposition"
	valueInline        = "inline"
	contentTypeUnknown = "application/octet-stream"
	statusOK           = 200
)
