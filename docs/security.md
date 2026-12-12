# Security

Understand the trust boundaries enforced by `laravel-go-userstamps`, what the package validates, and what your application must enforce around untrusted input and authentication.

## Trust boundaries

`laravel-go-userstamps` maintains audit attribution (`created_by`, `updated_by`, `deleted_by`) from the authenticated context. The package enforces:

- **No global mutable state:** context overrides (`WithResolver`, `ActingAs`, `AsGuest`, `WithoutUserstamping`, `WithoutUserstampingFor`) live strictly in `context.Context`, and application-scoped resolvers live on per-application `*Service` instances registered via `laravel.Registrar.Services`. Suppression never leaks across concurrent goroutines, parallel test apps, or serialized queued jobs.
- **Strict guard respect:** by default, `ResolveUserID(ctx)` calls `go.laravel.com/auth.ID(ctx)`, which reads only the guard active on that request (`auth.Session`, `auth.Via`, or `auth.WithUser`).
- **Concurrency-safe soft deletes and restores:** `SoftDelete` guards its write with `deleted_at IS NULL`, `Restore` guards with `deleted_at IS NOT NULL`, `ForceDelete` runs pre-delete stamping and `DELETE` in one transaction, and in-memory struct fields update only when the database write succeeds and affects a row.
- **Strict actor ID conversion:** unparseable, negative-to-unsigned, or overflowing user IDs return `userstamps.ErrInvalidUserID` instead of silently stamping `0`.
- **SQL identifier validation:** `userstamps.ValidateColumnName` restricts every enabled column name to ASCII `[A-Za-z_][A-Za-z0-9_]*` (1 to 64 bytes) across `ColumnConfig`, Blueprint `*With` helpers, and every hook and query entrypoint.

## Application responsibilities

- **Exclude stamp fields from untrusted input binding:** matching `wildside/userstamps`, `Creating` preserves pre-populated non-nil `CreatedBy` / `UpdatedBy`, and `SoftDelete` / `ForceDelete` preserve pre-populated non-nil `DeletedBy`. Never unmarshal HTTP request JSON or form payloads directly into your model struct; decode into a dedicated request DTO and copy only allowed user-editable fields.
- **Do not tag stamp columns `db:",default"`:** omitting a `nil` pointer field on insert would let a non-null SQL column default fabricate an actor on guest creation.
- **Protect admin or system resolvers:** pass `ActingAs` or `WithResolver` only in trusted internal code paths (such as jobs or CLI commands), never from user-controlled request headers or query parameters.

## Threat model and reporting vulnerabilities

See the [threat model](../design/threat-model.md) for the full threat-to-control matrix. To report a security vulnerability privately, follow the [security policy](../SECURITY.md).
