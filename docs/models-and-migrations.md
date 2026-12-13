# Models and migrations

Configure default, custom, disabled, or UUID userstamp columns, wire soft-delete lifecycles, load creator/editor/destroyer relationships, and manage schema migrations.

## Default and custom column names

By default, every model uses `created_by`, `updated_by`, and `deleted_by` (`userstamps.DefaultColumns()`). Implement `laraveluserstamps.ColumnConfigurer` on a model to customize or disable individual columns:

```go
func (Article) UserstampsColumns() userstamps.ColumnConfig {
	return userstamps.ColumnConfig{
		CreatedBy: "author_id",
		UpdatedBy: "editor_id",
		DeletedBy: "deleter_id",
	}
}
```

Leave any field empty (`""`) to disable stamping for that column, matching PHP's `const CREATED_BY = null` / `UPDATED_BY = null` / `DELETED_BY = null`:

```go
func (AuditLog) UserstampsColumns() userstamps.ColumnConfig {
	return userstamps.ColumnConfig{
		CreatedBy: "created_by",
		UpdatedBy: "", // disabled
		DeletedBy: "", // disabled
	}
}
```

Matching `wildside/userstamps` 4.0.0 `Creating::handle`, disabling `CreatedBy` (`CreatedBy: ""`) skips both `created_by` and `updated_by` during `Creating`, while still stamping `updated_by` on subsequent updates.

Every enabled column name is validated by `userstamps.ValidateColumnName`: ASCII `[A-Za-z_][A-Za-z0-9_]*`, 1 to 64 bytes, with no duplicate enabled names (`userstamps.ErrInvalidColumnName`, `userstamps.ErrDuplicateColumnName`).

## Pointer fields and SQL defaults

Declare stamp fields as nullable pointers (`*int64`, `*uint64`, `*string`, or `*uuid.UUID`) without a `db:",default"` tag. In `go.laravel.com/model`, `model.Create` writes every non-defaulted column, so a `nil` pointer inserts an explicit SQL `NULL` when no user is authenticated, overriding any non-null SQL column default.

Pre-populated non-nil `CreatedBy` or `UpdatedBy` values on create, and pre-populated non-nil `DeletedBy` values on soft delete or force delete, are preserved unchanged.

## Soft deletes, restore, and force delete

With `go.laravel.com` v0.3.0, use `db.Blueprint.SoftDeletes()` to add the column and the helpers below for model soft deletes. Native model support is tracked in [Laravel for Go issue #210](https://github.com/laravel/go-framework/issues/210).

`laraveluserstamps` detects soft-deleting models automatically when the struct declares a `DeletedAt *time.Time` field. Implement `UsingSoftDeletes() bool` to override detection or `DeletedAtColumn() string` to name a custom column. The custom column must match a `*time.Time` field even when `UsingSoftDeletes()` returns false.

- `laraveluserstamps.SoftDelete(ctx, &m)` sets `deleted_at` (and `updated_at` if present) and stamps `deleted_by` with a `WHERE id = ? AND deleted_at IS NULL` guard. It skips `UpdatingHook`, so `updated_by` is preserved. A true return means the row was updated. In-memory fields update after the outermost transaction commits.
- `laraveluserstamps.Restore(ctx, &m)` runs inside a transaction guarded by `WHERE id = ? AND deleted_at IS NOT NULL`. When userstamping is active, it clears `deleted_by` (even as a guest) and updates `updated_by` (when authenticated). Restoring an untrashed record returns `(false, nil)` and preserves `updated_by`.
- `laraveluserstamps.ForceDelete(ctx, &m)` runs inside a single transaction: on soft-deleting models with active userstamping, it persists `deleted_by` before `DELETE` (preserving an explicit or already-recorded database `deleted_by`) so `AFTER DELETE` triggers observe `OLD.deleted_by`. The pre-delete read locks the row on PostgreSQL and MySQL. SQLite serializes writers and omits the lock clause. In-memory stamps update after the outermost commit. Missing rows return `*db.NotFoundError`.
- `laraveluserstamps.Trashed(&m)` reports whether `m`'s `deleted_at` field is non-nil.
- `laraveluserstamps.Query[T]()` excludes soft-deleted rows (`WHERE deleted_at IS NULL`) automatically; wrap `OrWhere` conditions inside `WhereGroup(...)` so the live-row constraint applies to every branch. Use `laraveluserstamps.WithTrashed[T]()` or `laraveluserstamps.OnlyTrashed(...)` to include or isolate trashed rows.

## Relationships

Declare native `go.laravel.com/model` `belongs_to` fields so you can eager-load audit users with `.With(...)`:

```go
type Post struct {
	ID        int64
	CreatedBy *int64
	UpdatedBy *int64
	DeletedBy *int64
	Creator   *User `model:"belongs_to,foreign_key=created_by"`
	Editor    *User `model:"belongs_to,foreign_key=updated_by"`
	Destroyer *User `model:"belongs_to,foreign_key=deleted_by"`
	userstamps.Control
}

post, err := laraveluserstamps.WithTrashed[Post]().
	With("creator", "editor", "destroyer").
	Find(ctx, id)
```

For on-demand lookups without eager loading, use the typed helpers `Creator[User](ctx, &post)`, `Editor[User](ctx, &post)`, and `Destroyer[User](ctx, &post)`. Each returns `(nil, nil)` when the column is disabled, `nil`, or references a missing user row.

## Schema Blueprint migration helpers

All eight `wildside/userstamps` Blueprint helpers are available in `laraveluserstamps`, plus `*With(table, cfg)` variants for custom columns:

| Go helper | PHP equivalent | Columns affected |
| --- | --- | --- |
| `Userstamps(table)` | `$table->userstamps()` | Nullable `ForeignID`: `created_by`, `updated_by` |
| `UserstampSoftDeletes(table)` | `$table->userstampSoftDeletes()` | Nullable `ForeignID`: `deleted_by` |
| `DropUserstamps(table)` | `$table->dropUserstamps()` | Drops `created_by`, `updated_by` |
| `DropUserstampSoftDeletes(table)` | `$table->dropUserstampSoftDeletes()` | Drops `deleted_by` |
| `UserstampsUUID(table)` | `$table->userstampsUuid()` | Nullable `ForeignUUID`: `created_by`, `updated_by` |
| `UserstampsUUIDSoftDeletes(table)` | `$table->userstampsUuidSoftDeletes()` | Nullable `ForeignUUID`: `deleted_by` |
| `DropUserstampsUUID(table)` | `$table->dropUserstampsUuid()` | Drops `created_by`, `updated_by` |
| `DropUserstampsUUIDSoftDeletes(table)` | `$table->dropUserstampsUuidSoftDeletes()` | Drops `deleted_by` |

Each `*With` helper validates every column name in `cfg` before mutating the Blueprint and returns `userstamps.ErrNilBlueprint`, `userstamps.ErrInvalidColumnName`, or `userstamps.ErrDuplicateColumnName` on invalid input.
