# Troubleshooting

Diagnose common errors, nil stamp values, soft-delete edge cases, and migration issues when using `laravel-go-userstamps`.

## `created_by` or `updated_by` stays `nil`

- **Symptom:** Creating or updating a model succeeds, but `CreatedBy` or `UpdatedBy` remains `nil`.
- **Causes and fixes:**
  1. **No authenticated user in `ctx`:** outside HTTP requests (tests, CLI commands, queued jobs), `auth.ID(ctx)` returns `""`. Attach a user with `auth.WithUser(ctx, &user)` or `laraveluserstamps.ActingAs(ctx, userID)`.
  2. **Missing model hooks:** verify your model implements `Creating(ctx context.Context) error` and `Updating(ctx context.Context, values db.Values) error` with **pointer receivers** (`func (p *Post) ...`) calling `laraveluserstamps.Creating` and `laraveluserstamps.Updating`.
  3. **No-op `model.Update`:** if every entry in `db.Values` already matches the struct's current field value, `go.laravel.com/model.Update` skips SQL and `UpdatingHook` (matching Eloquent).
  4. **Stamping paused or column disabled:** check `m.IsUserstamping()`, `WithoutUserstamping(ctx)`, and `UserstampsColumns()` (remember that disabling `CreatedBy` also skips `UpdatedBy` on create, matching PHP `Creating::handle`).

## `userstamps.ErrInvalidUserID`

- **Symptom:** A write fails with `errors.Is(err, userstamps.ErrInvalidUserID)`.
- **Cause:** The resolved user ID (from `auth.ID(ctx)` or a custom resolver) cannot be converted to the model's stamp field type (for example, a non-numeric string for `*int64`, a negative number for `*uint64`, or an out-of-range integer).
- **Fix:** Ensure `AuthIdentifier()` or your custom resolver returns a value compatible with your stamp column type (`*int64`, `*uint64`, `*string`, or `*uuid.UUID`). `laraveluserstamps` intentionally rejects invalid IDs rather than silently stamping `0`.

## `userstamps.ErrMissingColumn`

- **Symptom:** A hook, soft delete, or relation helper returns `userstamps.ErrMissingColumn`.
- **Cause:** `ColumnConfig` enables a column name (such as `created_by`, `updated_by`, `deleted_by`, or a custom name) that does not match any exported DB field on the model struct.
- **Fix:** Add the matching pointer field to the struct (with a `db:"..."` tag if the Go field name does not snake-case to the column name), or disable that column in `UserstampsColumns()`.

## `userstamps.ErrSoftDeletesNotEnabled`

- **Symptom:** `SoftDelete` or `Restore` returns `userstamps.ErrSoftDeletesNotEnabled`.
- **Cause:** The model has no `DeletedAt *time.Time` field (or returns `false` from `UsingSoftDeletes()`).
- **Fix:** Add `DeletedAt *time.Time` (and `table.SoftDeletes()` in the migration), or use `model.Delete` / `ForceDelete` for hard-deleting models.

## `SoftDelete` or `Restore` returns `(false, nil)`

- **Symptom:** `SoftDelete` or `Restore` returns `false` with `nil` error and leaves the struct unchanged.
- **Cause:** `SoftDelete` guards its SQL `UPDATE` with `WHERE id = ? AND deleted_at IS NULL`, and `Restore` guards with `WHERE id = ? AND deleted_at IS NOT NULL`. Returning `(false, nil)` means the row was already deleted (or already active, or missing).
- **Fix:** Reload the row via `laraveluserstamps.WithTrashed[Post]().Find(ctx, id)` if you need the latest database state.

## `userstamps.ErrInvalidColumnName` or `userstamps.ErrDuplicateColumnName`

- **Symptom:** `NewColumns`, a Blueprint `*With` helper, or a hook returns one of these errors.
- **Cause:** An enabled column name contains characters outside ASCII `[A-Za-z_][A-Za-z0-9_]*`, exceeds 64 bytes, or duplicates another enabled stamp column.
- **Fix:** Use distinct ASCII snake_case SQL identifiers for every enabled stamp column.

## `laraveluserstamps.From(ctx)` panics

- **Symptom:** Calling `laraveluserstamps.From(ctx)` panics.
- **Cause:** `ctx` does not carry a `laravel.App` scope with `laraveluserstamps.New(...)` installed in `laravel.Options.Packages` (or `WithService(ctx, svc)`).
- **Fix:** Install `laraveluserstamps.New(...)` in `laravel.Options.Packages` when you need an application-scoped `*Service`. Note that `Creating`, `Updating`, `Deleting`, `SoftDelete`, `Restore`, `ForceDelete`, and bulk helpers work both with and without `laraveluserstamps.New(...)`.
