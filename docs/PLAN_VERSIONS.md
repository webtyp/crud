---
PLAN: "feat: a table may keep versions — every accepted change adds an immutable version; the later written wins per field; nothing is refused for a clash (D23, D24, D25)"
EXECUTOR: local
REVIEWER: none
---

> Read AGENTS.md at the repo root before any change.
> **Local execution:** when the delivery check passes, mark it 🟢 local in the F4 row of
> `veltylabs/mjosefa-cms/docs/OFFLINE_FIRST_MASTER_PLAN.md` and stop. Never push, tag or publish (skill `master-plan`
> «Local execution»). Keep the local work of other waves (`crud`: `stored_entity_file.go`, `validate.go`…).

# model + definitionc + crud — versions of a record (offline-first F4·2)

Master: `veltylabs/mjosefa-cms/docs/OFFLINE_FIRST_MASTER_PLAN.md` (D23, D24, D25). Before: `dbsync/docs/PLAN_CLOCK.md`
(F4·1: a device mints its ids on the server's time). Three repos, in this order: `model`, `definitionc`, `crud` (each
later one gains `replace` lines to the earlier ones, then `go mod tidy`). Next: F4·3 (`dbsync`: the device side and
the technical retention), F4·4 (`appkit`: the daily purge and the migration).

## Why

- **D23** Two devices may change the same record offline. Today `crud` either overwrites (the last to **arrive**
  wins, the other value is gone) or, with a `Revision` field, refuses the second change (`ErrConflict`: it goes to the
  tray and is undone on the device). Neither keeps what a person wrote. A table that keeps versions:
  - applies a change **by field** (an update already sends only the fields the person touched);
  - writes, in the same transaction, one immutable **version**: the action, the fields and the values the change
    carried, who made it, on which device, when it was **written** and when it arrived;
  - when a field was already set by a change **written later**, that field stays out of the row and is recorded in
    the version as late (`late_fields`): the later written wins per field, and both values stay in the history;
  - never refuses a change for a clash: no `Revision` field (crud refuses the pair at mount).
- **D25** When and where a change was written comes from its `Idempotency-Key`: the device mints it
  (`<nanoseconds>.<replica>`, on the server's time since F4·1). A key from the future is set to the server's now and
  the version says so (`adjusted`); a change is never refused for its time. A request without a key was written now,
  on the server (`device` empty).
- **D18/D24** Autosave sends one update per field the person leaves: consecutive changes of the same person on the
  same device to the same row within `coalesceWindow` (10 minutes) fold into one version, so the history grows with
  real edits, not with keystrokes.
- **D24** Each table says how long it keeps its versions (`model.Definition.KeepVersions`, in days); zero or less is
  refused at mount: no table keeps history without saying for how long. `crud.PurgeVersions` deletes what expired;
  F4·4 runs it daily. The current row is never touched by a purge.

## Design gate

1. **Prior art:** SQL:2011 system-versioned tables (current table + history table, `HISTORY_RETENTION_PERIOD`); FHIR
   resource versions; per-field last-writer-wins by write time (Cassandra, ElectricSQL). In this ecosystem:
   `model.Definition.ListsOnlyAfterSearch` → definitionc method → crud reads it at mount (same path for
   `KeepVersions`); `FieldDB.Revision` (replaced, for these tables, by versions).
2. **Novice-name test:** `model.Definition{KeepVersions: model.Years(15)}`, `model.Days`, `model.Versioned`,
   `crud.VersionModel` (`record_version`), `crud.PurgeVersions`, `crud.KeyedCaller`.
3. **Complexity ledger:** `model` +1 field, +1 type, +1 func, +1 interface; `definitionc` +1 generated method; `crud`
   +1 table, +1 func, +1 interface, +3 mount errors, 1 file `versions.go`; the three write handlers gain one call each.
4. **Where it belongs:** `crud` is where a change is applied and where the author and the fields are known; the table
   declares it in `model`.
5. **What it deletes:** nothing; `Revision` stays for tables without versions.

## Stage 1 — `model` (apply exactly)

New `versions.go`:

```go
package model

// Days is a length of time in whole days: how long something is kept.
type Days int

// Years is n years in days, counting leap years (365.25 days each).
func Years(n int) Days { return Days(n * 36525 / 100) }

// Versioned is implemented by the struct definitionc generates from a Definition that keeps versions: crud writes
// one version per accepted change and purges those older than KeepVersions.
type Versioned interface {
	KeepVersions() Days
}
```

`definition.go`, in `type Definition struct`, after `ListsOnlyAfterSearch`:

```go
	// KeepVersions turns on the table's history (D23): every accepted create, update or delete adds an immutable
	// version (who, on which device, when it was written, the fields and their values), the later written change wins
	// per field and nothing is refused for a clash. The versions older than KeepVersions are purged; the current row
	// never is. Zero = no history. A table that keeps versions has no Revision field (crud refuses the pair).
	//
	//	KeepVersions: model.Years(15)
	KeepVersions Days
```

`README.md`: one line for `KeepVersions`.

## Stage 2 — `definitionc` (apply exactly)

`generator.go`, the struct that holds `ListsOnlyAfterSearch bool`, after it:

```go
	KeepVersions bool // model.Definition{KeepVersions: …}: definitionc generates KeepVersions()
```

`parse_definition.go`, in the `switch key`, after `case "ListsOnlyAfterSearch":`:

```go
		case "KeepVersions":
			info.KeepVersions = true // any value: the generated method returns the Definition's own
```

`generate.go`, right after the `if info.ListsOnlyAfterSearch {…}` block:

```go
			if info.KeepVersions {
				buf.Write(fmt.Sprintf("func (*%s) KeepVersions() model.Days { return %sModel.KeepVersions }\n\n", info.Name, info.Name))
			}
```

A test beside the generator's test of `ListsOnlyAfterSearch` (same file, same style): a definition with
`KeepVersions: model.Years(15)` generates `func (*X) KeepVersions() model.Days { return XModel.KeepVersions }`; one
without it generates no such method. Its row in `docs/TESTS.md`.

## Before Stage 3 — the generated model no longer imports `orm`

Stage 3 runs `definitionc` in `crud/`. Until 2026-12-10 definitionc gave every table `ReadOne<T>`/`ReadAll<T>` over
`*orm.QB`, so `crud/definition_gen.go` imported `webtyp.com/orm`, which imports `crud`: an import cycle. The root fix is
its own plan, `webtyp/definitionc/docs/PLAN_NO_ORM_HELPERS.md` (D90 of `webtyp/docs/ARCHITECTURE_MASTER_PLAN.md`):
`orm` gains `qb.ReadList(&list)`, every caller moves to it, definitionc stops writing the helpers. **Stage 3 starts
only when that plan is 🟢 local.** (The former Stage 2b — an `ormImports` exception list in definitionc — is
cancelled: it copied a fact owned by `orm` and kept the defect.)

## Stage 3 — `crud`: the table (apply exactly)

New `definition.go`:

```go
package crud

import "webtyp.com/model"

// VersionModel is the history of the tables that keep versions (D23): one immutable row per accepted change. The
// migrations create it once per database (appkitc, F4·4).
var VersionModel = model.Definition{
	Name: "record_version",
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}},
		{Name: "tenant_id", Type: model.Text()},
		{Name: "table_name", Type: model.Text()},
		{Name: "row_id", Type: model.Text()},
		{Name: "action", Type: model.Text()},      // create, update or delete
		{Name: "fields", Type: model.Text()},      // the fields this change set, comma-separated
		{Name: "late_fields", Type: model.Text()}, // fields a change written later had already set: here, not in the row
		{Name: "record", Type: model.Text()},      // the change's record as JSON
		{Name: "author", Type: model.Text()},      // who made it (who delivered it may be someone else, D14)
		{Name: "device", Type: model.Text()},      // the replica that wrote it; "" = the server
		{Name: "written_at", Type: model.Int()},   // when it was written (D25)
		{Name: "received_at", Type: model.Int()},  // when the server applied it
		{Name: "adjusted", Type: model.Bool()},    // written_at came from the future and was set to received_at
	},
}
```

Run `definitionc` in `crud/` (it generates `definition_gen.go`: `Version`, `VersionList`, `Version_`, and no
`webtyp.com/orm` import — `PLAN_NO_ORM_HELPERS.md` Stage 4 already regenerated it).

## Stage 4 — `crud`: the history (apply exactly)

New `versions.go`:

```go
package crud

import (
	"webtyp.com/fmt"
	"webtyp.com/json"
	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/storage"
	"webtyp.com/unixid"
)

const (
	ErrVersionsWithRevision mountError = "crud: a table that keeps versions has no Revision field: versions never refuse a clash (D23)"
	ErrVersionsNoKeep       mountError = "crud: KeepVersions must be a positive number of days: say how long the table keeps its history (D24)"
	ErrVersionsNotAtomic    mountError = "crud: a table that keeps versions needs a Store with transactions (crud.Transactional): the row and its version are one unit"

	versionCreate = "create"
	versionUpdate = "update"
	versionDelete = "delete"
	fieldListSeparator = ","

	// coalesceWindow folds the consecutive changes of one person on one device to one row into one version (D18).
	coalesceWindow = int64(10 * 60 * 1e9)
)

// KeyedCaller runs an operation under an Idempotency-Key, as a delivered offline write arrives: the key says when and
// on which device the change was written (D25). The loopback callers implement it.
type KeyedCaller interface {
	CallWithKey(op router.Operation, key string, args model.Encodable, into model.Decodable, done func(err error))
}

// written is when and where a change was made.
type written struct {
	at       int64
	device   string
	adjusted bool
}

var keyParser, _ = unixid.NewUnixID() // Parse reads any id; NewUnixID never fails

// writtenOf reads the change's Idempotency-Key (minted on the device, on the server's time): never after now; a
// request without a key, or with one that is not an id, was written now, here.
func writtenOf(ctx router.Context, now int64) written {
	ts, replica, err := keyParser.Parse(ctx.GetHeader(router.HeaderIdempotencyKey))
	if err != nil || ts <= 0 {
		return written{at: now}
	}
	w := written{at: ts}
	if replica != 0 {
		w.device = fmt.Convert(uint32(replica)).String()
	}
	if w.at > now {
		w.at, w.adjusted = now, true
	}
	return w
}

// history writes the versions of one table; nil when the table keeps none.
type history struct {
	table  string
	ids    Store                // mints the versions' ids
	newRow func() model.Model   // an empty record of the table, to fold two versions
}

// historyOf checks a table that keeps versions and returns its history; nil, nil for one that keeps none.
func historyOf(entity StoredEntity, revisionField int) (*history, error) {
	v, ok := entity.Model.(model.Versioned)
	if !ok {
		return nil, nil
	}
	switch {
	case v.KeepVersions() <= 0:
		return nil, ErrVersionsNoKeep
	case revisionField >= 0:
		return nil, ErrVersionsWithRevision
	}
	if _, ok := entity.Store.(Transactional); !ok {
		return nil, ErrVersionsNotAtomic
	}
	return &history{table: entity.Model.ModelName(), ids: entity.Store,
		newRow: func() model.Model { return entity.NewList().Append().(model.Model) }}, nil
}

// late returns the fields of this change that a change written later already set: they stay out of the row.
func (h *history) late(tx Tx, rowID string, at int64, fields []string) ([]string, error) {
	var late []string
	err := tx.ReadAll(func() model.Model { return &Version{} }, Query{Conditions: []storage.Condition{
		storage.Eq(Version_.TableName, h.table), storage.Eq(Version_.RowId, rowID), storage.Gt(Version_.WrittenAt, at),
	}}, func(m model.Model) {
		set := fmt.Split(m.(*Version).Fields, fieldListSeparator)
		for _, f := range fields {
			if contains(set, f) && !contains(late, f) {
				late = append(late, f)
			}
		}
	})
	return late, err
}

// record writes the version of one change inside tx: rec is what the change carried (the whole record for create
// and delete, the touched fields for update). A change of the same person, on the same device, to the same row,
// within coalesceWindow of the row's latest version, folds into it.
func (h *history) record(tx Tx, action, rowID, author string, w written, fields, late []string, rec model.Model, now int64) error {
	var body []byte
	if err := json.Encode(rec, &body); err != nil {
		return err
	}
	v := &Version{TableName: h.table, RowId: rowID, Action: action, Fields: fmt.JoinSlice(fields, fieldListSeparator),
		LateFields: fmt.JoinSlice(late, fieldListSeparator), Record: string(body), Author: author, Device: w.device,
		WrittenAt: w.at, ReceivedAt: now, Adjusted: w.adjusted}
	if action == versionUpdate && len(late) == 0 {
		var latest *Version
		err := tx.ReadAll(func() model.Model { return &Version{} }, Query{Conditions: []storage.Condition{
			storage.Eq(Version_.TableName, h.table), storage.Eq(Version_.RowId, rowID),
		}, Order: []storage.Order{storage.Desc(Version_.WrittenAt)}, Limit: 1}, func(m model.Model) { latest = m.(*Version) })
		if err != nil {
			return err
		}
		if latest != nil && latest.Action == versionUpdate && latest.LateFields == "" && latest.Author == author &&
			latest.Device == w.device && w.at >= latest.WrittenAt && w.at-latest.WrittenAt < coalesceWindow {
			merged := fmt.Split(latest.Fields, fieldListSeparator)
			for _, f := range fields {
				if !contains(merged, f) {
					merged = append(merged, f)
				}
			}
			folded, err := h.fold(latest.Record, rec, fields)
			if err != nil {
				return err
			}
			latest.Fields, latest.Record, latest.WrittenAt, latest.ReceivedAt = fmt.JoinSlice(merged, fieldListSeparator), folded, w.at, now
			return tx.UpdateFields(latest, latest.Id, []string{Version_.Fields, Version_.Record, Version_.WrittenAt, Version_.ReceivedAt})
		}
	}
	v.Id = h.ids.NewID()
	return tx.Create(v)
}

// fold is the earlier version's record with the fields of rec laid over it, as JSON.
func (h *history) fold(earlier string, rec model.Model, fields []string) (string, error) {
	base := h.newRow()
	if err := json.Decode([]byte(earlier), base); err != nil {
		return "", err
	}
	copyNamed(rec, base, fields)
	var body []byte
	if err := json.Encode(base, &body); err != nil {
		return "", err
	}
	return string(body), nil
}

// PurgeVersions deletes the versions of table written before keepFrom (now minus the table's KeepVersions, F4·4 runs
// it daily). The current rows are never touched.
func PurgeVersions(tx Tx, table string, keepFrom int64) error {
	var old []string
	err := tx.ReadAll(func() model.Model { return &Version{} }, Query{Conditions: []storage.Condition{
		storage.Eq(Version_.TableName, table), storage.Lt(Version_.WrittenAt, keepFrom),
	}}, func(m model.Model) { old = append(old, m.(*Version).Id) })
	if err != nil {
		return err
	}
	for _, id := range old {
		if err := tx.Delete(&Version{}, id); err != nil {
			return err
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
```

(`fmt.Split` of an empty string gives no field that matches a name, so an empty list needs no special case.)

`stored_entity_read.go`: `copyRecord` becomes a loop over `copyField(src, dst, i)` (its `switch` moved into
`copyField`), and a sibling:

```go
// copyNamed copies the fields named in names from src to dst (same model).
func copyNamed(src, dst model.Model, names []string) {
	for i, f := range src.Schema() {
		if contains(names, f.Name) {
			copyField(src, dst, i)
		}
	}
}
```

`stored_entity.go`, where the handlers are mounted (`revisionField := revisionFieldIndex(schemaFields)` is known):

```go
	hist, err := historyOf(entity, revisionField)
	if err != nil {
		r.failMount(err)
		return
	}
```

and `hist` is passed to the three handlers (`recordCreator` gains a field `hist *history`; `updateRecordsHandler` and
`deleteRecordsHandler` gain a parameter `hist *history`).

**Write handlers** — with `hist != nil` the write always runs in a transaction (`simple` is false), and:

- `createRecordsHandler`: `w := writtenOf(ctx, now)` once per request; in `createOne`, after `tx.Create(rec)` succeeds
  and only when `c.hist != nil` and the record was not `alreadyStored`:
  `c.hist.record(tx, versionCreate, id, user.UserID, w, fieldNames(c.schemaFields), nil, rec, now)` (`createOne`
  gains the parameter `w written`; `fieldNames(schema []model.Field) []string` is new, beside `contains`).
- `updateRecordsHandler`: `w := writtenOf(ctx, int64(time.NowNano()))` before `runWrite`; inside the loop, after
  `tx.ReadOne(old, id)`:

  ```go
				apply := fields
				var late []string
				if hist != nil {
					if late, err = hist.late(tx, id, w.at, request.Fields); err != nil {
						return err
					}
					apply = without(fields, late)
				}
  ```

  `tx.UpdateFields(next, id, fields)` becomes `tx.UpdateFields(next, id, apply)` (the `Revision` branch is never
  taken with `hist`), and after it, with `hist != nil`:
  `hist.record(tx, versionUpdate, id, currentUser.UserID, w, request.Fields, late, next, int64(time.NowNano()))`.
  `without(list, drop)` is a small helper beside `contains`.
- `deleteRecordsHandler`: `w := writtenOf(ctx, now)`; after `tx.Delete(old, id)`, with `hist != nil`:
  `hist.record(tx, versionDelete, id, currentUser.UserID, w, nil, nil, old, now)`.

**Loopback:** `loopbackContext` gains `key string`; `GetHeader` returns it for `router.HeaderIdempotencyKey`; and:

```go
// CallWithKey is Call under an Idempotency-Key (KeyedCaller).
func (c *loopbackCaller) CallWithKey(op router.Operation, key string, args model.Encodable, into model.Decodable, done func(err error)) {
	… the body of Call, with ctx.key = key …
}

var _ KeyedCaller = (*loopbackCaller)(nil)
```

Write `Call` as `c.CallWithKey(op, "", args, into, done)` so the body exists once.

## Stage 5 — tests

New `tests/versions_test.go`, with a versioned model written by hand like `rRec` in `revision_test.go`
(`vRec{ID, Name, Note string}`, `ModelName() "v"`, `KeepVersions() model.Days { return 30 }`), a `memStore` (it is
`Transactional`), and a `keyAt(ns int64, replica uint32) string` helper that writes `"<ns>.<replica>"`:

1. `TestVersionsKeepEveryChange`: create, then two updates of different fields by the same person, without keys →
   **two** versions: `create`, and one `update` whose `fields` holds both names (the second update folded into the
   first, D18).
2. `TestLaterWrittenWinsPerField`: create; update `note` with key at T+2s (device 7); update `note` with key at T+1s
   (device 8, delivered later) → the row keeps the T+2s value; the second version has `late_fields = "note"` and its
   record holds the T+1s value.
3. `TestDifferentFieldsBothApply`: two updates from two devices, one `name`, one `note`, keys in any order → the row
   has both.
4. `TestFutureKeyIsAdjusted`: an update with a key an hour ahead → applied; its version `adjusted` is true and
   `written_at` ≤ `received_at`.
5. `TestVersionsRefuseRevision` and `TestVersionsNeedKeep`: mounting a versioned model with a `revision` field, or with
   `KeepVersions() 0`, fails with `ErrVersionsWithRevision` / `ErrVersionsNoKeep`.
6. `TestPurgeKeepsTheRow`: versions written 40 days ago and today; `PurgeVersions(store, "v", now-30 days)` leaves only
   today's and the row is still readable.

Keyed calls go through `caller.(crud.KeyedCaller).CallWithKey(…)` on `crud.LoopbackActingAs(nil, "u1", mod)`; versions
are read with `store.ReadAll(func() model.Model { return &crud.Version{} }, crud.Query{}, …)`. One row per test in
`docs/TESTS.md` (its format).

## Stage 6 — documentation

`README.md`: section «Versions» — declare `KeepVersions`, what a version holds, later written wins per field, nothing
refused, `PurgeVersions`, `CallWithKey`. `docs/ARCHITECTURE.md`: one paragraph with the same, and that `Revision` and
versions exclude each other.

## Delivery check

```bash
gotest                                  # in model/ ✅
gotest                                  # in definitionc/ ✅
go mod tidy && definitionc && gotest    # in crud/ ✅
grep -n "webtyp.com/orm" definition_gen.go go.mod   # in crud/ → empty
grep -rn "^//go:build" ../model/versions.go versions.go tests/versions_test.go   # → empty
```
