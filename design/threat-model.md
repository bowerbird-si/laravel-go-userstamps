# Threat model

What `laravel-go-userstamps` protects, who can attack or misuse it, and which controls enforce
each boundary.

## Assets

- **Audit attribution columns (`created_by`, `updated_by`, `deleted_by`)**: records identifying
  which authenticated user created, last modified, or soft-deleted a database row.
- **Stamping enforcement state**: whether userstamping is active or paused for a given context,
  model type, or model struct instance.
- **SQL schema and query identifiers**: custom column names supplied to `ColumnConfig`,
  `ColumnConfigurer`, and Blueprint migration helpers.

## Attackers and failure modes

1. **Authenticated user attempting to forge or erase attribution** by submitting `created_by`,
   `updated_by`, or `deleted_by` in HTTP payloads, or by presenting an ambient session cookie on a
   stateless API route guarded by `auth.Via`.
2. **Concurrent or stale writers** holding a live model copy and issuing a second `SoftDelete`
   to overwrite an earlier deleter's `deleted_by`.
3. **Cross-context or cross-application leakage** across concurrent goroutines, parallel
   `laravel.App` instances, nested requests, or background queued jobs dispatched while stamping
   is paused.
4. **Malformed user IDs** returned by a custom resolver or authentication provider that fail type
   conversion (for example, a non-numeric string converted into an `*int64` column must error
   rather than silently stamping `0`).
5. **Untrusted or malformed column names** passed into `ColumnConfig` or Blueprint migration
   helpers.

## Threats and controls

| Threat | Control |
| --- | --- |
| Suppression leaks into queued jobs or across goroutines | All context-scoped overrides (`WithoutUserstamping`, `WithoutUserstampingFor`, `WithResolver`, `ActingAs`, `AsGuest`) live strictly in Go `context.Context` values, never in global mutable state or serialized job payloads; per-instance `userstamps.Control` lives in an unexported struct field ignored by `db.Fields` and `encoding/json` |
| Outer custom resolver leaks across parallel apps | Application-wide custom resolvers registered via `laraveluserstamps.New(WithAppResolver(...))` live on the per-app `*Service` stored via `laravel.Registrar.Services`, never in package-level globals |
| Mixed-guard route stamps wrong user | Default resolution calls `go.laravel.com/auth.ID(ctx)`, which reads only the active guard bound to the request (`auth.Session`, `auth.Via`, or `auth.WithUser`) |
| Stale second `SoftDelete` overwrites earlier `deleted_by`, or failed SQL mutates in-memory fields | `SoftDelete` guards `UPDATE` with `deleted_at IS NULL`, `Restore` guards with `deleted_at IS NOT NULL`, `ForceDelete` runs pre-delete stamping and `DELETE` inside one `db.Transaction`, and all three update in-memory struct fields only after the SQL write succeeds and affects a row |
| Non-null SQL column defaults fabricate an actor on guest creation | `Creating` leaves unfilled stamp pointer fields as `nil`, and `go.laravel.com/model.Create` writes explicit SQL `NULL` for pointer fields without `db:",default"` |
| Invalid user ID silently coerces to `0` | Type conversion rejects empty strings as guest (`nil`) and rejects non-parseable or out-of-range user IDs with `userstamps.ErrInvalidUserID` |
| SQL identifier injection via custom column names | `userstamps.ValidateColumnName` restricts every enabled column name to ASCII `[A-Za-z_][A-Za-z0-9_]*` (1..=64 bytes), enforced by `NewColumns`, `ColumnConfig.Validate`, Blueprint `*With` helpers, and every hook/query entrypoint |
| Caller-supplied `created_by` / `deleted_by` in untrusted HTTP input | Preserving explicit creation and deletion stamps is required by `wildside/userstamps` parity; applications MUST exclude stamp columns from untrusted request-binding structs (documented in `docs/security.md`) |

## Fuzzing note

This package does not parse untrusted binary formats, wire protocols, HTML, CSS, or arbitrary
unstructured input. All database values are bound as typed SQL parameters through
`go.laravel.com/db`, and custom column names are validated by `userstamps.ValidateColumnName`
(covered by unit tests and `FuzzValidateColumnName`).

## Out of scope

- Compromised application code or database credentials with direct write access.
- Vulnerabilities in the host application's authentication provider, session storage, or custom
  `auth.Via` guard.
- Models that explicitly bind untrusted HTTP input directly into `CreatedBy`, `UpdatedBy`, or
  `DeletedBy` fields.
