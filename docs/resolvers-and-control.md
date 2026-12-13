# Resolvers and stamping control

Resolve user IDs from Laravel authentication, application-scoped resolvers, or context overrides, pause stamping per instance or context, and stamp bulk query updates and deletes.

## Actor resolution order

Every write evaluates `laraveluserstamps.ResolveUserID(ctx)` at most once, using this precedence:

1. **Context override** set via `WithResolver(ctx, fn)`, `ActingAs(ctx, id)`, or `AsGuest(ctx)`.
2. **Application-scoped resolver** registered via `laraveluserstamps.New(laraveluserstamps.WithAppResolver(fn))`.
3. **Live authentication** via `go.laravel.com/auth.ID(ctx)` (works automatically with `auth.Session`, `auth.Via`, and `auth.WithUser`).

Calling `ClearResolver(ctx)` bypasses outer context and application overrides inside that sub-context and falls back directly to `auth.ID(ctx)`.

Returning `(nil, nil)` (or `""`) from a custom resolver overrides `auth.ID(ctx)` and stamps as guest (`NULL` on create, no-op on update), matching PHP's `Userstamps::resolveUsing(fn () => null)`.

## Type conversion rules

`auth.ID(ctx)` returns a `string` identifier, while custom resolvers may return `int64`, `uint64`, `string`, `uuid.UUID`, or pointers. `laraveluserstamps` converts the resolved ID strictly to the target model field type:

- `nil` or `""` maps to guest (no actor).
- Numeric strings parse with exact bit-width overflow checks for signed and unsigned integer fields.
- UUID strings parse via `encoding.TextUnmarshaler` (including `github.com/google/uuid.UUID`).
- Non-numeric strings for integer fields, negative values for unsigned fields, and overflow values return `userstamps.ErrInvalidUserID` and abort the write instead of silently stamping `0`.

## Pausing and resuming userstamping

### Per-instance control

Embedding `userstamps.Control` gives every model struct its own unexported stamping flag (`IsUserstamping`, `StopUserstamping`, `StartUserstamping`):

```go
postA, _ := model.Find[Post](ctx, id)
postB, _ := model.Find[Post](ctx, id)

postA.StopUserstamping()
// postA.IsUserstamping() == false
// postB.IsUserstamping() == true (distinct struct value with the same ID)

_ = model.Update(ctx, &postA, db.Values{"title": "Silent edit"})
postA.StartUserstamping()
```

### Context-scoped control

Use context helpers when you want lexical suppression across multiple writes or bulk queries without mutating individual structs:

- `WithoutUserstamping(ctx)` pauses stamping for all models in that context.
- `WithUserstamping(ctx)` re-enables global stamping inside a nested context (per-instance `StopUserstamping` still applies).
- `WithoutUserstampingFor[Post](ctx)` and `WithUserstampingFor[Post](ctx)` pause or resume stamping for a single model type.

Because suppression and context resolver overrides are bound to the active Laravel execution unit (via `laravel.Once`), they never leak to sibling goroutines, synchronous `queue.DispatchSync` jobs, background workers, or parallel test applications. Use `CleanContext(ctx)` to clear overrides explicitly within the same unit.

## Bulk query helpers

`go.laravel.com/model.Builder` bulk operations skip model hooks by design. Use `UpdateWithUserstamps` and `DeleteWithUserstamps` to apply stamps to bulk queries:

```go
// Bulk update: adds updated_by when authenticated and stamping is active.
updated, err := laraveluserstamps.UpdateWithUserstamps(
	ctx,
	laraveluserstamps.Query[Post]().Where("status", "=", "draft"),
	db.Values{"status": "archived"},
)

// Bulk delete:
// - Soft-deleting models: single UPDATE setting deleted_at + deleted_by (preserves updated_by).
// - Hard-deleting models: snapshots matching keys once in a transaction, stamps deleted_by, and deletes those exact keys.
deleted, err := laraveluserstamps.DeleteWithUserstamps(
	ctx,
	laraveluserstamps.Query[Post]().Where("status", "=", "archived"),
)
```

A stamped bulk hard delete rolls back and returns zero plus an error if the stamp update or delete affects a different number of rows than expected. This covers triggers that silently skip a row.

For bulk hard deletes targeting a non-default database connection, bind the connection to `ctx` with `db.Connection(ctx, "name")` or `conn.Context(ctx)` before calling `DeleteWithUserstamps` (passing a builder with `.On(conn)` fails closed with `userstamps.ErrBuilderConnectionOverride`).
