// Provenance: ported from src/UserstampsServiceProvider.php in wildside/userstamps 4.0.0 (MIT).

package userstamps

import "fmt"

// ColumnKind identifies the schema column type added by a userstamps migration.
type ColumnKind uint8

const (
	// ColumnKindForeignID represents an unsigned big integer foreign ID column
	// (PHP: Blueprint::foreignId(...)->nullable()).
	ColumnKindForeignID ColumnKind = iota + 1

	// ColumnKindForeignUUID represents a UUID foreign key column
	// (PHP: Blueprint::foreignUuid(...)->nullable()).
	ColumnKindForeignUUID
)

// String returns the canonical lowercase type name for k.
func (k ColumnKind) String() string {
	switch k {
	case ColumnKindForeignID:
		return "foreign_id"
	case ColumnKindForeignUUID:
		return "foreign_uuid"
	default:
		return fmt.Sprintf("ColumnKind(%d)", k)
	}
}

// SQLiteType returns the normalized SQLite PRAGMA table_info type produced by
// Illuminate and Laravel for Go migrations for k.
func (k ColumnKind) SQLiteType() string {
	switch k {
	case ColumnKindForeignID:
		return "integer"
	case ColumnKindForeignUUID:
		return "varchar"
	default:
		return ""
	}
}

// MigrationOpKind identifies whether a MigrationOp adds or drops a column.
type MigrationOpKind uint8

const (
	// OpAddColumn adds a nullable column to a table.
	OpAddColumn MigrationOpKind = iota + 1

	// OpDropColumn drops an existing column from a table.
	OpDropColumn
)

// MigrationColumn describes a single userstamps column in a schema migration.
type MigrationColumn struct {
	Name     string
	Kind     ColumnKind
	Nullable bool
}

// NewMigrationColumn validates name and kind and constructs a MigrationColumn.
func NewMigrationColumn(name string, kind ColumnKind, nullable bool) (MigrationColumn, error) {
	col := MigrationColumn{
		Name:     name,
		Kind:     kind,
		Nullable: nullable,
	}
	if err := col.Validate(); err != nil {
		return MigrationColumn{}, err
	}
	return col, nil
}

// Validate checks that c.Name is a valid column name and c.Kind is recognized.
func (c MigrationColumn) Validate() error {
	if err := ValidateColumnName(c.Name); err != nil {
		return err
	}
	if c.Kind != ColumnKindForeignID && c.Kind != ColumnKindForeignUUID {
		return fmt.Errorf("%w: unsupported column kind %d", ErrInvalidMigrationOp, c.Kind)
	}
	return nil
}

// MigrationOp represents one schema change emitted by a userstamps migration
// helper.
type MigrationOp struct {
	Kind   MigrationOpKind
	Column MigrationColumn
}

// Validate checks that op has a valid operation kind and column definition.
func (op MigrationOp) Validate() error {
	switch op.Kind {
	case OpAddColumn:
		return op.Column.Validate()
	case OpDropColumn:
		return ValidateColumnName(op.Column.Name)
	default:
		return fmt.Errorf("%w: unsupported operation kind %d", ErrInvalidMigrationOp, op.Kind)
	}
}

// MigrationUserstamps returns the schema operations for adding nullable
// foreign-ID created_by and updated_by columns from cfg.
//
// PHP equivalent: Blueprint::userstamps().
func MigrationUserstamps(cfg ColumnConfig) ([]MigrationOp, error) {
	return addStampOps(cfg, ColumnKindForeignID)
}

// MigrationUserstampSoftDeletes returns the schema operations for adding a
// nullable foreign-ID deleted_by column from cfg.
//
// PHP equivalent: Blueprint::userstampSoftDeletes().
func MigrationUserstampSoftDeletes(cfg ColumnConfig) ([]MigrationOp, error) {
	return addSoftDeleteOps(cfg, ColumnKindForeignID)
}

// MigrationDropUserstamps returns the schema operations for dropping created_by
// and updated_by columns from cfg.
//
// PHP equivalent: Blueprint::dropUserstamps().
func MigrationDropUserstamps(cfg ColumnConfig) ([]MigrationOp, error) {
	return dropStampOps(cfg)
}

// MigrationDropUserstampSoftDeletes returns the schema operations for dropping
// the deleted_by column from cfg.
//
// PHP equivalent: Blueprint::dropUserstampSoftDeletes().
func MigrationDropUserstampSoftDeletes(cfg ColumnConfig) ([]MigrationOp, error) {
	return dropSoftDeleteOps(cfg)
}

// MigrationUserstampsUUID returns the schema operations for adding nullable
// UUID created_by and updated_by columns from cfg.
//
// PHP equivalent: Blueprint::userstampsUuid().
func MigrationUserstampsUUID(cfg ColumnConfig) ([]MigrationOp, error) {
	return addStampOps(cfg, ColumnKindForeignUUID)
}

// MigrationUserstampsUUIDSoftDeletes returns the schema operations for adding a
// nullable UUID deleted_by column from cfg.
//
// PHP equivalent: Blueprint::userstampsUuidSoftDeletes().
func MigrationUserstampsUUIDSoftDeletes(cfg ColumnConfig) ([]MigrationOp, error) {
	return addSoftDeleteOps(cfg, ColumnKindForeignUUID)
}

// MigrationDropUserstampsUUID returns the schema operations for dropping UUID
// created_by and updated_by columns from cfg.
//
// PHP equivalent: Blueprint::dropUserstampsUuid().
func MigrationDropUserstampsUUID(cfg ColumnConfig) ([]MigrationOp, error) {
	return dropStampOps(cfg)
}

// MigrationDropUserstampsUUIDSoftDeletes returns the schema operations for
// dropping the UUID deleted_by column from cfg.
//
// PHP equivalent: Blueprint::dropUserstampsUuidSoftDeletes().
func MigrationDropUserstampsUUIDSoftDeletes(cfg ColumnConfig) ([]MigrationOp, error) {
	return dropSoftDeleteOps(cfg)
}

func addStampOps(cfg ColumnConfig, kind ColumnKind) ([]MigrationOp, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	ops := make([]MigrationOp, 0, 2)
	if cfg.CreatedBy != "" {
		ops = append(ops, MigrationOp{
			Kind:   OpAddColumn,
			Column: MigrationColumn{Name: cfg.CreatedBy, Kind: kind, Nullable: true},
		})
	}
	if cfg.UpdatedBy != "" {
		ops = append(ops, MigrationOp{
			Kind:   OpAddColumn,
			Column: MigrationColumn{Name: cfg.UpdatedBy, Kind: kind, Nullable: true},
		})
	}
	return ops, nil
}

func addSoftDeleteOps(cfg ColumnConfig, kind ColumnKind) ([]MigrationOp, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.DeletedBy == "" {
		return nil, nil
	}
	return []MigrationOp{
		{
			Kind:   OpAddColumn,
			Column: MigrationColumn{Name: cfg.DeletedBy, Kind: kind, Nullable: true},
		},
	}, nil
}

func dropStampOps(cfg ColumnConfig) ([]MigrationOp, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	ops := make([]MigrationOp, 0, 2)
	if cfg.CreatedBy != "" {
		ops = append(ops, MigrationOp{
			Kind:   OpDropColumn,
			Column: MigrationColumn{Name: cfg.CreatedBy},
		})
	}
	if cfg.UpdatedBy != "" {
		ops = append(ops, MigrationOp{
			Kind:   OpDropColumn,
			Column: MigrationColumn{Name: cfg.UpdatedBy},
		})
	}
	return ops, nil
}

func dropSoftDeleteOps(cfg ColumnConfig) ([]MigrationOp, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.DeletedBy == "" {
		return nil, nil
	}
	return []MigrationOp{
		{
			Kind:   OpDropColumn,
			Column: MigrationColumn{Name: cfg.DeletedBy},
		},
	}, nil
}
