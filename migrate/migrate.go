package migrate

import (
	"webtyp.com/crud"
	"webtyp.com/ddl"
)

// Migrate creates record_version, the history of the tables that keep versions (D23). Every app runs it
// (appkitc lists it); a table without versions leaves it empty.
func Migrate(conn ddl.Execer, compiler ddl.Compiler) error {
	return ddl.New(conn, compiler).Sync(&crud.Version{})
}
