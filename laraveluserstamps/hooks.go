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
//   - Leaves unfilled pointer fields nil when unauthenticated, so model.Create
//     writes explicit SQL NULL (overriding database column defaults).
//
// PHP equivalent: Mattiverse\Userstamps\Listeners\Creating::handle().
func Creating(ctx context.Context, m any) error {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return err
	}
	cfg, err := ColumnsOf(ctx, m)
	if err != nil {
		return err
	}
	if !IsUserstamping(ctx, m) || cfg.CreatedBy == "" {
		return nil
	}

	createdField, err := meta.fieldOf(elem, cfg.CreatedBy)
	if err != nil {
		return err
	}
	needCreated := isStampUnset(createdField)

	var (
		updatedField reflect.Value
		hasUpdated   bool
		needUpdated  bool
	)
	if cfg.UpdatedBy != "" {
		uf, err := meta.fieldOf(elem, cfg.UpdatedBy)
		if err != nil {
			return err
		}
		updatedField = uf
		hasUpdated = true
		needUpdated = isStampUnset(uf)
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

	if needCreated {
		cv, ok, err := convertUserID(rawActor, createdField.Type())
		if err != nil {
			return err
		}
		if ok {
			createdField.Set(cv)
		}
	}
	if needUpdated && hasUpdated {
		uv, ok, err := convertUserID(rawActor, updatedField.Type())
		if err != nil {
			return err
		}
		if ok {
			updatedField.Set(uv)
		}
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
	cfg, err := ColumnsOf(ctx, m)
	if err != nil {
		return err
	}
	if !IsUserstamping(ctx, m) || cfg.UpdatedBy == "" {
		return nil
	}

	updatedField, err := meta.fieldOf(elem, cfg.UpdatedBy)
	if err != nil {
		return err
	}

	rawActor, err := ResolveUserID(ctx)
	if err != nil {
		return err
	}
	if rawActor == nil {
		return nil
	}

	uv, ok, err := convertUserID(rawActor, updatedField.Type())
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
// Behaviour matches wildside/userstamps Deleting::handle:
//   - Only runs when [UsingSoftDeletes](m) is true.
//   - No-op when userstamping is paused or DeletedBy is disabled ("").
//   - Preserves an explicit non-nil DeletedBy on m or an existing non-null
//     deleted_by in the database without calling the resolver.
//   - Runs inside model.Delete's transaction so AFTER DELETE triggers observe
//     OLD.deleted_by, and never fires UpdatingHook (preserving updated_by).
//
// PHP equivalent: Mattiverse\Userstamps\Listeners\Deleting::handle().
func Deleting(ctx context.Context, m any) error {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return err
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
	deletedField, err := meta.fieldOf(elem, cfg.DeletedBy)
	if err != nil {
		return err
	}

	if !isStampUnset(deletedField) {
		_, err := db.Table(meta.table).
			Where(meta.keyField.Column, "=", keyVal).
			Update(ctx, db.Values{cfg.DeletedBy: deletedField.Interface()})
		return err
	}

	// Check DB truth so a stale struct copy does not overwrite an earlier
	// soft-deleter's deleted_by.
	var existing any
	err = db.Table(meta.table).
		Select(cfg.DeletedBy).
		Where(meta.keyField.Column, "=", keyVal).
		FirstInto(ctx, &existing)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if existing != nil {
		if dv, ok, convErr := convertUserID(existing, deletedField.Type()); convErr == nil && ok {
			deletedField.Set(dv)
		}
		return nil
	}

	rawActor, err := ResolveUserID(ctx)
	if err != nil {
		return err
	}
	if rawActor == nil {
		return nil
	}
	dv, ok, err := convertUserID(rawActor, deletedField.Type())
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	affected, err := db.Table(meta.table).
		Where(meta.keyField.Column, "=", keyVal).
		WhereNull(cfg.DeletedBy).
		Update(ctx, db.Values{cfg.DeletedBy: dv.Interface()})
	if err != nil {
		return err
	}
	if affected > 0 {
		deletedField.Set(dv)
	}
	return nil
}
