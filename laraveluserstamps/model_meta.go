package laraveluserstamps

import (
	"context"
	"encoding"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"sync"
	"time"

	"go.laravel.com/db"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

// ColumnConfigurer is an optional interface implemented by models that customize
// or disable their userstamp column names.
//
// PHP equivalent: CREATED_BY, UPDATED_BY, and DELETED_BY constants on a model.
type ColumnConfigurer interface {
	UserstampsColumns() userstamps.ColumnConfig
}

// SoftDeleter is an optional interface implemented by models to explicitly
// declare whether soft deletes are enabled. Models that do not implement
// SoftDeleter are treated as soft-deleting automatically when they declare a
// deleted_at *time.Time column field (or custom [DeletedAtColumnConfigurer]).
//
// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::usingSoftDeletes().
type SoftDeleter interface {
	UsingSoftDeletes() bool
}

// DeletedAtColumnConfigurer is an optional interface implemented by models that
// use a custom soft-delete timestamp column name instead of "deleted_at".
//
// The returned column name must pass [userstamps.ValidateColumnName] and match
// a *time.Time field on the model struct; invalid metadata fails closed so a
// soft-deleting model can never silently fall back to hard deletes.
type DeletedAtColumnConfigurer interface {
	DeletedAtColumn() string
}

type modelMeta struct {
	typ              reflect.Type
	table            string
	keyField         db.Field
	hasKey           bool
	byColumn         map[string]db.Field
	fieldTypes       map[string]reflect.Type
	updatedAtCol     string
	hasUpdatedAt     bool
	deletedAtCol     string
	hasDeletedAt     bool
	softDeletes      bool
	explicitDelAtCol bool
	softDeleteErr    error
}

var metaCache sync.Map // reflect.Type -> *modelMeta

func metaFor(t reflect.Type) (*modelMeta, error) {
	t = derefType(t)
	if t == nil || t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: expected struct model, got %v", userstamps.ErrNilModel, t)
	}
	if cached, ok := metaCache.Load(t); ok {
		return cached.(*modelMeta), nil
	}

	m := &modelMeta{
		typ:          t,
		table:        db.TableName(t.Name()),
		byColumn:     make(map[string]db.Field),
		fieldTypes:   make(map[string]reflect.Type),
		deletedAtCol: userstamps.DefaultDeletedAt,
	}

	zeroPtr := reflect.New(t).Interface()
	if named, ok := zeroPtr.(interface{ TableName() string }); ok {
		m.table = named.TableName()
	}
	if dac, ok := zeroPtr.(DeletedAtColumnConfigurer); ok {
		m.explicitDelAtCol = true
		col := dac.DeletedAtColumn()
		if err := userstamps.ValidateColumnName(col); err != nil {
			m.softDeleteErr = fmt.Errorf("model %s DeletedAtColumn: %w", t.Name(), err)
		} else {
			m.deletedAtCol = col
		}
	}

	idField, hasIDName := t.FieldByName("ID")
	timeType := reflect.TypeFor[time.Time]()
	timePtrType := reflect.TypeFor[*time.Time]()

	for _, f := range db.Fields(t) {
		sf := t.FieldByIndex(f.Index)
		m.byColumn[f.Column] = f
		m.fieldTypes[f.Column] = sf.Type
		if hasIDName && reflect.DeepEqual(f.Index, idField.Index) {
			m.keyField = f
			m.hasKey = true
		}
		if f.Column == "updated_at" && (sf.Type == timeType || sf.Type == timePtrType) {
			m.updatedAtCol = f.Column
			m.hasUpdatedAt = true
		}
		if m.softDeleteErr == nil && f.Column == m.deletedAtCol && sf.Type == timePtrType {
			m.hasDeletedAt = true
		}
	}

	if sd, ok := zeroPtr.(SoftDeleter); ok {
		m.softDeletes = sd.UsingSoftDeletes()
		if m.softDeletes && m.softDeleteErr == nil && !m.hasDeletedAt {
			m.softDeleteErr = fmt.Errorf("%w: model %s enables soft deletes but has no *time.Time column %q", userstamps.ErrMissingColumn, t.Name(), m.deletedAtCol)
		}
	} else if m.explicitDelAtCol {
		// Explicit DeletedAtColumnConfigurer must name a *time.Time column;
		// fail closed rather than silently treating a typo as hard-deleting.
		m.softDeletes = true
		if m.softDeleteErr == nil && !m.hasDeletedAt {
			m.softDeleteErr = fmt.Errorf("%w: model %s declares DeletedAtColumn %q without a matching *time.Time field", userstamps.ErrMissingColumn, t.Name(), m.deletedAtCol)
		}
	} else {
		m.softDeletes = m.hasDeletedAt
	}

	actual, _ := metaCache.LoadOrStore(t, m)
	return actual.(*modelMeta), nil
}

// ColumnsOf returns the validated [userstamps.ColumnConfig] for model m.
//
// Models implementing [ColumnConfigurer] return their configured columns.
// Otherwise ColumnsOf falls back to the active [*Service] default columns (if
// installed on ctx) or [userstamps.DefaultColumns].
//
// PHP equivalent: getCreatedByColumn(), getUpdatedByColumn(), getDeletedByColumn().
func ColumnsOf(ctx context.Context, m any) (userstamps.ColumnConfig, error) {
	if isNilPointer(m) {
		return userstamps.ColumnConfig{}, userstamps.ErrNilModel
	}
	var cfg userstamps.ColumnConfig
	if cc, ok := m.(ColumnConfigurer); ok {
		cfg = cc.UserstampsColumns()
	} else if svc := lookupService(ctx); svc != nil {
		cfg = svc.Columns()
	} else {
		cfg = userstamps.DefaultColumns()
	}
	if err := cfg.Validate(); err != nil {
		return userstamps.ColumnConfig{}, err
	}
	return cfg, nil
}

func columnsForType[T any](ctx context.Context) (userstamps.ColumnConfig, error) {
	var zero T
	return ColumnsOf(ctx, &zero)
}

// UsingSoftDeletes reports whether model m uses soft deletes.
//
// Models implementing [SoftDeleter] return their explicit setting; otherwise
// UsingSoftDeletes returns true when m declares a nullable *time.Time
// deleted_at field or implements [DeletedAtColumnConfigurer].
//
// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::usingSoftDeletes().
func UsingSoftDeletes(m any) bool {
	if isNilPointer(m) {
		return false
	}
	if sd, ok := m.(SoftDeleter); ok {
		return sd.UsingSoftDeletes()
	}
	meta, err := metaFor(reflect.TypeOf(m))
	if err != nil {
		return false
	}
	return meta.softDeletes
}

func inspectModelPtr(m any) (*modelMeta, reflect.Value, error) {
	if m == nil {
		return nil, reflect.Value{}, userstamps.ErrNilModel
	}
	rv := reflect.ValueOf(m)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return nil, reflect.Value{}, fmt.Errorf("%w: expected non-nil pointer to struct, got %T", userstamps.ErrNilModel, m)
	}
	meta, err := metaFor(rv.Elem().Type())
	if err != nil {
		return nil, reflect.Value{}, err
	}
	return meta, rv.Elem(), nil
}

func (m *modelMeta) keyValue(elem reflect.Value) (any, error) {
	if !m.hasKey {
		return nil, fmt.Errorf("%w: model %s has no ID field", userstamps.ErrMissingPrimaryKey, m.typ.Name())
	}
	kv, ok := peekFieldIndex(elem, m.keyField.Index)
	if !ok || kv.IsZero() {
		return nil, fmt.Errorf("%w: model %s has zero ID", userstamps.ErrMissingPrimaryKey, m.typ.Name())
	}
	return kv.Interface(), nil
}

// fieldOf returns the addressable reflect.Value for column, allocating nil
// embedded struct pointers when writing.
func (m *modelMeta) fieldOf(elem reflect.Value, column string) (reflect.Value, error) {
	f, ok := m.byColumn[column]
	if !ok {
		return reflect.Value{}, fmt.Errorf("%w: model %s has no column %q", userstamps.ErrMissingColumn, m.typ.Name(), column)
	}
	return f.Value(elem), nil
}

// peekField reads column without allocating nil embedded struct pointers.
// Returns (zero, false, nil) if an intermediate embedded struct pointer is nil.
func (m *modelMeta) peekField(elem reflect.Value, column string) (reflect.Value, bool, error) {
	f, ok := m.byColumn[column]
	if !ok {
		return reflect.Value{}, false, fmt.Errorf("%w: model %s has no column %q", userstamps.ErrMissingColumn, m.typ.Name(), column)
	}
	v, present := peekFieldIndex(elem, f.Index)
	return v, present, nil
}

func peekFieldIndex(v reflect.Value, index []int) (reflect.Value, bool) {
	for i, x := range index {
		if i > 0 && v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return reflect.Value{}, false
			}
			v = v.Elem()
		}
		v = v.Field(x)
	}
	return v, true
}

func isStampUnset(fv reflect.Value) bool {
	if !fv.IsValid() {
		return true
	}
	if fv.Kind() == reflect.Pointer {
		return fv.IsNil()
	}
	return fv.IsZero()
}

// convertUserID converts raw (returned by ResolveUserID) into a value matching
// targetType (typically *int64, *int, *uint64, *string, or *uuid.UUID).
//
// Returns (zero, false, nil) when raw is nil or an empty string (including
// defined string types), representing SQL NULL / guest. Rejects unparseable or
// out-of-range values with userstamps.ErrInvalidUserID so an invalid actor ID
// never silently stamps 0.
func convertUserID(raw any, targetType reflect.Type) (reflect.Value, bool, error) {
	if raw == nil {
		return reflect.Zero(targetType), false, nil
	}
	rawVal := reflect.ValueOf(raw)
	if rawVal.Kind() == reflect.Pointer {
		if rawVal.IsNil() {
			return reflect.Zero(targetType), false, nil
		}
		rawVal = rawVal.Elem()
	}
	if rawVal.Kind() == reflect.String && rawVal.String() == "" {
		return reflect.Zero(targetType), false, nil
	}

	isPtr := targetType.Kind() == reflect.Pointer
	elemType := targetType
	if isPtr {
		elemType = targetType.Elem()
	}

	converted, err := convertScalarUserID(rawVal, elemType)
	if err != nil {
		return reflect.Zero(targetType), false, err
	}

	if isPtr {
		ptr := reflect.New(elemType)
		ptr.Elem().Set(converted)
		return ptr, true, nil
	}
	return converted, true, nil
}

func convertScalarUserID(rawVal reflect.Value, elemType reflect.Type) (reflect.Value, error) {
	if rawVal.Type().AssignableTo(elemType) {
		return rawVal, nil
	}

	// Handle string input (including auth.ID(ctx) text identifiers and defined string types).
	if rawVal.Kind() == reflect.String {
		s := rawVal.String()
		switch elemType.Kind() {
		case reflect.String:
			return reflect.ValueOf(s).Convert(elemType), nil
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			n, err := strconv.ParseInt(s, 10, elemType.Bits())
			if err != nil {
				return reflect.Value{}, fmt.Errorf("%w: cannot parse %q as %s: %v", userstamps.ErrInvalidUserID, s, elemType, err)
			}
			v := reflect.New(elemType).Elem()
			v.SetInt(n)
			return v, nil
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			u, err := strconv.ParseUint(s, 10, elemType.Bits())
			if err != nil {
				return reflect.Value{}, fmt.Errorf("%w: cannot parse %q as %s: %v", userstamps.ErrInvalidUserID, s, elemType, err)
			}
			v := reflect.New(elemType).Elem()
			v.SetUint(u)
			return v, nil
		default:
			ptr := reflect.New(elemType)
			if tu, ok := ptr.Interface().(encoding.TextUnmarshaler); ok {
				if err := tu.UnmarshalText([]byte(s)); err != nil {
					return reflect.Value{}, fmt.Errorf("%w: cannot parse %q as %s: %v", userstamps.ErrInvalidUserID, s, elemType, err)
				}
				return ptr.Elem(), nil
			}
		}
		return reflect.Value{}, fmt.Errorf("%w: cannot convert string %q to %s", userstamps.ErrInvalidUserID, s, elemType)
	}

	// Handle signed integer source values.
	switch rawVal.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n := rawVal.Int()
		switch elemType.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			v := reflect.New(elemType).Elem()
			if v.OverflowInt(n) {
				return reflect.Value{}, fmt.Errorf("%w: value %d overflows %s", userstamps.ErrInvalidUserID, n, elemType)
			}
			v.SetInt(n)
			return v, nil
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			if n < 0 {
				return reflect.Value{}, fmt.Errorf("%w: negative value %d cannot convert to %s", userstamps.ErrInvalidUserID, n, elemType)
			}
			v := reflect.New(elemType).Elem()
			if v.OverflowUint(uint64(n)) {
				return reflect.Value{}, fmt.Errorf("%w: value %d overflows %s", userstamps.ErrInvalidUserID, n, elemType)
			}
			v.SetUint(uint64(n))
			return v, nil
		case reflect.String:
			return reflect.ValueOf(strconv.FormatInt(n, 10)).Convert(elemType), nil
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u := rawVal.Uint()
		switch elemType.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			if u > math.MaxInt64 {
				return reflect.Value{}, fmt.Errorf("%w: value %d overflows %s", userstamps.ErrInvalidUserID, u, elemType)
			}
			v := reflect.New(elemType).Elem()
			if v.OverflowInt(int64(u)) {
				return reflect.Value{}, fmt.Errorf("%w: value %d overflows %s", userstamps.ErrInvalidUserID, u, elemType)
			}
			v.SetInt(int64(u))
			return v, nil
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			v := reflect.New(elemType).Elem()
			if v.OverflowUint(u) {
				return reflect.Value{}, fmt.Errorf("%w: value %d overflows %s", userstamps.ErrInvalidUserID, u, elemType)
			}
			v.SetUint(u)
			return v, nil
		case reflect.String:
			return reflect.ValueOf(strconv.FormatUint(u, 10)).Convert(elemType), nil
		}
	}

	// Handle TextMarshaler (e.g. uuid.UUID -> string).
	if elemType.Kind() == reflect.String {
		if tm, ok := rawVal.Interface().(encoding.TextMarshaler); ok {
			b, err := tm.MarshalText()
			if err != nil {
				return reflect.Value{}, fmt.Errorf("%w: marshal %T: %v", userstamps.ErrInvalidUserID, rawVal.Interface(), err)
			}
			return reflect.ValueOf(string(b)).Convert(elemType), nil
		}
	}

	return reflect.Value{}, fmt.Errorf("%w: cannot convert %s to %s", userstamps.ErrInvalidUserID, rawVal.Type(), elemType)
}

func stampTimestamp(ctx context.Context) time.Time {
	return time.Now().UTC().Truncate(db.From(ctx).TimePrecision())
}

func setTimeField(fv reflect.Value, at *time.Time) {
	if fv.Type() == reflect.TypeFor[*time.Time]() {
		if at == nil {
			fv.Set(reflect.Zero(fv.Type()))
			return
		}
		copied := *at
		fv.Set(reflect.ValueOf(&copied))
		return
	}
	if fv.Type() == reflect.TypeFor[time.Time]() && at != nil {
		fv.Set(reflect.ValueOf(*at))
	}
}
