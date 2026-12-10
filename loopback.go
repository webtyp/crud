package crud

import (
	"webtyp.com/events"
	"webtyp.com/fmt"
	"webtyp.com/json"
	"webtyp.com/model"
	"webtyp.com/router"
)

// Loopback is an in-process router.Caller over real modules, for demos, offline apps and tests:
// operations are addressed by router.Operation, no transport and no RBAC. pub receives the events crud publishes after each
// commit (nil: nobody listens). It panics on a wiring mistake (crud.Mount's error) — it only runs in demos and tests.
//
//	caller := crud.Loopback(nil, patients)
func Loopback(pub events.Publisher, mods ...Module) router.Caller {
	return LoopbackWithQueue(pub, defaultQueue, mods...)
}

// LoopbackWithQueue is Loopback with a CallQueue for orchestrating external calls.
//
//	caller := crud.LoopbackWithQueue(broker, queue, payments)
func LoopbackWithQueue(pub events.Publisher, q CallQueue, mods ...Module) router.Caller {
	if q == nil {
		q = defaultQueue
	}
	return newLoopbackCaller(pub, "", 0, nil, q, mods)
}

// LoopbackActingAs is Loopback signed in as userID: operations see it in CurrentUser.UserID.
//
//	caller := crud.LoopbackActingAs(broker, "u1", payments)
func LoopbackActingAs(pub events.Publisher, userID string, mods ...Module) router.Caller {
	return LoopbackActingAsWithQueue(pub, userID, defaultQueue, mods...)
}

// LoopbackActingAsUse is Loopback signed in as userID with a specific ModuleUse and owned record IDs.
//
//	caller := crud.LoopbackActingAsUse(broker, "u1", model.SeesOwnRecords, []string{"c1"}, clients)
func LoopbackActingAsUse(pub events.Publisher, userID string, use model.ModuleUse, ownedIDs []string, mods ...Module) router.Caller {
	return LoopbackActingAsUseWithQueue(pub, userID, use, ownedIDs, defaultQueue, mods...)
}

// LoopbackActingAsWithQueue is LoopbackActingAs with a CallQueue for orchestrating external calls.
//
//	caller := crud.LoopbackActingAsWithQueue(broker, "u1", queue, payments)
func LoopbackActingAsWithQueue(pub events.Publisher, userID string, q CallQueue, mods ...Module) router.Caller {
	return LoopbackActingAsUseWithQueue(pub, userID, 0, nil, q, mods...)
}

// LoopbackActingAsUseWithQueue is LoopbackActingAsUse with a CallQueue for orchestrating external calls.
func LoopbackActingAsUseWithQueue(pub events.Publisher, userID string, use model.ModuleUse, ownedIDs []string, q CallQueue, mods ...Module) router.Caller {
	if q == nil {
		q = defaultQueue
	}
	return newLoopbackCaller(pub, userID, use, ownedIDs, q, mods)
}

func newLoopbackCaller(pub events.Publisher, userID string, use model.ModuleUse, ownedIDs []string, q CallQueue, mods []Module) router.Caller {
	reg := &loopbackRegistry{}
	for _, m := range mods {
		if m == nil {
			continue
		}
		name := m.ModelName()
		if name == "" {
			panic("crud: loopback: a module returned an empty ModelName() — every operation must be qualified by its owning module")
		}
		if err := MountWithQueue(reg, nil, pub, q, m); err != nil {
			panic(err.Error())
		}
	}
	return &loopbackCaller{reg: reg, userID: userID, use: use, ownedIDs: ownedIDs}
}

type loopbackRegistry struct {
	ops []loopbackOperation
}

type loopbackOperation struct {
	op router.Operation
	h  router.HandlerFunc
}

func (r *loopbackRegistry) Operation(op router.Operation, h router.HandlerFunc) router.Route {
	r.ops = append(r.ops, loopbackOperation{op: op, h: h})
	return loopbackRoute{}
}

func (r *loopbackRegistry) find(op router.Operation) (loopbackOperation, bool) {
	for i := range r.ops {
		if r.ops[i].op == op {
			return r.ops[i], true
		}
	}
	return loopbackOperation{}, false
}

var _ router.OperationRegistry = (*loopbackRegistry)(nil)

type loopbackRoute struct{}

func (r loopbackRoute) Requires(_ model.Resource, _ model.Action) router.Route { return r }
func (r loopbackRoute) Authenticated() router.Route                            { return r }
func (r loopbackRoute) Public() router.Route                                   { return r }
func (r loopbackRoute) RequiresMFA() router.Route                              { return r }
func (r loopbackRoute) Accepts(_ model.Fielder) router.Route                   { return r }
func (r loopbackRoute) Describe(_ string) router.Route                         { return r }

var _ router.Route = loopbackRoute{}

type loopbackCaller struct {
	reg      *loopbackRegistry
	userID   string
	use      model.ModuleUse
	ownedIDs []string
}

func (c *loopbackCaller) Call(op router.Operation, args model.Encodable, into model.Decodable, done func(err error)) {
	c.CallWithKey(op, "", args, into, done)
}

// CallWithKey is Call under an Idempotency-Key (KeyedCaller).
func (c *loopbackCaller) CallWithKey(op router.Operation, key string, args model.Encodable, into model.Decodable, done func(err error)) {
	entry, ok := c.reg.find(op)
	if !ok {
		if done != nil {
			done(fmt.Err("loopback", "unknown", "operation", op.String()))
		}
		return
	}

	var buf []byte
	if args == nil || model.IsNil(args) {
		buf = []byte("{}")
	} else if err := json.Encode(args, &buf); err != nil {
		if done != nil {
			done(err)
		}
		return
	}

	ctx := &loopbackContext{body: buf, key: key, userID: c.userID, use: c.use, ownedIDs: c.ownedIDs}
	c.serve(entry, ctx, into, done)
}

var _ KeyedCaller = (*loopbackCaller)(nil)

// SendFile is the Create of an entity with a file field, in process: fields travel as the query and the file as the
// body, exactly as rpc sends them over HTTP, so a screen uploads the same way in a demo and in the app.
func (c *loopbackCaller) SendFile(op router.Operation, fields model.Encodable, file []byte, into model.Decodable, done func(err error)) {
	entry, ok := c.reg.find(op)
	if !ok {
		if done != nil {
			done(fmt.Err("loopback", "unknown", "operation", op.String()))
		}
		return
	}
	query := ""
	if fields != nil && !model.IsNil(fields) {
		q, err := router.EncodeQuery(fields)
		if err != nil {
			if done != nil {
				done(err)
			}
			return
		}
		query = q
	}
	ctx := &loopbackContext{body: file, rawQuery: query, userID: c.userID, use: c.use, ownedIDs: c.ownedIDs}
	c.serve(entry, ctx, into, done)
}

// serve runs the handler on ctx and reports its answer: an error status as an error, a body decoded into into.
func (c *loopbackCaller) serve(entry loopbackOperation, ctx *loopbackContext, into model.Decodable, done func(err error)) {
	entry.h(ctx)

	if ctx.status >= 400 {
		if done != nil {
			done(newLoopbackError(ctx.status, ctx.out))
		}
		return
	}

	if into != nil && len(ctx.out) > 0 {
		if err := json.Decode(ctx.out, into); err != nil {
			if done != nil {
				done(err)
			}
			return
		}
	}
	if done != nil {
		done(nil)
	}
}

func (c *loopbackCaller) Dispatch(op router.Operation, args model.Encodable) {
	c.Call(op, args, nil, nil)
}

// FetchFile downloads a file in process, through the entity's file operation, as rpc does over HTTP.
func (c *loopbackCaller) FetchFile(op router.Operation, id string, done func(file []byte, mime string, err error)) {
	entry, ok := c.reg.find(op)
	if !ok {
		done(nil, "", fmt.Err("loopback", "unknown", "operation", op.String()))
		return
	}
	ctx := &loopbackContext{rawQuery: "id=" + router.QueryEscape(id), userID: c.userID, use: c.use, ownedIDs: c.ownedIDs}
	entry.h(ctx)
	if ctx.status >= 400 {
		done(nil, "", newLoopbackError(ctx.status, ctx.out))
		return
	}
	done(ctx.out, ctx.contentType, nil)
}

var _ router.Caller = (*loopbackCaller)(nil)
var _ router.FileSender = (*loopbackCaller)(nil)
var _ router.FileFetcher = (*loopbackCaller)(nil)

var _ router.Context = (*loopbackContext)(nil)

type loopbackContext struct {
	contentType string // the Content-Type a handler set: what FetchFile answers with the bytes
	body        []byte
	rawQuery    string
	out         []byte
	status      int
	values      []fmt.KeyValue
	key         string
	userID      string
	assurance   model.Assurance
	use         model.ModuleUse
	ownedIDs    []string
}

func (c *loopbackContext) ModuleUse() model.ModuleUse { return c.use }
func (c *loopbackContext) OwnedRecordIDs() []string   { return c.ownedIDs }

func (c *loopbackContext) Method() string { return "" }
func (c *loopbackContext) Path() string   { return "" }

// RawQuery is empty for Call (its arguments travel in the body) and holds the record's fields for SendFile.
func (c *loopbackContext) RawQuery() string { return c.rawQuery }

func (c *loopbackContext) Body() []byte { return c.body }
func (c *loopbackContext) GetHeader(k string) string {
	if k == router.HeaderIdempotencyKey {
		return c.key
	}
	return ""
}
func (c *loopbackContext) SetHeader(key, value string) {
	if key == router.HeaderContentType {
		c.contentType = value
	}
}
func (c *loopbackContext) WriteStatus(code int) { c.status = code }
func (c *loopbackContext) Write(b []byte) (int, error) {
	c.out = append(c.out, b...)
	return len(b), nil
}
func (c *loopbackContext) SetValue(key, value string) {
	c.values = append(c.values, fmt.KeyValue{Key: key, Value: value})
}
func (c *loopbackContext) Param(_ string) string { return "" }
func (c *loopbackContext) SetUserID(id string)   { c.userID = id }
func (c *loopbackContext) UserID() string        { return c.userID }

func (c *loopbackContext) SetAssurance(a model.Assurance) { c.assurance = a }
func (c *loopbackContext) Assurance() model.Assurance {
	if c.userID == "" {
		return model.AssuranceNone
	}
	return c.assurance
}

func (c *loopbackContext) Value(key string) string {
	for i := range c.values {
		if c.values[i].Key == key {
			return c.values[i].Value
		}
	}
	return ""
}

func (c *loopbackContext) Decode(into model.Decodable) error {
	return json.Decode(c.Body(), into)
}

func (c *loopbackContext) Encode(v model.Encodable) error {
	var out []byte
	if err := json.Encode(v, &out); err != nil {
		return err
	}
	_, err := c.Write(out)
	return err
}

var _ router.Context = (*loopbackContext)(nil)

type loopbackError struct {
	status int
	body   string
	p      router.Problem
}

func newLoopbackError(status int, out []byte) error {
	e := &loopbackError{status: status, body: string(out)}
	if len(out) > 0 && out[0] == '{' {
		_ = json.Decode(out, &e.p)
	}
	return e
}

func (e *loopbackError) Error() string {
	text := e.p.Detail
	if text == "" {
		text = e.body
	}
	return fmt.Sprintf("loopback: %d %s", e.status, text)
}

func (e *loopbackError) Kind() model.ErrorKind { return router.KindOfStatus(e.status) }
func (e *loopbackError) FailedField() string   { return e.p.Field }
