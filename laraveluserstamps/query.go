// Provenance: ported from src/UserstampsScope.php in wildside/userstamps 4.0.0 (MIT).

package laraveluserstamps

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

const bulkKeyChunkSize = 500

// Query returns a [model.Builder] for T that excludes soft-deleted rows
// (WHERE deleted_at IS NULL) when T uses soft deletes. For standard models
// without soft deletes, Query is equivalent to [model.Query].
//
// When adding OrWhere clauses to Query[T]() or [WithoutTrashed], wrap the
// disjunction inside WhereGroup so the deleted_at IS NULL predicate applies to
// every branch:
//
//	laraveluserstamps.Query[Post]().WhereGroup(func(q *model.Builder[Post]) *model.Builder[Post] {
//		return q.Where("status", "=", "draft").OrWhere("status", "=", "review")
//	})
//
// Query panics if T declares invalid soft-delete metadata (such as a
// [DeletedAtColumnConfigurer] naming a non-existent or invalid column).
func Query[T any]() *model.Builder[T] {
	meta, err := metaFor(reflect.TypeFor[T]())
	if err != nil {
		panic(err.Error())
	}
	if meta.softDeleteErr != nil {
		panic("laraveluserstamps: " + meta.softDeleteErr.Error())
	}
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
	meta, err := metaFor(reflect.TypeFor[T]())
	if err != nil {
		panic(err.Error())
	}
	if meta.softDeleteErr != nil {
		panic("laraveluserstamps: " + meta.softDeleteErr.Error())
	}
	return model.Query[T]()
}

// WithoutTrashed constrains b to non-deleted rows (WHERE deleted_at IS NULL).
// Wrap subsequent OrWhere conditions in WhereGroup so the live-row constraint
// applies to every branch.
//
// PHP equivalent: Illuminate\Database\Eloquent\SoftDeletes default scope.
func WithoutTrashed[T any](b *model.Builder[T]) *model.Builder[T] {
	if b == nil {
		return nil
	}
	meta, err := metaFor(reflect.TypeFor[T]())
	if err != nil {
		panic(err.Error())
	}
	if meta.softDeleteErr != nil {
		panic("laraveluserstamps: " + meta.softDeleteErr.Error())
	}
	if !meta.hasDeletedAt {
		return b
	}
	return b.WhereNull(meta.deletedAtCol)
}

// OnlyTrashed constrains b to soft-deleted rows (WHERE deleted_at IS NOT NULL).
// Wrap subsequent OrWhere conditions in WhereGroup so the trashed constraint
// applies to every branch.
//
// PHP equivalent: Model::onlyTrashed().
func OnlyTrashed[T any](b *model.Builder[T]) *model.Builder[T] {
	if b == nil {
		return nil
	}
	meta, err := metaFor(reflect.TypeFor[T]())
	if err != nil {
		panic(err.Error())
	}
	if meta.softDeleteErr != nil {
		panic("laraveluserstamps: " + meta.softDeleteErr.Error())
	}
	if !meta.hasDeletedAt {
		return b
	}
	return b.WhereNotNull(meta.deletedAtCol)
}

// UpdateWithUserstamps updates every row matched by b with values, adding the
// configured updated_by column when userstamping is active, UpdatedBy is
// enabled (non-empty), and an actor is resolved. The caller's values map is
// never mutated.
//
// Returns [userstamps.ErrMissingColumn] if UpdatedBy is enabled in the model's
// ColumnConfig but T has no matching struct field. When UpdatedBy is explicitly
// disabled (""), UpdateWithUserstamps runs b.Update without stamping.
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
	if meta.softDeleteErr != nil {
		return 0, meta.softDeleteErr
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
		fieldType, ok := meta.fieldTypes[cfg.UpdatedBy]
		if !ok {
			return 0, fmt.Errorf("%w: model %s has no column %q", userstamps.ErrMissingColumn, meta.typ.Name(), cfg.UpdatedBy)
		}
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

	return b.Update(ctx, cloned)
}

// DeleteWithUserstamps deletes every row matched by b while stamping deleted_by
// when userstamping is active, DeletedBy is enabled (non-empty), and an actor
// is resolved.
//
//   - For soft-deleting models, DeleteWithUserstamps executes a single UPDATE
//     setting deleted_at (and deleted_by when authenticated) without running
//     UpdatingHook, so updated_by is preserved.
//   - For hard-deleting models, DeleteWithUserstamps snapshots the matching
//     primary keys once inside a single transaction, stamps deleted_by on those
//     exact keys, and deletes those exact keys so filters on deleted_by or
//     updated_at can never stamp a surviving row and AFTER DELETE triggers
//     observe OLD.deleted_by. If either statement affects fewer or more rows
//     than expected, the transaction rolls back and the function returns zero
//     and an error.
//   - If b overrides its connection via Builder.On(conn) to a different
//     connection than ctx during a stamped hard delete, DeleteWithUserstamps
//     fails closed with [userstamps.ErrBuilderConnectionOverride]; bind the
//     target connection to ctx via conn.Context(ctx) or db.Connection(ctx, name).
//   - Returns [userstamps.ErrMissingColumn] if DeletedBy is enabled in
//     ColumnConfig but T has no matching struct field. Explicitly disable
//     DeletedBy ("") to run bulk deletes without stamping.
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
	if meta.softDeleteErr != nil {
		return 0, meta.softDeleteErr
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
		fieldType, ok := meta.fieldTypes[cfg.DeletedBy]
		if !ok {
			return 0, fmt.Errorf("%w: model %s has no column %q", userstamps.ErrMissingColumn, meta.typ.Name(), cfg.DeletedBy)
		}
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

	if softDeletes {
		if !meta.hasDeletedAt {
			return 0, fmt.Errorf("%w: model %s has no column %q", userstamps.ErrMissingColumn, meta.typ.Name(), meta.deletedAtCol)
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

	if !meta.hasKey {
		return 0, fmt.Errorf("%w: model %s has no ID field", userstamps.ErrMissingPrimaryKey, meta.typ.Name())
	}

	// Reject builders carrying .On(otherConn) before writing so stamped UPDATE
	// and DELETE cannot silently split across connections outside txCtx.
	if builderHasConnectionOverride(b) {
		return 0, userstamps.ErrBuilderConnectionOverride
	}

	return db.TransactionValue(ctx, func(txCtx context.Context) (int64, error) {
		keys, err := b.Pluck[any](txCtx, meta.keyField.Column)
		if err != nil {
			return 0, err
		}
		var affected int64
		for chunk := range slices.Chunk(uniqueDeleteKeys(keys), bulkKeyChunkSize) {
			targets := db.Table(meta.table).WhereIn(meta.keyField.Column, chunk)
			stamped, err := targets.Update(txCtx, db.Values{cfg.DeletedBy: actorVal})
			if err != nil {
				return 0, err
			}
			expected := int64(len(chunk))
			if stamped != expected {
				// MySQL with clientFoundRows=false reports 0 changed rows for rows
				// that already hold actorVal in deleted_by. Use a locking read (so
				// InnoDB reads current committed/updated rows rather than an earlier
				// snapshot, and PostgreSQL accepts FOR UPDATE without aggregates) to
				// confirm every row in the chunk now holds actorVal, while still
				// rolling back when a trigger (for example SQLite RAISE(IGNORE))
				// prevented stamping.
				verified, verifyErr := db.Table(meta.table).
					WhereIn(meta.keyField.Column, chunk).
					Where(cfg.DeletedBy, "=", actorVal).
					LockForUpdate().
					Pluck[any](txCtx, meta.keyField.Column)
				if verifyErr != nil {
					return 0, verifyErr
				}
				if int64(len(verified)) != expected {
					return 0, fmt.Errorf("userstamps: bulk hard delete expected to stamp %d rows, stamped %d", expected, len(verified))
				}
			}
			deleted, err := targets.Delete(txCtx)
			if err != nil {
				return 0, err
			}
			if deleted != expected {
				return 0, fmt.Errorf("userstamps: bulk hard delete expected to delete %d rows, deleted %d", expected, deleted)
			}
			affected += deleted
		}
		return affected, nil
	})
}

// Joins and unions can return the same primary key more than once.
func uniqueDeleteKeys(keys []any) []any {
	type binaryKey string
	seen := make(map[any]struct{}, len(keys))
	unique := keys[:0]
	for _, key := range keys {
		identity := key
		if bytes, ok := key.([]byte); ok {
			identity = binaryKey(bytes)
		}
		if _, ok := seen[identity]; !ok {
			seen[identity] = struct{}{}
			unique = append(unique, key)
		}
	}
	return unique
}

func builderHasConnectionOverride[T any](b *model.Builder[T]) bool {
	if b == nil {
		return false
	}
	rv := reflect.ValueOf(b).Elem()
	connField := rv.FieldByName("conn")
	return connField.IsValid() && !connField.IsNil()
}
