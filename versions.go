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

	versionCreate      = "create"
	versionUpdate      = "update"
	versionDelete      = "delete"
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
	ids    Store              // mints the versions' ids
	newRow func() model.Model // an empty record of the table, to fold two versions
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

func without(list, drop []string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if !contains(drop, v) {
			out = append(out, v)
		}
	}
	return out
}

func fieldNames(schema []model.Field) []string {
	out := make([]string, len(schema))
	for i, f := range schema {
		out[i] = f.Name
	}
	return out
}
