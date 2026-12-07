package tests

import (
	"bytes"
	"testing"

	"webtyp.com/crud"
	"webtyp.com/files/mem"
	"webtyp.com/input"
	"webtyp.com/model"
	"webtyp.com/storage"
	"webtyp.com/router"
	"webtyp.com/router/backend/mock"
)

// logoRec is an entity with one file field (an image up to 1024 bytes) and its two optional columns.
type logoRec struct {
	ID       string
	Name     string
	Logo     string
	LogoType string
	LogoSize int64
}

var logoKind = input.ImageFile(1024)

func (m *logoRec) ModelName() string   { return "logo" }
func (m *logoRec) Allow() model.Action { return model.AllActions }
func (m *logoRec) IsNil() bool         { return m == nil }
func (m *logoRec) EncodeFields(w model.FieldWriter) {
	w.String("id", m.ID)
	w.String("name", m.Name)
	w.String("logo", m.Logo)
	w.String("logo_type", m.LogoType)
	w.Int("logo_size", m.LogoSize)
}
func (m *logoRec) DecodeFields(r model.FieldReader) {
	if v, ok := r.String("id"); ok {
		m.ID = v
	}
	if v, ok := r.String("name"); ok {
		m.Name = v
	}
	if v, ok := r.String("logo"); ok {
		m.Logo = v
	}
	if v, ok := r.String("logo_type"); ok {
		m.LogoType = v
	}
	if v, ok := r.Int("logo_size"); ok {
		m.LogoSize = v
	}
}
func (m *logoRec) Pointers() []any {
	return []any{&m.ID, &m.Name, &m.Logo, &m.LogoType, &m.LogoSize}
}
func (m *logoRec) Schema() []model.Field {
	return []model.Field{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true, AutoInc: true}},
		{Name: "name", Type: model.Text()},
		{Name: "logo", Type: logoKind},
		{Name: "logo_type", Type: model.Text(), ServerOnly: true},
		{Name: "logo_size", Type: model.Int(), ServerOnly: true},
	}
}

type logoList []logoRec

func (l *logoList) Append() model.Fielder  { *l = append(*l, logoRec{}); return &(*l)[len(*l)-1] }
func (l *logoList) Len() int               { return len(*l) }
func (l *logoList) At(i int) model.Fielder { return &(*l)[i] }
func (l *logoList) EncodeFields(w model.FieldWriter) {
	a := w.Array("records", len(*l))
	for i := range *l {
		a.Object(&(*l)[i])
	}
}
func (l *logoList) DecodeFields(r model.FieldReader) {}
func (l *logoList) IsNil() bool                      { return l == nil }

// twoFiles has a second file field: refused at mount.
type twoFiles struct{ logoRec }

func (m *twoFiles) Schema() []model.Field {
	return append(m.logoRec.Schema(), model.Field{Name: "banner", Type: input.ImageFile(1024)})
}
func (m *twoFiles) Pointers() []any {
	var banner string
	return append(m.logoRec.Pointers(), &banner)
}

// handlerRouter keeps every mounted handler so a test can call one with a request it builds.
type handlerRouter struct {
	ops []router.Operation
	hs  []router.HandlerFunc
}

func (r *handlerRouter) Operation(op router.Operation, h router.HandlerFunc) router.Route {
	r.ops = append(r.ops, op)
	r.hs = append(r.hs, h)
	return routeStub{}
}

func (r *handlerRouter) serve(t *testing.T, entity string, action model.Action, target string, body []byte) *mock.Context {
	t.Helper()
	for i, op := range r.ops {
		if op.Entity == entity && op.Action == action {
			ctx := &mock.Context{InMethod: "POST", InPath: target, InBody: body}
			r.hs[i](ctx)
			return ctx
		}
	}
	t.Fatalf("operation %s %s not mounted", entity, action.Verb())
	return nil
}

func pngBytes(n int) []byte {
	b := make([]byte, n)
	copy(b, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	return b
}

// keptFiles is files/mem that remembers every key written, so a test can ask which files are still there.
type keptFiles struct {
	*mem.Files
	written []string
}

func (k *keptFiles) WriteFile(path string, data []byte) error {
	k.written = append(k.written, path)
	return k.Files.WriteFile(path, data)
}

// remaining lists the written keys still stored.
func (k *keptFiles) remaining() []string {
	var out []string
	for _, p := range k.written {
		if _, err := k.ReadFile(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}

type logoFixture struct {
	reg   *handlerRouter
	store *memStore
	files *keptFiles
}

func mountLogo(t *testing.T, create func(a crud.CurrentUser, tx crud.Tx, rec model.Model) (crud.RuleAnswer, error)) logoFixture {
	t.Helper()
	f := logoFixture{reg: &handlerRouter{}, store: newMemStore(), files: &keptFiles{Files: mem.New()}}
	domain := model.Action(0)
	if create != nil {
		domain = model.Create
	}
	crud.SetDefaultFiles(f.files)
	t.Cleanup(func() { crud.SetDefaultFiles(nil) })
	err := crud.Mount(f.reg, nil, nil, &testModule{table: crud.StoredEntity{
		Model:   &logoRec{},
		NewList: func() model.ModelSlice { return &logoList{} },
		Store:   f.store,
		Rules:   declareRules(model.AllActions, domain),
		Create:  create,
	}})
	if err != nil {
		t.Fatalf("mount: %v", err)
	}
	return f
}

func (f logoFixture) stored(t *testing.T, id string) logoRec {
	t.Helper()
	var rec logoRec
	if err := f.store.ReadOne(&rec, id); err != nil {
		t.Fatalf("read %s: %v", id, err)
	}
	return rec
}

func TestFile_CreateStoresKeyTypeAndSize(t *testing.T) {
	f := mountLogo(t, nil)
	data := pngBytes(100)

	ctx := f.reg.serve(t, "logo", model.Create, "/x?id=r1&name=Clinic", data)

	if ctx.Status >= 400 {
		t.Fatalf("status %d: %s", ctx.Status, ctx.ResponseBody())
	}
	rec := f.stored(t, "r1")
	if rec.Name != "Clinic" || !bytes.HasSuffix([]byte(rec.Logo), []byte(".png")) || rec.LogoType != "image/png" || rec.LogoSize != 100 {
		t.Fatalf("stored record = %+v, want name Clinic, key *.png, image/png, 100", rec)
	}
	got, err := f.files.ReadFile(rec.Logo)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("file %q: err %v, equal %v", rec.Logo, err, bytes.Equal(got, data))
	}
}

func TestFile_ClientCannotChooseTheKey(t *testing.T) {
	f := mountLogo(t, nil)

	ctx := f.reg.serve(t, "logo", model.Create, "/x?id=r1&name=Clinic&logo=..%2Fother.png", pngBytes(50))

	if ctx.Status >= 400 {
		t.Fatalf("status %d: %s", ctx.Status, ctx.ResponseBody())
	}
	if rec := f.stored(t, "r1"); rec.Logo == "../other.png" {
		t.Fatalf("the key came from the client: %q", rec.Logo)
	}
}

func TestFile_RejectsWrongType(t *testing.T) {
	f := mountLogo(t, nil)

	ctx := f.reg.serve(t, "logo", model.Create, "/x?name=Clinic", []byte("%PDF-1.4 a document"))

	if ctx.Status != 400 || !bytes.Contains(ctx.ResponseBody(), []byte(crud.ErrFileRejected)) {
		t.Fatalf("status %d body %s, want 400 %q", ctx.Status, ctx.ResponseBody(), crud.ErrFileRejected)
	}
	if left := f.files.remaining(); len(left) != 0 {
		t.Fatalf("a rejected file was stored: %v", left)
	}
}

func TestFile_RejectsTooLarge(t *testing.T) {
	f := mountLogo(t, nil)

	ctx := f.reg.serve(t, "logo", model.Create, "/x?name=Clinic", pngBytes(2000))

	if ctx.Status != 400 || !bytes.Contains(ctx.ResponseBody(), []byte(crud.ErrFileTooLarge)) {
		t.Fatalf("status %d body %s, want 400 %q", ctx.Status, ctx.ResponseBody(), crud.ErrFileTooLarge)
	}
}

func TestFile_NoOrphanWhenRuleFails(t *testing.T) {
	refused := model.Invalid("the clinic already has a logo")
	f := mountLogo(t, func(a crud.CurrentUser, tx crud.Tx, rec model.Model) (crud.RuleAnswer, error) {
		return crud.RuleAnswer{}, refused
	})

	ctx := f.reg.serve(t, "logo", model.Create, "/x?name=Clinic", pngBytes(100))

	if ctx.Status != 400 {
		t.Fatalf("status %d, want 400", ctx.Status)
	}
	if left := f.files.remaining(); len(left) != 0 {
		t.Fatalf("files left after the rule refused the record: %v", left)
	}
}

func TestFile_RetriedCreateKeepsTheFirstFile(t *testing.T) {
	f := mountLogo(t, nil)
	first := f.reg.serve(t, "logo", model.Create, "/x?id=a&name=Clinic", pngBytes(100))
	if first.Status >= 400 {
		t.Fatalf("first create: %d %s", first.Status, first.ResponseBody())
	}
	key := f.stored(t, "a").Logo

	again := f.reg.serve(t, "logo", model.Create, "/x?id=a&name=Clinic", pngBytes(100))

	if again.Status >= 400 || !bytes.Contains(again.ResponseBody(), []byte(key)) {
		t.Fatalf("status %d body %s, want the stored record with key %q", again.Status, again.ResponseBody(), key)
	}
	if _, err := f.files.ReadFile(key); err != nil {
		t.Fatalf("the first file was lost: %v", err)
	}
	if len(f.files.written) != 1 {
		t.Fatalf("the retry wrote a second file: %v", f.files.written)
	}
}

func TestFile_DownloadReturnsBytesWithNosniff(t *testing.T) {
	f := mountLogo(t, nil)
	data := pngBytes(64)
	f.reg.serve(t, "logo", model.Create, "/x?id=r1&name=Clinic", data)

	ctx := f.reg.serve(t, "logo"+crud.FileOperationSuffix, model.Read, "/x?id=r1", nil)

	h := ctx.Headers()
	if ctx.Status != 200 || h["X-Content-Type-Options"] != "nosniff" || h["Content-Type"] != "image/png" || h["Content-Disposition"] != "inline" {
		t.Fatalf("status %d headers %v", ctx.Status, h)
	}
	if !bytes.Equal(ctx.ResponseBody(), data) {
		t.Fatal("downloaded bytes differ from the uploaded ones")
	}
}

func TestFile_DownloadUnknownRecordIsNotFound(t *testing.T) {
	f := mountLogo(t, nil)

	ctx := f.reg.serve(t, "logo"+crud.FileOperationSuffix, model.Read, "/x?id=9", nil)

	if ctx.Status != 404 {
		t.Fatalf("status %d, want 404", ctx.Status)
	}
}

func TestFile_DeleteRemovesBytes(t *testing.T) {
	f := mountLogo(t, nil)
	f.reg.serve(t, "logo", model.Create, "/x?id=r1&name=Clinic", pngBytes(64))
	key := f.stored(t, "r1").Logo

	ctx := f.reg.serve(t, "logo", model.Delete, "/x", []byte(`{"ids":["r1"]}`))

	if ctx.Status != 204 {
		t.Fatalf("delete status %d: %s", ctx.Status, ctx.ResponseBody())
	}
	if _, err := f.files.ReadFile(key); err == nil {
		t.Fatalf("file %q still stored after delete", key)
	}
}

func TestMount_FileEntityNeedsStore(t *testing.T) {
	err := crud.Mount(&handlerRouter{}, nil, nil, &testModule{table: crud.StoredEntity{
		Model:   &logoRec{},
		NewList: func() model.ModelSlice { return &logoList{} },
		Store:   newMemStore(),
		Rules:   declareRules(model.AllActions, 0),
	}})

	if err == nil || err.Error() != string(crud.ErrNoFileStore) {
		t.Fatalf("err = %v, want %q", err, crud.ErrNoFileStore)
	}
}

func TestMount_TwoFileFieldsRefused(t *testing.T) {
	crud.SetDefaultFiles(mem.New())
	t.Cleanup(func() { crud.SetDefaultFiles(nil) })
	err := crud.Mount(&handlerRouter{}, nil, nil, &testModule{table: crud.StoredEntity{
		Model:   &twoFiles{},
		NewList: func() model.ModelSlice { return &logoList{} },
		Store:   newMemStore(),
		Rules:   declareRules(model.AllActions, 0),
	}})

	if err == nil || err.Error() != string(crud.ErrTwoFileFields) {
		t.Fatalf("err = %v, want %q", err, crud.ErrTwoFileFields)
	}
}

// The loopback uploads like rpc does over HTTP: the record's fields as the query, the file as the body.
func TestFile_LoopbackSendFileStoresTheFile(t *testing.T) {
	files := &keptFiles{Files: mem.New()}
	store := newMemStore()
	crud.SetDefaultFiles(files)
	t.Cleanup(func() { crud.SetDefaultFiles(nil) })
	caller := crud.LoopbackActingAs(nil, "u1", &testModule{table: crud.StoredEntity{
		Model:   &logoRec{},
		NewList: func() model.ModelSlice { return &logoList{} },
		Store:   store,
		Rules:   declareRules(model.AllActions, 0),
	}})
	sender, ok := caller.(router.FileSender)
	if !ok {
		t.Fatal("the loopback must be a router.FileSender")
	}
	data := pngBytes(64)
	var got logoRec
	var callErr error
	sender.SendFile(router.Operation{Module: "tmod", Entity: "logo", Action: model.Create}, &logoRec{ID: "r1", Name: "Clinic"}, data, &got, func(err error) { callErr = err })

	if callErr != nil {
		t.Fatalf("SendFile: %v", callErr)
	}
	if got.ID != "r1" || got.Name != "Clinic" || got.LogoType != "image/png" || got.LogoSize != 64 {
		t.Fatalf("answered record = %+v, want r1, Clinic, image/png, 64", got)
	}
	stored, err := files.ReadFile(got.Logo)
	if err != nil || !bytes.Equal(stored, data) {
		t.Fatalf("file %q: err %v, equal %v", got.Logo, err, bytes.Equal(stored, data))
	}
}

// scanRec is logoRec with a plain text key (no AutoInc), as an app's entities declare it: the client usually mints
// the id; for a file, the server may.
type scanRec struct{ logoRec }

func (m *scanRec) Schema() []model.Field {
	s := m.logoRec.Schema()
	s[0] = model.Field{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}}
	return s
}

type scanList []scanRec

func (l *scanList) Append() model.Fielder  { *l = append(*l, scanRec{}); return &(*l)[len(*l)-1] }
func (l *scanList) Len() int               { return len(*l) }
func (l *scanList) At(i int) model.Fielder { return &(*l)[i] }
func (l *scanList) EncodeFields(w model.FieldWriter) {
	a := w.Array("records", len(*l))
	for i := range *l {
		a.Object(&(*l)[i])
	}
}
func (l *scanList) DecodeFields(r model.FieldReader) {}
func (l *scanList) IsNil() bool                      { return l == nil }

// A file sent without an id gets one from the server, as its file key does: each dropped file is a new row and the
// browser has no id to give it.
func TestFile_ServerGivesTheIdWhenNoneIsSent(t *testing.T) {
	files := &keptFiles{Files: mem.New()}
	store := newMemStore()
	crud.SetDefaultFiles(files)
	t.Cleanup(func() { crud.SetDefaultFiles(nil) })
	caller := crud.LoopbackActingAs(nil, "u1", &testModule{table: crud.StoredEntity{
		Model:   &scanRec{},
		NewList: func() model.ModelSlice { return &scanList{} },
		Store:   store,
		Rules:   declareRules(model.AllActions, 0),
	}})
	var got scanRec
	var callErr error
	caller.(router.FileSender).SendFile(router.Operation{Module: "tmod", Entity: "logo", Action: model.Create}, &scanRec{logoRec{Name: "Clinic"}}, pngBytes(32), &got, func(err error) { callErr = err })

	if callErr != nil {
		t.Fatalf("a file without an id must be stored, got %v", callErr)
	}
	if got.ID == "" {
		t.Fatal("the answer must carry the id the server gave")
	}
	var stored scanRec
	if err := store.ReadOne(&stored, got.ID); err != nil || stored.Name != "Clinic" {
		t.Fatalf("the row must be stored under %q: %+v, %v", got.ID, stored, err)
	}
}

// A file is downloaded only when the entity's Read rule would list its record: whoever cannot see the record cannot
// fetch its bytes by guessing the id.
func TestFile_DownloadFollowsTheReadRule(t *testing.T) {
	reg := &handlerRouter{}
	files := &keptFiles{Files: mem.New()}
	crud.SetDefaultFiles(files)
	t.Cleanup(func() { crud.SetDefaultFiles(nil) })
	err := crud.Mount(reg, nil, nil, &testModule{table: crud.StoredEntity{
		Model:   &logoRec{},
		NewList: func() model.ModelSlice { return &logoList{} },
		Store:   newMemStore(),
		Rules:   declareRules(model.AllActions, model.Read),
		Search: func(c crud.CurrentUser, _ model.Model) ([]storage.Condition, error) {
			return []storage.Condition{storage.Eq("name", "Mine")}, nil // this user sees only "Mine"
		},
	}})
	if err != nil {
		t.Fatalf("mount: %v", err)
	}
	reg.serve(t, "logo", model.Create, "/x?id=r1&name=Other", pngBytes(32))
	reg.serve(t, "logo", model.Create, "/x?id=r2&name=Mine", pngBytes(32))

	if ctx := reg.serve(t, "logo"+crud.FileOperationSuffix, model.Read, "/x?id=r1", nil); ctx.Status != 404 {
		t.Fatalf("a file whose record the rule hides must answer 404, got %d", ctx.Status)
	}
	if ctx := reg.serve(t, "logo"+crud.FileOperationSuffix, model.Read, "/x?id=r2", nil); ctx.Status != 200 {
		t.Fatalf("a file whose record the rule lists is served, got %d", ctx.Status)
	}
}

// The loopback downloads what it uploaded, through the same file operation rpc reaches over HTTP: the screen code is
// the same in a demo and in the app.
func TestFile_LoopbackFetchFileReturnsTheBytes(t *testing.T) {
	files := &keptFiles{Files: mem.New()}
	crud.SetDefaultFiles(files)
	t.Cleanup(func() { crud.SetDefaultFiles(nil) })
	caller := crud.LoopbackActingAs(nil, "u1", &testModule{table: crud.StoredEntity{
		Model:   &scanRec{},
		NewList: func() model.ModelSlice { return &scanList{} },
		Store:   newMemStore(),
		Rules:   declareRules(model.AllActions, 0),
	}})
	data := pngBytes(48)
	var saved scanRec
	caller.(router.FileSender).SendFile(router.Operation{Module: "tmod", Entity: "logo", Action: model.Create}, &scanRec{logoRec{Name: "Clinic"}}, data, &saved, func(err error) {
		if err != nil {
			t.Fatalf("SendFile: %v", err)
		}
	})

	var file []byte
	var mime string
	var err error
	caller.(router.FileFetcher).FetchFile(router.Operation{Module: "tmod", Entity: "logo" + crud.FileOperationSuffix, Action: model.Read}, saved.ID, func(f []byte, m string, e error) {
		file, mime, err = f, m, e
	})
	if err != nil || !bytes.Equal(file, data) || mime != "image/png" {
		t.Fatalf("FetchFile = %d bytes, %q, %v; want the 48 uploaded bytes, image/png", len(file), mime, err)
	}
}
