// Provenance: ported from src/Listeners/Creating.php, Updating.php, and
// Deleting.php in wildside/userstamps 4.0.0 (MIT).

package laraveluserstamps

import (
	"context"
	"database/sql"
	"errors"
	"reflect"

	"go.laravel.com/db"
)

// Creating populates unfilled created_by and updated_by fields on model m
// before insertion. Call Creating from your model's [model.CreatingHook]:
//
//	func (p *Post) Creating(ctx context.Context) error {
//		return laraveluserstamps.Creating(ctx, p)
//	}
//
// Behaviour matches wildside/userstamps Creating::handle:
//   - No-op when userstamping is paused (via [userstamps.Control.StopUserstamping]
//     or [WithoutUserstamping]) or when CreatedBy is disabled ("").
//   - Preserves explicit non-nil CreatedBy and UpdatedBy values.
//   - Evaluates the actor resolver at most once (zero times when all enabled
//     creation stamps are already populated).
//   - Converts both created_by and updated_by before mutating either field so a
//     conversion error leaves m completely untouched.
//   - Leaves unfilled pointer fields nil when unauthenticated, so model.Create
//     writes explicit SQL NULL (overriding database column defaults).
//
// Note: go.laravel.com/model.Create reads struct fields directly after
// CreatingHook returns. If the SQL INSERT itself fails after CreatingHook
// populated stamp fields, retry from a fresh struct value (or clear the
// auto-populated stamp fields) so the next attempt does not treat them as
// caller-supplied explicit stamps.
//
// PHP equivalent: Mattiverse\Userstamps\Listeners\Creating::handle().
func Creating(ctx context.Context, m any) error {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return err
	}
	if meta.softDeleteErr != nil {
		return meta.softDeleteErr
	}
	cfg, err := ColumnsOf(ctx, m)
	if err != nil {
		return err
	}
	if !IsUserstamping(ctx, m) || cfg.CreatedBy == "" {
		return nil
	}

	createdPeek, _, err := meta.peekField(elem, cfg.CreatedBy)
	if err != nil {
		return err
	}
	needCreated := isStampUnset(createdPeek)
	createdType := meta.fieldTypes[cfg.CreatedBy]

	var (
		hasUpdated  bool
		needUpdated bool
		updatedType reflect.Type
	)
	if cfg.UpdatedBy != "" {
		updatedPeek, _, err := meta.peekField(elem, cfg.UpdatedBy)
		if err != nil {
			return err
		}
		hasUpdated = true
		needUpdated = isStampUnset(updatedPeek)
		updatedType = meta.fieldTypes[cfg.UpdatedBy]
	}

	if !needCreated && !needUpdated {
		return nil
	}

	rawActor, err := ResolveUserID(ctx)
	if err != nil {
		return err
	}
	if rawActor == nil {
		return nil
	}

	// Stage both conversions before mutating either field on m so an invalid
	// conversion error cannot partially mutate m before returning an error.
	var (
		createdVal reflect.Value
		setCreated bool
		updatedVal reflect.Value
		setUpdated bool
	)
	if needCreated {
		cv, ok, err := convertUserID(rawActor, createdType)
		if err != nil {
			return err
		}
		createdVal, setCreated = cv, ok
	}
	if needUpdated && hasUpdated {
		uv, ok, err := convertUserID(rawActor, updatedType)
		if err != nil {
			return err
		}
		updatedVal, setUpdated = uv, ok
	}

	if setCreated {
		cf, err := meta.fieldOf(elem, cfg.CreatedBy)
		if err != nil {
			return err
		}
		cf.Set(createdVal)
	}
	if setUpdated {
		uf, err := meta.fieldOf(elem, cfg.UpdatedBy)
		if err != nil {
			return err
		}
		uf.Set(updatedVal)
	}
	return nil
}

// Updating injects the current actor into values[updated_by] before a model
// update. Call Updating from your model's [model.UpdatingHook]:
//
//	func (p *Post) Updating(ctx context.Context, values db.Values) error {
//		return laraveluserstamps.Updating(ctx, p, values)
//	}
//
// Behaviour matches wildside/userstamps Updating::handle:
//   - No-op when userstamping is paused, UpdatedBy is disabled (""), or the
//     resolved actor is unauthenticated (nil).
//   - Evaluates the actor resolver at most once.
//   - Never modifies created_by.
//
// PHP equivalent: Mattiverse\Userstamps\Listeners\Updating::handle().
func Updating(ctx context.Context, m any, values db.Values) error {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return err
	}
	if meta.softDeleteErr != nil {
		return meta.softDeleteErr
	}
	cfg, err := ColumnsOf(ctx, m)
	if err != nil {
		return err
	}
	if !IsUserstamping(ctx, m) || cfg.UpdatedBy == "" {
		return nil
	}

	if _, _, err := meta.peekField(elem, cfg.UpdatedBy); err != nil {
		return err
	}
	updatedType := meta.fieldTypes[cfg.UpdatedBy]

	rawActor, err := ResolveUserID(ctx)
	if err != nil {
		return err
	}
	if rawActor == nil {
		return nil
	}

	uv, ok, err := convertUserID(rawActor, updatedType)
	if err != nil {
		return err
	}
	if ok && values != nil {
		values[cfg.UpdatedBy] = uv.Interface()
	}
	return nil
}

// Deleting stamps deleted_by in the database before a row is deleted when the
// model uses soft deletes. Call Deleting from your model's [model.DeletingHook]:
//
//	func (p *Post) Deleting(ctx context.Context) error {
//		return laraveluserstamps.Deleting(ctx, p)
//	}
//
// Behaviour matches wildside/userstamps Deleting::handle with DB-truth safety:
//   - Only runs when [UsingSoftDeletes](m) is true.
//   - No-op when userstamping is paused or DeletedBy is disabled ("").
//   - Always checks the database row first: an existing non-null deleted_by in
//     the database takes precedence over a stale in-memory value or new actor.
//   - When the database deleted_by is NULL, writes an explicit in-memory
//     DeletedBy if set, otherwise resolves the current actor once and stamps
//     with WHERE <id> = ? AND <deleted_by> IS NULL.
//   - Defers in-memory DeletedBy updates via db.AfterCommit so a rolled-back
//     DELETE never leaves a stale actor on m.
//
// PHP equivalent: Mattiverse\Userstamps\Listeners\Deleting::handle().
func Deleting(ctx context.Context, m any) error {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return err
	}
	if meta.softDeleteErr != nil {
		return meta.softDeleteErr
	}
	cfg, err := ColumnsOf(ctx, m)
	if err != nil {
		return err
	}
	if !UsingSoftDeletes(m) || !IsUserstamping(ctx, m) || cfg.DeletedBy == "" {
		return nil
	}
	keyVal, err := meta.keyValue(elem)
	if err != nil {
		return err
	}
	deletedPeek, _, err := meta.peekField(elem, cfg.DeletedBy)
	if err != nil {
		return err
	}
	deletedType := meta.fieldTypes[cfg.DeletedBy]

	inMemTrashed := false
	if meta.hasDeletedAt {
		if dat, present, datErr := meta.peekField(elem, meta.deletedAtCol); datErr == nil && present {
			inMemTrashed = !dat.IsNil()
		}
	}

	persistedVal, hasPersisted, found, err := stampPreDeleteInTx(ctx, meta, cfg.DeletedBy, keyVal, deletedPeek, deletedType, inMemTrashed)
	if err != nil || !found || !hasPersisted {
		return err
	}

	return db.AfterCommit(ctx, func(context.Context) error {
		df, err := meta.fieldOf(elem, cfg.DeletedBy)
		if err != nil {
			return err
		}
		df.Set(persistedVal)
		return nil
	})
}

// stampPreDeleteInTx ensures the database row has deleted_by stamped before a
// hard delete inside the active transaction, giving existing database truth
// precedence over stale in-memory values and returning the true persisted value.
func stampPreDeleteInTx(
	ctx context.Context,
	meta *modelMeta,
	deletedByCol string,
	keyVal any,
	inMemField reflect.Value,
	fieldType reflect.Type,
	inMemTrashed bool,
) (persisted reflect.Value, hasPersisted bool, found bool, err error) {
	var existing any
	var dbDeletedAt any
	if meta.hasDeletedAt {
		var row struct {
			DeletedBy any `db:"deleted_by"`
			DeletedAt any `db:"deleted_at"`
		}
		err = db.Table(meta.table).
			Select(deletedByCol+" as deleted_by", meta.deletedAtCol+" as deleted_at").
			Where(meta.keyField.Column, "=", keyVal).
			LockForUpdate().
			FirstInto(ctx, &row)
		if err == nil {
			existing = row.DeletedBy
			dbDeletedAt = row.DeletedAt
		}
	} else {
		err = db.Table(meta.table).
			Select(deletedByCol).
			Where(meta.keyField.Column, "=", keyVal).
			LockForUpdate().
			FirstInto(ctx, &existing)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return reflect.Value{}, false, false, nil
	}
	if err != nil {
		return reflect.Value{}, false, false, err
	}

	// Existing DB truth always takes precedence over a stale in-memory value
	// or a new actor so a prior deleter is never overwritten.
	if existing != nil {
		dv, ok, convErr := convertUserID(existing, fieldType)
		if convErr != nil {
			return reflect.Value{}, false, true, convErr
		}
		return dv, ok, true, nil
	}

	// DB deleted_by is currently NULL: prefer explicit in-memory DeletedBy if set,
	// unless m still carries stale pre-restore delete fields (in-memory deleted_at
	// non-nil while DB deleted_at is NULL, such as after Restore in the same tx).
	staleFromRestore := meta.hasDeletedAt && inMemTrashed && dbDeletedAt == nil
	var candidate reflect.Value
	var hasCandidate bool
	if !staleFromRestore && !isStampUnset(inMemField) {
		candidate = inMemField
		hasCandidate = true
	} else {
		rawActor, err := ResolveUserID(ctx)
		if err != nil {
			return reflect.Value{}, false, true, err
		}
		if rawActor != nil {
			dv, ok, err := convertUserID(rawActor, fieldType)
			if err != nil {
				return reflect.Value{}, false, true, err
			}
			candidate, hasCandidate = dv, ok
		}
	}

	if !hasCandidate {
		return reflect.Value{}, false, true, nil
	}

	affected, err := db.Table(meta.table).
		Where(meta.keyField.Column, "=", keyVal).
		WhereNull(deletedByCol).
		Update(ctx, db.Values{deletedByCol: candidate.Interface()})
	if err != nil {
		return reflect.Value{}, false, true, err
	}
	if affected > 0 {
		return candidate, true, true, nil
	}

	// The guarded UPDATE changed no rows. Re-read the stored value in case
	// a trigger supplied a stamp or skipped the UPDATE.
	var winner any
	err = db.Table(meta.table).
		Select(deletedByCol).
		Where(meta.keyField.Column, "=", keyVal).
		FirstInto(ctx, &winner)
	if errors.Is(err, sql.ErrNoRows) {
		return reflect.Value{}, false, false, nil
	}
	if err != nil {
		return reflect.Value{}, false, true, err
	}
	if winner == nil {
		return reflect.Value{}, false, true, nil
	}
	dv, ok, convErr := convertUserID(winner, fieldType)
	if convErr != nil {
		return reflect.Value{}, false, true, convErr
	}
	return dv, ok, true, nil
}
