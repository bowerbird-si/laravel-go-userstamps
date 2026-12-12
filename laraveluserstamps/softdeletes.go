// Provenance: ported from src/Listeners/Deleting.php and Restoring.php
// in wildside/userstamps 4.0.0 (MIT).

package laraveluserstamps

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"time"

	"go.laravel.com/db"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

// Trashed reports whether model m has a non-nil soft-delete timestamp.
//
// PHP equivalent: Illuminate\Database\Eloquent\SoftDeletes::trashed().
func Trashed[T any](m *T) bool {
	if m == nil {
		return false
	}
	meta, elem, err := inspectModelPtr(m)
	if err != nil || !meta.hasDeletedAt {
		return false
	}
	fv, err := meta.fieldOf(elem, meta.deletedAtCol)
	if err != nil {
		return false
	}
	return !fv.IsNil()
}

// SoftDelete soft-deletes m by setting deleted_at (and updated_at if present)
// and stamping deleted_by when userstamping is active.
//
// The UPDATE is guarded by WHERE <id> = ? AND <deleted_at> IS NULL so a stale
// concurrent writer cannot overwrite an earlier deleter's deleted_by. It does
// not run UpdatingHook, preserving updated_by. In-memory fields on m are
// updated only when the database row was actually updated (returned bool true).
//
// PHP equivalent: $model->delete() on a SoftDeletes + Userstamps model.
func SoftDelete[T any](ctx context.Context, m *T) (bool, error) {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return false, err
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
	deletedAtField, err := meta.fieldOf(elem, meta.deletedAtCol)
	if err != nil {
		return false, err
	}

	now := stampTimestamp(ctx)
	vals := db.Values{
		meta.deletedAtCol: now,
	}
	var updatedAtField reflect.Value
	if meta.hasUpdatedAt {
		if uf, uErr := meta.fieldOf(elem, meta.updatedAtCol); uErr == nil {
			updatedAtField = uf
			vals[meta.updatedAtCol] = now
		}
	}

	var (
		deletedByField reflect.Value
		setDeletedBy   bool
		deletedByVal   reflect.Value
	)
	if IsUserstamping(ctx, m) && cfg.DeletedBy != "" {
		df, err := meta.fieldOf(elem, cfg.DeletedBy)
		if err != nil {
			return false, err
		}
		deletedByField = df
		if !isStampUnset(df) {
			vals[cfg.DeletedBy] = df.Interface()
			deletedByVal = df
			setDeletedBy = true
		} else {
			rawActor, err := ResolveUserID(ctx)
			if err != nil {
				return false, err
			}
			if rawActor != nil {
				dv, ok, err := convertUserID(rawActor, df.Type())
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
				deletedByVal = reflect.Zero(df.Type())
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

	setTimeField(deletedAtField, &now)
	if updatedAtField.IsValid() {
		setTimeField(updatedAtField, &now)
	}
	if setDeletedBy {
		deletedByField.Set(deletedByVal)
	}
	return true, nil
}

// Restore restores a soft-deleted model m, clearing deleted_at, clearing
// deleted_by (when userstamping is active and deleted_by is enabled, even for
// guests), and stamping updated_by (when userstamping is active, updated_by is
// enabled, and a user is authenticated).
//
// The UPDATE is guarded by WHERE <id> = ? AND <deleted_at> IS NOT NULL so
// restoring an untrashed record is a no-op that preserves updated_by. In-memory
// fields on m are updated only when a row was restored (returned bool true).
//
// PHP equivalent: $model->restore() + Restoring::handle().
func Restore[T any](ctx context.Context, m *T) (bool, error) {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return false, err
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
	deletedAtField, err := meta.fieldOf(elem, meta.deletedAtCol)
	if err != nil {
		return false, err
	}

	var (
		deletedByField reflect.Value
		hasDeletedBy   bool
		updatedByField reflect.Value
		hasUpdatedBy   bool
		updatedAtField reflect.Value
	)
	stamping := IsUserstamping(ctx, m)
	if stamping && cfg.DeletedBy != "" {
		df, err := meta.fieldOf(elem, cfg.DeletedBy)
		if err != nil {
			return false, err
		}
		deletedByField = df
		hasDeletedBy = true
	}
	if stamping && cfg.UpdatedBy != "" {
		uf, err := meta.fieldOf(elem, cfg.UpdatedBy)
		if err != nil {
			return false, err
		}
		updatedByField = uf
		hasUpdatedBy = true
	}
	if meta.hasUpdatedAt {
		if uaf, uErr := meta.fieldOf(elem, meta.updatedAtCol); uErr == nil {
			updatedAtField = uaf
		}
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
		if updatedAtField.IsValid() {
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
				uv, ok, err := convertUserID(rawActor, updatedByField.Type())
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
		return nil
	})
	if err != nil {
		return false, err
	}
	if !restored {
		return false, nil
	}

	setTimeField(deletedAtField, nil)
	if updatedAtField.IsValid() {
		setTimeField(updatedAtField, &now)
	}
	if hasDeletedBy {
		deletedByField.Set(reflect.Zero(deletedByField.Type()))
	}
	if setUpdatedBy {
		updatedByField.Set(updatedByValue)
	}
	return true, nil
}

// ForceDelete permanently deletes m inside a single transaction.
//
// When [UsingSoftDeletes](m) is true, userstamping is active, and deleted_by is
// enabled, ForceDelete stamps deleted_by in the database before issuing DELETE
// (preserving any explicit in-memory deleted_by or existing database deleted_by
// from a prior soft delete) so AFTER DELETE triggers observe OLD.deleted_by.
//
// Returns [*db.NotFoundError] without mutating m if the row does not exist.
//
// PHP equivalent: $model->forceDelete() + Deleting::handle().
func ForceDelete[T any](ctx context.Context, m *T) error {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return err
	}
	cfg, err := ColumnsOf(ctx, m)
	if err != nil {
		return err
	}
	keyVal, err := meta.keyValue(elem)
	if err != nil {
		return err
	}

	var (
		deletedByField reflect.Value
		newDeletedBy   reflect.Value
		setDeletedBy   bool
	)

	err = db.Transaction(ctx, func(txCtx context.Context) error {
		if UsingSoftDeletes(m) && IsUserstamping(txCtx, m) && cfg.DeletedBy != "" {
			df, err := meta.fieldOf(elem, cfg.DeletedBy)
			if err != nil {
				return err
			}
			deletedByField = df

			if !isStampUnset(df) {
				if _, err := db.Table(meta.table).
					Where(meta.keyField.Column, "=", keyVal).
					Update(txCtx, db.Values{cfg.DeletedBy: df.Interface()}); err != nil {
					return err
				}
			} else {
				var existing any
				err := db.Table(meta.table).
					Select(cfg.DeletedBy).
					Where(meta.keyField.Column, "=", keyVal).
					FirstInto(txCtx, &existing)
				if errors.Is(err, sql.ErrNoRows) {
					return &db.NotFoundError{Table: meta.table}
				}
				if err != nil {
					return err
				}
				if existing != nil {
					if dv, ok, convErr := convertUserID(existing, df.Type()); convErr == nil && ok {
						newDeletedBy = dv
						setDeletedBy = true
					}
				} else {
					rawActor, err := ResolveUserID(txCtx)
					if err != nil {
						return err
					}
					if rawActor != nil {
						dv, ok, err := convertUserID(rawActor, df.Type())
						if err != nil {
							return err
						}
						if ok {
							if _, err := db.Table(meta.table).
								Where(meta.keyField.Column, "=", keyVal).
								WhereNull(cfg.DeletedBy).
								Update(txCtx, db.Values{cfg.DeletedBy: dv.Interface()}); err != nil {
								return err
							}
							newDeletedBy = dv
							setDeletedBy = true
						}
					}
				}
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
		return nil
	})
	if err != nil {
		return err
	}

	if setDeletedBy {
		deletedByField.Set(newDeletedBy)
	}
	return nil
}
