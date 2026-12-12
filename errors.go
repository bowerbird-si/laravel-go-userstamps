package userstamps

import "errors"

var (
	// ErrInvalidColumnName reports that a stamp or soft-delete column name is
	// not a valid ASCII SQL identifier matching [A-Za-z_][A-Za-z0-9_]* within
	// MaxColumnNameLen bytes.
	ErrInvalidColumnName = errors.New("userstamps: invalid column name")

	// ErrDuplicateColumnName reports that two enabled stamp columns in a
	// ColumnConfig resolve to the same column name.
	ErrDuplicateColumnName = errors.New("userstamps: duplicate column name")

	// ErrInvalidUserID reports that a resolved user identifier cannot be
	// converted to the target model column type.
	ErrInvalidUserID = errors.New("userstamps: invalid user id")

	// ErrNilModel reports that a nil model pointer was passed to a userstamps
	// operation.
	ErrNilModel = errors.New("userstamps: nil model")

	// ErrNilState reports that a nil StampState pointer was passed to a core
	// lifecycle function.
	ErrNilState = errors.New("userstamps: nil stamp state")

	// ErrNilBlueprint reports that a nil schema Blueprint was passed to a
	// migration helper.
	ErrNilBlueprint = errors.New("userstamps: nil blueprint")

	// ErrNilQuery reports that a nil query builder was passed to a bulk query
	// helper.
	ErrNilQuery = errors.New("userstamps: nil query builder")

	// ErrSoftDeletesNotEnabled reports that a soft-delete operation (such as
	// SoftDelete or Restore) was invoked on a model without soft deletes.
	ErrSoftDeletesNotEnabled = errors.New("userstamps: soft deletes not enabled")

	// ErrMissingPrimaryKey reports that an update, soft-delete, restore, or
	// force-delete operation received a model whose primary key is zero.
	ErrMissingPrimaryKey = errors.New("userstamps: missing primary key")

	// ErrMissingColumn reports that a model struct does not declare the column
	// required by the configured ColumnConfig or soft-delete operation.
	ErrMissingColumn = errors.New("userstamps: missing model column")

	// ErrInvalidMigrationOp reports that a MigrationOp has an invalid operation
	// kind, column kind, or column name.
	ErrInvalidMigrationOp = errors.New("userstamps: invalid migration operation")

	// ErrBuilderConnectionOverride reports that DeleteWithUserstamps received a
	// model.Builder with .On(conn) targeting a different connection than ctx,
	// which would bypass the hard-delete transaction. Bind the connection to ctx
	// via conn.Context(ctx) or db.Connection(ctx, name) instead.
	ErrBuilderConnectionOverride = errors.New("userstamps: query builder overrides connection outside transaction context")
)
