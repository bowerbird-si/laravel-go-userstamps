// Provenance: ported from src/Traits/Userstamps.php in wildside/userstamps 4.0.0 (MIT).

package laraveluserstamps

import (
	"context"
	"database/sql"
	"errors"
	"reflect"

	"go.laravel.com/model"
)

// Creator loads the user model of type U referenced by m's created_by column.
// Returns (nil, nil) when created_by is disabled (""), nil/zero, or no matching
// user row exists.
//
// Models may also declare native eager-loadable relationships with:
//
//	Creator *User `model:"belongs_to,foreign_key=created_by"`
//
// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::creator().
func Creator[U any, T any](ctx context.Context, m *T) (*U, error) {
	return loadStampUser[U](ctx, m, func(c userstampsCol) string { return c.createdBy })
}

// Editor loads the user model of type U referenced by m's updated_by column.
// Returns (nil, nil) when updated_by is disabled (""), nil/zero, or no matching
// user row exists.
//
// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::editor().
func Editor[U any, T any](ctx context.Context, m *T) (*U, error) {
	return loadStampUser[U](ctx, m, func(c userstampsCol) string { return c.updatedBy })
}

// Destroyer loads the user model of type U referenced by m's deleted_by column.
// Returns (nil, nil) when deleted_by is disabled (""), nil/zero, or no matching
// user row exists.
//
// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::destroyer().
func Destroyer[U any, T any](ctx context.Context, m *T) (*U, error) {
	return loadStampUser[U](ctx, m, func(c userstampsCol) string { return c.deletedBy })
}

type userstampsCol struct {
	createdBy string
	updatedBy string
	deletedBy string
}

func loadStampUser[U any, T any](ctx context.Context, m *T, pick func(userstampsCol) string) (*U, error) {
	meta, elem, err := inspectModelPtr(m)
	if err != nil {
		return nil, err
	}
	if meta.softDeleteErr != nil {
		return nil, meta.softDeleteErr
	}
	cfg, err := ColumnsOf(ctx, m)
	if err != nil {
		return nil, err
	}
	col := pick(userstampsCol{
		createdBy: cfg.CreatedBy,
		updatedBy: cfg.UpdatedBy,
		deletedBy: cfg.DeletedBy,
	})
	if col == "" {
		return nil, nil
	}
	fv, present, err := meta.peekField(elem, col)
	if err != nil {
		return nil, err
	}
	if !present || isStampUnset(fv) {
		return nil, nil
	}
	fkVal := fv.Interface()
	if fv.Kind() == reflect.Pointer {
		fkVal = fv.Elem().Interface()
	}

	user, err := model.Find[U](ctx, fkVal)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}
