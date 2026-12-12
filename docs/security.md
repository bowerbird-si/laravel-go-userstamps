# Security

Understand the trust boundaries enforced by `laravel-go-userstamps`, what the package validates, and what your application must enforce around untrusted input and authentication.

## Trust boundaries

`laravel-go-userstamps` maintains audit attribution (`created_by`, `updated_by`, `deleted_by`) from the authenticated context. The package enforces:

- **No global mutable state and unit-scoped context overrides:** context overrides (`WithResolver`, `ActingAs`, `AsGuest`, `WithoutUserstamping`, `WithoutUserstampingFor`) are bound to the active Laravel execution unit (via `laravel.Once`), and application-scoped resolvers live on per-application `*Service` instances registered via `laravel.Registrar.Services`. Overrides never leak across concurrent goroutines, synchronous `queue.DispatchSync` jobs, serialized background workers, or parallel test apps.
- **Strict guard respect:** by default, `ResolveUserID(ctx)` calls `go.laravel.com/auth.ID(ctx)`, which reads only the guard active on that request (`auth.Session`, `auth.Via`, or `auth.WithUser`).
- **Concurrency-safe writes and DB-truth precedence:** `SoftDelete` guards its write with `deleted_at IS NULL`, `Restore` guards with `deleted_at IS NOT NULL`, `ForceDelete` and `Deleting` read database truth first inside one transaction so stale struct copies cannot overwrite an earlier deleter, bulk hard deletes snapshot primary keys once inside one transaction and reject `.On(conn)` overrides (`ErrBuilderConnectionOverride`), and `Creating` stages all actor conversions before mutating any field.
- **Strict actor ID conversion:** empty strings (including defined string types) map to guest (`nil`), while unparseable, negative-to-unsigned, or overflowing user IDs return `userstamps.ErrInvalidUserID` instead of silently stamping `0`.
- **Fail-closed schema metadata and identifier validation:** `userstamps.ValidateColumnName` restricts every enabled column name and custom `DeletedAtColumn()` to ASCII `[A-Za-z_][A-Za-z0-9_]*` (1 to 64 bytes); malformed `DeletedAtColumn()` or missing enabled bulk stamp columns fail closed rather than silently falling back to hard deletes or unstamped writes.

## Application responsibilities

- **Exclude stamp fields from untrusted input binding and `db.Values` maps:** matching `wildside/userstamps`, `Creating` preserves pre-populated non-nil `CreatedBy` / `UpdatedBy`, and `SoftDelete` preserves pre-populated non-nil `DeletedBy`. Never unmarshal HTTP request payloads directly into a model struct or pass untrusted keys into `db.Values` maps for `model.Update` or `UpdateWithUserstamps`; decode into an explicit allowlisted DTO instead.
- **Wrap `OrWhere` clauses in `WhereGroup`:** when adding `OrWhere` conditions to `laraveluserstamps.Query[T]()` or `WithoutTrashed`, wrap the disjunction inside `WhereGroup(...)` so `deleted_at IS NULL` applies to every branch.
- **Do not tag stamp columns `db:",default"`:** omitting a `nil` pointer field on insert would let a non-null SQL column default fabricate an actor on guest creation.
- **Do not share one model struct pointer across concurrent writes:** distinct struct copies with the same primary key have independent `userstamps.Control` state, but concurrent mutations to the same `*T` require external synchronization.
- **Protect admin or system resolvers:** pass `ActingAs` or `WithResolver` only in trusted internal code paths (such as jobs or CLI commands), never from user-controlled request headers or query parameters.

## Threat model and reporting vulnerabilities

See the [threat model](../design/threat-model.md) for the full threat-to-control matrix. To report a security vulnerability privately, follow the [security policy](../SECURITY.md).
