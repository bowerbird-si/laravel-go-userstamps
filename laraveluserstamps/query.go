// Provenance: ported from src/UserstampsScope.php in wildside/userstamps 4.0.0 (MIT).

package laraveluserstamps

import (
	"context"
	"maps"
	"reflect"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

// Query returns a [model.Builder] for T that automatically excludes soft-deleted
// rows (WHERE deleted_at IS NULL) when T uses soft deletes. For standard models
// without soft deletes, Query is equivalent to [model.Query].
func Query[T any]() *model.Builder[T] {
	b := model.Query[T]()
	var zero T
	if UsingSoftDeletes(&zero) {
		return WithoutTrashed(b)
	}
	return b
}

// WithTrashed returns a [model.Builder] for T including soft-deleted rows.
//
// PHP equivalent: Model::withTrashed().
func WithTrashed[T any]() *model.Builder[T] {
	return model.Query[T]()
}

// WithoutTrashed constrains b to non-deleted rows (WHERE deleted_at IS NULL).
//
// PHP equivalent: Illuminate\Database\Eloquent\SoftDeletes default scope.
func WithoutTrashed[T any](b *model.Builder[T]) *model.Builder[T] {
	if b == nil {
		return nil
	}
	meta, err := metaFor(reflect.TypeFor[T]())
	if err != nil || !meta.hasDeletedAt {
		return b
	}
	return b.WhereNull(meta.deletedAtCol)
}

// OnlyTrashed constrains b to soft-deleted rows (WHERE deleted_at IS NOT NULL).
//
// PHP equivalent: Model::onlyTrashed().
func OnlyTrashed[T any](b *model.Builder[T]) *model.Builder[T] {
	if b == nil {
		return nil
	}
	meta, err := metaFor(reflect.TypeFor[T]())
	if err != nil || !meta.hasDeletedAt {
		return b
	}
	return b.WhereNotNull(meta.deletedAtCol)
}

// UpdateWithUserstamps updates every row matched by b with values, adding the
// configured updated_by column when userstamping is active and an actor is
// resolved. The caller's values map is never mutated.
//
// PHP equivalent: Builder::updateWithUserstamps($values).
func UpdateWithUserstamps[T any](ctx context.Context, b *model.Builder[T], values db.Values) (int64, error) {
	if b == nil {
		return 0, userstamps.ErrNilQuery
	}
	meta, err := metaFor(reflect.TypeFor[T]())
	if err != nil {
		return 0, err
	}
	cfg, err := columnsForType[T](ctx)
	if err != nil {
		return 0, err
	}

	cloned := maps.Clone(values)
	if cloned == nil {
		cloned = db.Values{}
	}

	if isStampingType[T](ctx) && cfg.UpdatedBy != "" {
		if fieldType, ok := meta.fieldTypes[cfg.UpdatedBy]; ok {
			rawActor, err := ResolveUserID(ctx)
			if err != nil {
				return 0, err
			}
			if rawActor != nil {
				uv, ok, err := convertUserID(rawActor, fieldType)
				if err != nil {
					return 0, err
				}
				if ok {
					cloned[cfg.UpdatedBy] = uv.Interface()
				}
			}
		}
	}

	return b.Update(ctx, cloned)
}

// DeleteWithUserstamps deletes every row matched by b while stamping deleted_by
// when userstamping is active and an actor is resolved.
//
//   - For soft-deleting models, DeleteWithUserstamps executes a single UPDATE
//     setting deleted_at (and deleted_by when authenticated) without running
//     UpdatingHook, so updated_by is preserved.
//   - For hard-deleting models that declare the deleted_by column on T,
//     DeleteWithUserstamps stamps deleted_by before issuing DELETE inside a
//     single transaction so AFTER DELETE triggers observe OLD.deleted_by.
//     To target a non-default connection, bind it to ctx via db.Connection or
//     conn.Context before calling DeleteWithUserstamps.
//
// PHP equivalent: Builder::deleteWithUserstamps().
func DeleteWithUserstamps[T any](ctx context.Context, b *model.Builder[T]) (int64, error) {
	if b == nil {
		return 0, userstamps.ErrNilQuery
	}
	meta, err := metaFor(reflect.TypeFor[T]())
	if err != nil {
		return 0, err
	}
	cfg, err := columnsForType[T](ctx)
	if err != nil {
		return 0, err
	}

	var zero T
	softDeletes := UsingSoftDeletes(&zero)

	var (
		hasActorVal bool
		actorVal    any
	)
	if isStampingType[T](ctx) && cfg.DeletedBy != "" {
		if fieldType, ok := meta.fieldTypes[cfg.DeletedBy]; ok {
			rawActor, err := ResolveUserID(ctx)
			if err != nil {
				return 0, err
			}
			if rawActor != nil {
				dv, ok, err := convertUserID(rawActor, fieldType)
				if err != nil {
					return 0, err
				}
				if ok {
					actorVal = dv.Interface()
					hasActorVal = true
				}
			}
		}
	}

	if softDeletes {
		if !meta.hasDeletedAt {
			return 0, userstamps.ErrMissingColumn
		}
		vals := db.Values{
			meta.deletedAtCol: stampTimestamp(ctx),
		}
		if hasActorVal {
			vals[cfg.DeletedBy] = actorVal
		}
		return b.Update(ctx, vals)
	}

	if !hasActorVal {
		return b.Delete(ctx)
	}

	var affected int64
	err = db.Transaction(ctx, func(txCtx context.Context) error {
		if _, err := b.Update(txCtx, db.Values{cfg.DeletedBy: actorVal}); err != nil {
			return err
		}
		var delErr error
		affected, delErr = b.Delete(txCtx)
		return delErr
	})
	return affected, err
}
