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
