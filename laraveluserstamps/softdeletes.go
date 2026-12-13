// Provenance: ported from src/Listeners/Deleting.php and Restoring.php
// in wildside/userstamps 4.0.0 (MIT).

package laraveluserstamps

import (
	"context"
	"reflect"
	"time"

	"go.laravel.com/db"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

// Trashed reports whether model m has a non-nil soft-delete timestamp without
// mutating or allocating embedded pointers on m.
//
// PHP equivalent: Illuminate\Database\Eloquent\SoftDeletes::trashed().
func Trashed[T any](m *T) bool {
	if m == nil {
		return false
	}
	meta, elem, err := inspectModelPtr(m)
	if err != nil || meta.softDeleteErr != nil || !meta.hasDeletedAt {
		return false
	}
	fv, present, err := meta.peekField(elem, meta.deletedAtCol)
	if err != nil || !present {
		return false
	}
	return !fv.IsNil()
}

// SoftDelete soft-deletes m by setting deleted_at (and updated_at if present)
// and stamping deleted_by when userstamping is active.
//
// The UPDATE is guarded by WHERE <id> = ? AND <deleted_at> IS NULL so a stale
// concurrent writer cannot overwrite an earlier deleter's deleted_by. It does
// not run UpdatingHook, preserving updated_by. A true return means the row
// was updated. When called inside a transaction, m reflects the update only
// after the outermost commit.
//
// PHP equivalent: $model->delete() on a SoftDeletes + Userstamps model.
func SoftDelete[T any](ctx context.Context, m *T) (bool, error) {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return false, err
	}
	if meta.softDeleteErr != nil {
		return false, meta.softDeleteErr
	}
	if !UsingSoftDeletes(m) {
		return false, userstamps.ErrSoftDeletesNotEnabled
	}
	cfg, err := ColumnsOf(ctx, m)
	if err != nil {
		return false, err
	}
	if err := userstamps.ValidateColumnName(meta.deletedAtCol); err != nil {
		return false, err
	}
	keyVal, err := meta.keyValue(elem)
	if err != nil {
		return false, err
	}
	if _, _, err := meta.peekField(elem, meta.deletedAtCol); err != nil {
		return false, err
	}

	now := stampTimestamp(ctx)
	vals := db.Values{
		meta.deletedAtCol: now,
	}
	if meta.hasUpdatedAt {
		vals[meta.updatedAtCol] = now
	}

	var (
		setDeletedBy bool
		deletedByVal reflect.Value
	)
	if IsUserstamping(ctx, m) && cfg.DeletedBy != "" {
		df, _, err := meta.peekField(elem, cfg.DeletedBy)
		if err != nil {
			return false, err
		}
		delType := meta.fieldTypes[cfg.DeletedBy]
		// Ignore stale DeletedBy when m still carries an in-memory deleted_at
		// (for example after Restore deferred its struct clear in the same tx).
		// Check whether the DB row is actually active before resolving an actor so
		// a repeated SoftDelete on an already-trashed row still returns (false, nil)
		// without invoking the resolver.
		trashedInMem := Trashed(m)
		if !isStampUnset(df) && !trashedInMem {
			vals[cfg.DeletedBy] = df.Interface()
			deletedByVal = reflect.ValueOf(vals[cfg.DeletedBy])
			setDeletedBy = true
		} else {
			if trashedInMem {
				active, activeErr := db.Table(meta.table).
					Where(meta.keyField.Column, "=", keyVal).
					WhereNull(meta.deletedAtCol).
					LockForUpdate().
					Exists(ctx)
				if activeErr != nil {
					return false, activeErr
				}
				if !active {
					return false, nil
				}
			}
			rawActor, err := ResolveUserID(ctx)
			if err != nil {
				return false, err
			}
			if rawActor != nil {
				dv, ok, err := convertUserID(rawActor, delType)
				if err != nil {
					return false, err
				}
				if ok {
					vals[cfg.DeletedBy] = dv.Interface()
					deletedByVal = dv
					setDeletedBy = true
				}
			} else {
				vals[cfg.DeletedBy] = nil
				deletedByVal = reflect.Zero(delType)
				setDeletedBy = true
			}
		}
	}

	affected, err := db.Table(meta.table).
		Where(meta.keyField.Column, "=", keyVal).
		WhereNull(meta.deletedAtCol).
		Update(ctx, vals)
	if err != nil {
		return false, err
	}
	if affected == 0 {
		return false, nil
	}

	err = db.AfterCommit(ctx, func(context.Context) error {
		deletedAtField, err := meta.fieldOf(elem, meta.deletedAtCol)
		if err == nil {
			setTimeField(deletedAtField, &now)
		}
		if meta.hasUpdatedAt {
			if uf, uErr := meta.fieldOf(elem, meta.updatedAtCol); uErr == nil {
				setTimeField(uf, &now)
			}
		}
		if setDeletedBy {
			if df, dErr := meta.fieldOf(elem, cfg.DeletedBy); dErr == nil {
				df.Set(deletedByVal)
			}
		}
		return nil
	})
	return true, err
}

// Restore restores a soft-deleted model m, clearing deleted_at, clearing
// deleted_by (when userstamping is active and deleted_by is enabled, even for
// guests), and stamping updated_by (when userstamping is active, updated_by is
// enabled, and a user is authenticated).
//
// The UPDATE is guarded by WHERE <id> = ? AND <deleted_at> IS NOT NULL so
// restoring an active (untrashed) record returns (false, nil) without mutating
// updated_by or deleted_by. In-memory fields on m are updated only after the
// outermost transaction commits when a row was restored (returned bool true).
//
// PHP equivalent: $model->restore() + Restoring::handle().
func Restore[T any](ctx context.Context, m *T) (bool, error) {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return false, err
	}
	if meta.softDeleteErr != nil {
		return false, meta.softDeleteErr
	}
	if !UsingSoftDeletes(m) {
		return false, userstamps.ErrSoftDeletesNotEnabled
	}
	cfg, err := ColumnsOf(ctx, m)
	if err != nil {
		return false, err
	}
	if err := userstamps.ValidateColumnName(meta.deletedAtCol); err != nil {
		return false, err
	}
	keyVal, err := meta.keyValue(elem)
	if err != nil {
		return false, err
	}
	if _, _, err := meta.peekField(elem, meta.deletedAtCol); err != nil {
		return false, err
	}

	stamping := IsUserstamping(ctx, m)
	var (
		hasDeletedBy bool
		hasUpdatedBy bool
		updatedType  reflect.Type
	)
	if stamping && cfg.DeletedBy != "" {
		if _, _, err := meta.peekField(elem, cfg.DeletedBy); err != nil {
			return false, err
		}
		hasDeletedBy = true
	}
	if stamping && cfg.UpdatedBy != "" {
		if _, _, err := meta.peekField(elem, cfg.UpdatedBy); err != nil {
			return false, err
		}
		hasUpdatedBy = true
		updatedType = meta.fieldTypes[cfg.UpdatedBy]
	}

	var (
		restored       bool
		now            time.Time
		updatedByValue reflect.Value
		setUpdatedBy   bool
	)

	err = db.Transaction(ctx, func(txCtx context.Context) error {
		existsTrashed, err := db.Table(meta.table).
			Where(meta.keyField.Column, "=", keyVal).
			WhereNotNull(meta.deletedAtCol).
			Exists(txCtx)
		if err != nil {
			return err
		}
		if !existsTrashed {
			return nil
		}

		now = stampTimestamp(txCtx)
		vals := db.Values{
			meta.deletedAtCol: nil,
		}
		if meta.hasUpdatedAt {
			vals[meta.updatedAtCol] = now
		}
		if hasDeletedBy {
			vals[cfg.DeletedBy] = nil
		}
		if hasUpdatedBy {
			rawActor, err := ResolveUserID(txCtx)
			if err != nil {
				return err
			}
			if rawActor != nil {
				uv, ok, err := convertUserID(rawActor, updatedType)
				if err != nil {
					return err
				}
				if ok {
					vals[cfg.UpdatedBy] = uv.Interface()
					updatedByValue = uv
					setUpdatedBy = true
				}
			}
		}

		affected, err := db.Table(meta.table).
			Where(meta.keyField.Column, "=", keyVal).
			WhereNotNull(meta.deletedAtCol).
			Update(txCtx, vals)
		if err != nil {
			return err
		}
		restored = affected > 0
		if !restored {
			return nil
		}
		return db.AfterCommit(txCtx, func(context.Context) error {
			if deletedAtField, err := meta.fieldOf(elem, meta.deletedAtCol); err == nil {
				setTimeField(deletedAtField, nil)
			}
			if meta.hasUpdatedAt {
				if uaf, uErr := meta.fieldOf(elem, meta.updatedAtCol); uErr == nil {
					setTimeField(uaf, &now)
				}
			}
			if hasDeletedBy {
				if df, dErr := meta.fieldOf(elem, cfg.DeletedBy); dErr == nil {
					df.Set(reflect.Zero(df.Type()))
				}
			}
			if setUpdatedBy {
				if uf, uErr := meta.fieldOf(elem, cfg.UpdatedBy); uErr == nil {
					uf.Set(updatedByValue)
				}
			}
			return nil
		})
	})
	if err != nil {
		return false, err
	}
	return restored, nil
}

// ForceDelete permanently deletes m (whether active or soft-deleted) inside a
// single transaction.
//
// When [UsingSoftDeletes](m) is true, userstamping is active, and deleted_by is
// enabled, ForceDelete checks database truth first so an existing recorded
// deleted_by is never overwritten by a stale copy or new actor. When the
// database deleted_by is NULL, it writes an explicit in-memory DeletedBy if set
// or resolves the current actor once before issuing DELETE so AFTER DELETE
// triggers observe OLD.deleted_by.
//
// In-memory stamps are updated after the outermost transaction commits.
// Returns [*db.NotFoundError] without mutating m if the row does not exist.
//
// PHP equivalent: $model->forceDelete() + Deleting::handle().
func ForceDelete[T any](ctx context.Context, m *T) error {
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
	keyVal, err := meta.keyValue(elem)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(txCtx context.Context) error {
		var newDeletedBy reflect.Value
		if UsingSoftDeletes(m) && IsUserstamping(txCtx, m) && cfg.DeletedBy != "" {
			dfPeek, _, err := meta.peekField(elem, cfg.DeletedBy)
			if err != nil {
				return err
			}
			delType := meta.fieldTypes[cfg.DeletedBy]
			persisted, hasPersisted, found, err := stampPreDeleteInTx(txCtx, meta, cfg.DeletedBy, keyVal, dfPeek, delType, Trashed(m))
			if err != nil {
				return err
			}
			if !found {
				return &db.NotFoundError{Table: meta.table}
			}
			if hasPersisted {
				newDeletedBy = persisted
			}
		}

		deleted, err := db.Table(meta.table).
			Where(meta.keyField.Column, "=", keyVal).
			Delete(txCtx)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return &db.NotFoundError{Table: meta.table}
		}
		if !newDeletedBy.IsValid() {
			return nil
		}
		return db.AfterCommit(txCtx, func(context.Context) error {
			df, err := meta.fieldOf(elem, cfg.DeletedBy)
			if err != nil {
				return err
			}
			df.Set(newDeletedBy)
			return nil
		})
	})
}
