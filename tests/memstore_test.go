package tests

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"webtyp.com/crud"
	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/storage"
)

type memStore struct {
	mu     sync.Mutex
	rows   map[string]map[string]any
	nextID int
}

func memKey(table, id string) string { return table + "\x00" + id }

func newMemStore() *memStore {
	return &memStore{rows: make(map[string]map[string]any)}
}

func (s *memStore) NewID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	return strconv.Itoa(s.nextID)
}

func (s *memStore) ReadOne(rec model.Model, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[memKey(rec.ModelName(), id)]
	if !ok {
		return model.NotFound("not found")
	}
	schema := rec.Schema()
	ptrs := rec.Pointers()
	for i, f := range schema {
		if v, ok := row[f.Name]; ok {
			switch p := ptrs[i].(type) {
			case *string:
				*p = v.(string)
			case *int64:
				*p = v.(int64)
			case *bool:
				*p = v.(bool)
			}
		}
	}
	return nil
}

func (s *memStore) Create(rec model.Model) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	schema := rec.Schema()
	ptrs := rec.Pointers()
	row := make(map[string]any)
	var parts []string
	for i, f := range schema {
		if f.IsPK() {
			switch p := ptrs[i].(type) {
			case *string:
				parts = append(parts, *p)
			case *int64:
				parts = append(parts, strconv.FormatInt(*p, 10))
			}
		}
		switch p := ptrs[i].(type) {
		case *string:
			row[f.Name] = *p
		case *int64:
			row[f.Name] = *p
		case *bool:
			row[f.Name] = *p
		}
	}
	keepTextSearch(row, schema)
	id := model.JoinKey(parts...)
	k := memKey(rec.ModelName(), id)
	if _, exists := s.rows[k]; exists {
		return storage.Duplicate(fmt.Err("memstore: duplicate key", id))
	}
	for _, f := range schema {
		if !f.IsUnique() {
			continue
		}
		prefix := rec.ModelName() + "\x00"
		for okKey, other := range s.rows {
			if !strings.HasPrefix(okKey, prefix) {
				continue
			}
			if value, present := other[f.Name]; present && value == row[f.Name] && row[f.Name] != "" {
				return storage.Duplicate(fmt.Err("memstore: duplicate value in", f.Name))
			}
		}
	}
	s.rows[k] = row
	return nil
}

func (s *memStore) UpdateFields(rec model.Model, id string, fields []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	row, ok := s.rows[memKey(rec.ModelName(), id)]
	if !ok {
		return model.NotFound("not found")
	}
	schema := rec.Schema()
	ptrs := rec.Pointers()
	for _, fName := range fields {
		for i, f := range schema {
			if f.Name == fName {
				switch p := ptrs[i].(type) {
				case *string:
					row[f.Name] = *p
				case *int64:
					row[f.Name] = *p
				case *bool:
					row[f.Name] = *p
				}
			}
		}
	}
	keepTextSearch(row, schema)
	return nil
}

func (s *memStore) UpdateFieldsIf(rec model.Model, id string, fields []string, field string, expected int64) (rows int64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	row, ok := s.rows[memKey(rec.ModelName(), id)]
	if !ok {
		return 0, model.NotFound("not found")
	}
	currentVal, ok := row[field]
	if !ok || currentVal != expected {
		return 0, nil
	}
	schema := rec.Schema()
	ptrs := rec.Pointers()
	for _, fName := range fields {
		for i, f := range schema {
			if f.Name == fName {
				switch p := ptrs[i].(type) {
				case *string:
					row[f.Name] = *p
				case *int64:
					row[f.Name] = *p
				case *bool:
					row[f.Name] = *p
				}
			}
		}
	}
	keepTextSearch(row, schema)
	return 1, nil
}

func (s *memStore) Delete(rec model.Model, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rows, memKey(rec.ModelName(), id))
	return nil
}

func (s *memStore) ReadAll(newRow func() model.Model, q crud.Query, onRow func(model.Model)) error {
	if q.After != "" && len(q.Order) > 0 {
		return crud.ErrAfterWithOrder
	}
	for _, c := range q.Conditions {
		if c.Logic() == "OR" {
			return crud.ErrOrCondition
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	table := newRow().ModelName()
	prefix := table + "\x00"
	var ids []string
	for k := range s.rows {
		if strings.HasPrefix(k, prefix) {
			ids = append(ids, strings.TrimPrefix(k, prefix))
		}
	}
	sort.Strings(ids)
	if len(q.Order) > 0 {
		ord := q.Order[0]
		sort.SliceStable(ids, func(i, j int) bool {
			a := s.rows[memKey(table, ids[i])][ord.Column()]
			b := s.rows[memKey(table, ids[j])][ord.Column()]
			less := memLess(a, b)
			if ord.Dir() == "DESC" {
				return memLess(b, a)
			}
			return less
		})
	}

	count := int64(0)
	for _, id := range ids {
		if q.After != "" && id <= q.After {
			continue
		}
		if q.Limit > 0 && count >= q.Limit {
			break
		}

		row := s.rows[memKey(table, id)]
		rowMatch := true
		for _, c := range q.Conditions {
			v, ok := row[c.Field()]
			if !ok || !memMatchCond(v, c) {
				rowMatch = false
				break
			}
		}
		if !rowMatch {
			continue
		}

		rec := newRow()
		schema := rec.Schema()
		ptrs := rec.Pointers()
		for i, f := range schema {
			if v, ok := row[f.Name]; ok {
				switch p := ptrs[i].(type) {
				case *string:
					*p = v.(string)
				case *int64:
					*p = v.(int64)
				case *bool:
					*p = v.(bool)
				}
			}
		}
		onRow(rec)
		count++
	}
	return nil
}

// Transactional
type memTx struct {
	*memStore
	backup map[string]map[string]any
}

func (s *memStore) Atomic(fn func(crud.Tx) error) error {
	s.mu.Lock()
	backup := make(map[string]map[string]any)
	for k, v := range s.rows {
		rowCopy := make(map[string]any)
		for rk, rv := range v {
			rowCopy[rk] = rv
		}
		backup[k] = rowCopy
	}
	s.mu.Unlock()

	tx := &memTx{memStore: s, backup: backup}
	err := fn(tx)
	if err != nil {
		s.mu.Lock()
		s.rows = backup
		s.mu.Unlock()
	}
	return err
}

// keepTextSearch writes text_search of row from the values the row holds now, as every crud.Store of a table with
// text-search fields must (orm.Store does it in orm.DB).
func keepTextSearch(row map[string]any, schema []model.Field) {
	idx := model.TextSearchFields(schema)
	if len(idx) == 0 {
		return
	}
	ptrs := make([]any, len(schema))
	for _, i := range idx {
		v, _ := row[schema[i].Name].(string)
		ptrs[i] = &v
	}
	row[model.FieldTextSearch] = model.TextSearchOf(schema, ptrs)
}

func memLess(a, b any) bool {
	switch av := a.(type) {
	case int64:
		bv, _ := b.(int64)
		return av < bv
	case string:
		bv, _ := b.(string)
		return av < bv
	default:
		return false
	}
}

func memMatchCond(v any, c storage.Condition) bool {
	val := c.Value()
	switch c.Operator() {
	case ">":
		return memLess(val, v)
	case ">=":
		return v == val || memLess(val, v)
	case "<":
		return memLess(v, val)
	case "<=":
		return v == val || memLess(v, val)
	case "!=", "<>":
		return v != val
	case "LIKE", "ILIKE":
		if valStr, isStr := val.(string); isStr {
			pat := strings.ToLower(strings.Trim(valStr, "%"))
			vs, _ := v.(string)
			return strings.Contains(strings.ToLower(vs), pat)
		}
		return false
	default:
		if valStr, isStr := val.(string); isStr && strings.Contains(valStr, "%") {
			pat := strings.ToLower(strings.Trim(valStr, "%"))
			vs, _ := v.(string)
			return strings.Contains(strings.ToLower(vs), pat)
		}
		return v == val
	}
}
