// Provenance: ported from src/Userstamps.php and src/Traits/Userstamps.php
// in wildside/userstamps 4.0.0 (MIT).

package laraveluserstamps

import (
	"context"
	"reflect"

	"go.laravel.com/auth"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

// Resolver returns the user identifier to stamp for ctx, or (nil, nil) when no
// user is authenticated. Returning a non-nil error aborts the write operation
// and propagates that error to the caller.
//
// PHP equivalent: callback passed to Mattiverse\Userstamps\Userstamps::resolveUsing().
type Resolver func(ctx context.Context) (any, error)

type resolverOverrideKey struct{}

type resolverOverride struct {
	cleared bool
	fn      Resolver
}

type globalStampingKey struct{}
type typeStampingKey struct {
	typ reflect.Type
}

// WithResolver returns a copy of ctx that resolves the user ID using fn instead
// of any application resolver or go.laravel.com/auth.ID(ctx).
//
// Passing nil resolves to guest (nil, nil) and overrides any outer resolver or
// authenticated user, matching PHP's Userstamps::resolveUsing(fn () => null).
// To restore default resolution within a child scope, use [ClearResolver].
//
// PHP equivalent: Mattiverse\Userstamps\Userstamps::resolveUsing($callback),
// scoped safely to ctx with no global mutable state.
func WithResolver(ctx context.Context, fn Resolver) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, resolverOverrideKey{}, resolverOverride{fn: fn})
}

// ClearResolver returns a copy of ctx that ignores any outer [WithResolver],
// [ActingAs], [AsGuest], or [WithAppResolver] override and falls back directly
// to go.laravel.com/auth.ID(ctx).
func ClearResolver(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, resolverOverrideKey{}, resolverOverride{cleared: true})
}

// ActingAs returns a copy of ctx that stamps userID for all userstamps
// operations within that context. Passing nil or "" acts as [AsGuest].
func ActingAs(ctx context.Context, userID any) context.Context {
	if userID == nil {
		return AsGuest(ctx)
	}
	if s, ok := userID.(string); ok && s == "" {
		return AsGuest(ctx)
	}
	return WithResolver(ctx, func(context.Context) (any, error) {
		return userID, nil
	})
}

// AsGuest returns a copy of ctx that resolves to no user (nil), overriding any
// authenticated user in ctx or application-level resolver.
func AsGuest(ctx context.Context) context.Context {
	return WithResolver(ctx, nil)
}

// WithoutUserstamping returns a copy of ctx with userstamping paused for all
// models. Re-enable within a nested scope with [WithUserstamping].
//
// Because suppression lives only in ctx, it never leaks into concurrent
// goroutines or background queued jobs.
func WithoutUserstamping(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, globalStampingKey{}, false)
}

// WithUserstamping returns a copy of ctx with global context-level userstamping
// enabled, counteracting an outer [WithoutUserstamping]. Per-instance
// [userstamps.Control.StopUserstamping] flags still take effect.
func WithUserstamping(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, globalStampingKey{}, true)
}

// WithoutUserstampingFor returns a copy of ctx with userstamping paused only
// for model type T.
func WithoutUserstampingFor[T any](ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	t := derefType(reflect.TypeFor[T]())
	return context.WithValue(ctx, typeStampingKey{typ: t}, false)
}

// WithUserstampingFor returns a copy of ctx with type-scoped userstamping
// enabled for model type T, counteracting an outer [WithoutUserstampingFor].
func WithUserstampingFor[T any](ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	t := derefType(reflect.TypeFor[T]())
	return context.WithValue(ctx, typeStampingKey{typ: t}, true)
}

// IsUserstamping reports whether userstamping is active for m in ctx, checking
// context-level suppression ([WithoutUserstamping], [WithoutUserstampingFor])
// and per-instance control ([userstamps.Controller]).
//
// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::isUserstamping().
func IsUserstamping(ctx context.Context, m any) bool {
	if !contextStampingAllowed(ctx, typeOfModel(m)) {
		return false
	}
	if ctrl, ok := m.(userstamps.Controller); ok {
		return ctrl.IsUserstamping()
	}
	return true
}

func isStampingType[T any](ctx context.Context) bool {
	t := derefType(reflect.TypeFor[T]())
	if !contextStampingAllowed(ctx, t) {
		return false
	}
	var zero T
	if ctrl, ok := any(&zero).(userstamps.Controller); ok {
		return ctrl.IsUserstamping()
	}
	return true
}

func contextStampingAllowed(ctx context.Context, modelType reflect.Type) bool {
	if ctx == nil {
		return true
	}
	if modelType != nil {
		if v, ok := ctx.Value(typeStampingKey{typ: modelType}).(bool); ok {
			return v
		}
	}
	if v, ok := ctx.Value(globalStampingKey{}).(bool); ok {
		return v
	}
	return true
}

// ResolveUserID resolves the current actor ID for ctx using the precedence:
//  1. Context override ([WithResolver], [ActingAs], [AsGuest]);
//  2. Application-scoped resolver registered via [New]([WithAppResolver]);
//  3. Live authenticated user ID from go.laravel.com/auth.ID(ctx).
//
// Returning (nil, nil) indicates an unauthenticated (guest) actor.
//
// PHP equivalent: Mattiverse\Userstamps\Userstamps::getUserId().
func ResolveUserID(ctx context.Context) (any, error) {
	if ctx == nil {
		return nil, nil
	}
	if ov, ok := ctx.Value(resolverOverrideKey{}).(resolverOverride); ok {
		if !ov.cleared {
			if ov.fn == nil {
				return nil, nil
			}
			val, err := ov.fn(ctx)
			if err != nil {
				return nil, err
			}
			return normalizeEmptyActor(val), nil
		}
	} else if svc := lookupService(ctx); svc != nil && svc.resolver != nil {
		val, err := svc.resolver(ctx)
		if err != nil {
			return nil, err
		}
		return normalizeEmptyActor(val), nil
	}

	id := auth.ID(ctx)
	if id == "" {
		return nil, nil
	}
	return id, nil
}

func normalizeEmptyActor(val any) any {
	if val == nil {
		return nil
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
		val = rv.Interface()
	}
	if s, ok := val.(string); ok && s == "" {
		return nil
	}
	return val
}

func derefType(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

func typeOfModel(m any) reflect.Type {
	if m == nil {
		return nil
	}
	return derefType(reflect.TypeOf(m))
}
