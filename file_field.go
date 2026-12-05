package crud

import (
	"webtyp.com/files"
	"webtyp.com/filetype"
	"webtyp.com/model"
)

// fileField is what crud needs from a field kind that holds an uploaded file; input.ImageFile and its siblings satisfy it.
type fileField interface {
	ValidateFile(data []byte) (filetype.Type, error)
	MaxBytes() int
}

// FileStore is where an entity with a file field keeps the bytes: crud writes on Create, serves on download and removes on
// Delete. The app sets one for every entity with SetDefaultFiles (disk on a server, R2 on Cloudflare, files/mem in tests).
//
//	crud.SetDefaultFiles(mem.New())
type FileStore interface {
	files.Reader
	files.Writer
	files.Remover
}

const (
	// FileTypeSuffix names the optional text column beside a file field that keeps the type read from the bytes
	// ("logo" → "logo_type" = "image/png").
	FileTypeSuffix = "_type"
	// FileSizeSuffix names the optional int64 column beside a file field that keeps the size in bytes ("logo_size").
	FileSizeSuffix = "_size"

	ErrNoFileStore      mountError = "crud: the entity has a file field but the app set no files store; set FILES_LOCATION (appkit) or call crud.SetDefaultFiles"
	ErrTwoFileFields    mountError = "crud: an entity can have only one file field; a second file is another table"
	ErrFileFieldNotText mountError = "crud: a file field must be a text column that holds the file key"

	ErrFileTooLarge model.Invalid  = "crud: the file is larger than the field allows; send a smaller file"
	ErrFileRejected model.Invalid  = "crud: the file type is not accepted for this field; send one of the allowed types"
	ErrFileMissing  model.NotFound = "crud: the record has no file"
)

// fileFieldIndex returns the index of the entity's file field, or -1 when it has none.
func fileFieldIndex(schema []model.Field) (int, error) {
	found := -1
	for i, f := range schema {
		if _, ok := f.Type.(fileField); !ok {
			continue
		}
		if found >= 0 {
			return -1, ErrTwoFileFields
		}
		found = i
	}
	return found, nil
}

// fileMetaFields are the indexes of the optional columns beside the file field, -1 when absent.
type fileMetaFields struct {
	file, mime, size int
}

func fileMetaOf(schema []model.Field, ptrs []any, fileIdx int) fileMetaFields {
	m := fileMetaFields{file: fileIdx, mime: -1, size: -1}
	name := schema[fileIdx].Name
	if i := fieldIndex(schema, name+FileTypeSuffix); i >= 0 {
		if _, ok := ptrs[i].(*string); ok {
			m.mime = i
		}
	}
	if i := fieldIndex(schema, name+FileSizeSuffix); i >= 0 {
		if _, ok := ptrs[i].(*int64); ok {
			m.size = i
		}
	}
	return m
}

func (m fileMetaFields) set(rec model.Model, key, mime string, size int) {
	setTextField(rec, m.file, key)
	if m.mime >= 0 {
		setTextField(rec, m.mime, mime)
	}
	if m.size >= 0 {
		setIntField(rec, m.size, int64(size))
	}
}

func (m fileMetaFields) key(rec model.Model) string {
	return *rec.Pointers()[m.file].(*string)
}
