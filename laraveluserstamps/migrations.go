// Provenance: ported from src/UserstampsServiceProvider.php in wildside/userstamps 4.0.0 (MIT).

package laraveluserstamps

import (
	"go.laravel.com/db"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

// Userstamps adds nullable unsigned big integer created_by and updated_by
// columns to table.
//
// PHP equivalent: Blueprint::userstamps().
func Userstamps(table *db.Blueprint) {
	_ = UserstampsWith(table, userstamps.DefaultColumns())
}

// UserstampsWith adds nullable unsigned big integer created_by and updated_by
// columns from cfg to table, validating every enabled column name first.
func UserstampsWith(table *db.Blueprint, cfg userstamps.ColumnConfig) error {
	ops, err := userstamps.MigrationUserstamps(cfg)
	if err != nil {
		return err
	}
	return ApplyMigrationOps(table, ops)
}

// UserstampSoftDeletes adds a nullable unsigned big integer deleted_by column
// to table.
//
// PHP equivalent: Blueprint::userstampSoftDeletes().
func UserstampSoftDeletes(table *db.Blueprint) {
	_ = UserstampSoftDeletesWith(table, userstamps.DefaultColumns())
}

// UserstampSoftDeletesWith adds a nullable unsigned big integer deleted_by
// column from cfg to table, validating column names first.
func UserstampSoftDeletesWith(table *db.Blueprint, cfg userstamps.ColumnConfig) error {
	ops, err := userstamps.MigrationUserstampSoftDeletes(cfg)
	if err != nil {
		return err
	}
	return ApplyMigrationOps(table, ops)
}

// DropUserstamps drops the default created_by and updated_by columns from table.
//
// PHP equivalent: Blueprint::dropUserstamps().
func DropUserstamps(table *db.Blueprint) {
	_ = DropUserstampsWith(table, userstamps.DefaultColumns())
}

// DropUserstampsWith drops the enabled created_by and updated_by columns in cfg
// from table, validating column names first.
func DropUserstampsWith(table *db.Blueprint, cfg userstamps.ColumnConfig) error {
	ops, err := userstamps.MigrationDropUserstamps(cfg)
	if err != nil {
		return err
	}
	return ApplyMigrationOps(table, ops)
}

// DropUserstampSoftDeletes drops the default deleted_by column from table.
//
// PHP equivalent: Blueprint::dropUserstampSoftDeletes().
func DropUserstampSoftDeletes(table *db.Blueprint) {
	_ = DropUserstampSoftDeletesWith(table, userstamps.DefaultColumns())
}

// DropUserstampSoftDeletesWith drops the enabled deleted_by column in cfg from
// table, validating column names first.
func DropUserstampSoftDeletesWith(table *db.Blueprint, cfg userstamps.ColumnConfig) error {
	ops, err := userstamps.MigrationDropUserstampSoftDeletes(cfg)
	if err != nil {
		return err
	}
	return ApplyMigrationOps(table, ops)
}

// UserstampsUUID adds nullable UUID created_by and updated_by columns to table.
//
// PHP equivalent: Blueprint::userstampsUuid().
func UserstampsUUID(table *db.Blueprint) {
	_ = UserstampsUUIDWith(table, userstamps.DefaultColumns())
}

// UserstampsUUIDWith adds nullable UUID created_by and updated_by columns from
// cfg to table, validating column names first.
func UserstampsUUIDWith(table *db.Blueprint, cfg userstamps.ColumnConfig) error {
	ops, err := userstamps.MigrationUserstampsUUID(cfg)
	if err != nil {
		return err
	}
	return ApplyMigrationOps(table, ops)
}

// UserstampsUUIDSoftDeletes adds a nullable UUID deleted_by column to table.
//
// PHP equivalent: Blueprint::userstampsUuidSoftDeletes().
func UserstampsUUIDSoftDeletes(table *db.Blueprint) {
	_ = UserstampsUUIDSoftDeletesWith(table, userstamps.DefaultColumns())
}

// UserstampsUUIDSoftDeletesWith adds a nullable UUID deleted_by column from cfg
// to table, validating column names first.
func UserstampsUUIDSoftDeletesWith(table *db.Blueprint, cfg userstamps.ColumnConfig) error {
	ops, err := userstamps.MigrationUserstampsUUIDSoftDeletes(cfg)
	if err != nil {
		return err
	}
	return ApplyMigrationOps(table, ops)
}

// DropUserstampsUUID drops the default UUID created_by and updated_by columns
// from table.
//
// PHP equivalent: Blueprint::dropUserstampsUuid().
func DropUserstampsUUID(table *db.Blueprint) {
	_ = DropUserstampsUUIDWith(table, userstamps.DefaultColumns())
}

// DropUserstampsUUIDWith drops the enabled UUID created_by and updated_by
// columns in cfg from table, validating column names first.
func DropUserstampsUUIDWith(table *db.Blueprint, cfg userstamps.ColumnConfig) error {
	ops, err := userstamps.MigrationDropUserstampsUUID(cfg)
	if err != nil {
		return err
	}
	return ApplyMigrationOps(table, ops)
}

// DropUserstampsUUIDSoftDeletes drops the default UUID deleted_by column from
// table.
//
// PHP equivalent: Blueprint::dropUserstampsUuidSoftDeletes().
func DropUserstampsUUIDSoftDeletes(table *db.Blueprint) {
	_ = DropUserstampsUUIDSoftDeletesWith(table, userstamps.DefaultColumns())
}

// DropUserstampsUUIDSoftDeletesWith drops the enabled UUID deleted_by column in
// cfg from table, validating column names first.
func DropUserstampsUUIDSoftDeletesWith(table *db.Blueprint, cfg userstamps.ColumnConfig) error {
	ops, err := userstamps.MigrationDropUserstampsUUIDSoftDeletes(cfg)
	if err != nil {
		return err
	}
	return ApplyMigrationOps(table, ops)
}

// ApplyMigrationOps validates and applies ops to table.
func ApplyMigrationOps(table *db.Blueprint, ops []userstamps.MigrationOp) error {
	if table == nil {
		return userstamps.ErrNilBlueprint
	}
	for _, op := range ops {
		if err := op.Validate(); err != nil {
			return err
		}
	}
	var dropCols []string
	for _, op := range ops {
		switch op.Kind {
		case userstamps.OpAddColumn:
			var col *db.Column
			switch op.Column.Kind {
			case userstamps.ColumnKindForeignID:
				col = table.ForeignID(op.Column.Name)
			case userstamps.ColumnKindForeignUUID:
				col = table.ForeignUUID(op.Column.Name)
			}
			if op.Column.Nullable {
				col.Nullable()
			}
		case userstamps.OpDropColumn:
			dropCols = append(dropCols, op.Column.Name)
		}
	}
	if len(dropCols) > 0 {
		table.DropColumn(dropCols...)
	}
	return nil
}
