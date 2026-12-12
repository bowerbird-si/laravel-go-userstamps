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
| Suppression or actor override leaks into queued jobs (`DispatchSync` or workers) or across goroutines | All context-scoped overrides (`WithoutUserstamping`, `WithoutUserstampingFor`, `WithResolver`, `ActingAs`, `AsGuest`) are tagged with the active Laravel execution unit token (via `laravel.Once`) and ignored automatically once Laravel enters a fresh unit such as `queue.DispatchSync`; workers never receive context values in serialized payloads; per-instance `userstamps.Control` lives in an unexported struct field ignored by `db.Fields` and `encoding/json` |
| Outer custom resolver leaks across parallel apps | Application-wide custom resolvers registered via `laraveluserstamps.New(WithAppResolver(...))` live on the per-app `*Service` stored via `laravel.Registrar.Services`, never in package-level globals |
| Mixed-guard route stamps wrong user | Default resolution calls `go.laravel.com/auth.ID(ctx)`, which reads only the active guard bound to the request (`auth.Session`, `auth.Via`, or `auth.WithUser`), verified with a mixed session-cookie + `auth.Via` bearer-token test |
| Stale second `SoftDelete` / `ForceDelete` / `Deleting` overwrites earlier `deleted_by`, or failed SQL mutates in-memory fields | `SoftDelete` guards `UPDATE` with `deleted_at IS NULL`; `Restore` guards with `deleted_at IS NOT NULL`; `ForceDelete` and `Deleting` read database truth first inside one `db.Transaction` and re-read on conditional-update race; `Deleting` defers in-memory updates to `db.AfterCommit`; `Creating` stages both conversions before mutating either field |
| Bulk hard delete stamps surviving rows or splits across `.On(conn)` | `DeleteWithUserstamps` snapshots matching primary keys once inside `db.Transaction`, stamps and deletes those exact keys in chunks, and rejects `.On(conn)` builders before writing with `userstamps.ErrBuilderConnectionOverride` |
| Malformed `DeletedAtColumn()` silently turns soft delete into physical delete | `metaFor` validates `DeletedAtColumn()` with `ValidateColumnName` and verifies a matching `*time.Time` field, failing closed across all hooks, writes, and queries |
| Non-null SQL column defaults fabricate an actor on guest creation | `Creating` leaves unfilled stamp pointer fields as `nil`, and `go.laravel.com/model.Create` writes explicit SQL `NULL` for pointer fields without `db:",default"` |
| Invalid user ID silently coerces to `0` | Type conversion normalizes empty strings (including defined string types) to guest (`nil`) and rejects non-parseable, negative-to-unsigned, or out-of-range user IDs with `userstamps.ErrInvalidUserID` |
| SQL identifier injection via custom column names | `userstamps.ValidateColumnName` restricts every enabled column name and custom `DeletedAtColumn()` to ASCII `[A-Za-z_][A-Za-z0-9_]*` (1..=64 bytes), enforced by `NewColumns`, `ColumnConfig.Validate`, Blueprint `*With` helpers, and every hook/query entrypoint |
| Caller-supplied `created_by` / `deleted_by` in untrusted HTTP input or `db.Values` | Preserving explicit creation and deletion stamps is required by `wildside/userstamps` parity; applications MUST exclude stamp columns from untrusted request-binding structs and `db.Values` maps, and wrap `OrWhere` clauses in `WhereGroup` on `Query[T]()` (documented in `docs/security.md`) |

## Fuzzing note

This package does not parse untrusted binary formats, wire protocols, HTML, CSS, or arbitrary
unstructured input. Custom column names are validated by `userstamps.ValidateColumnName`
(covered by `FuzzValidateColumnName`), and string/numeric/UUID actor ID parsing is covered by
`laraveluserstamps/fuzz_test.go::FuzzConvertUserID`.

## Out of scope

- Compromised application code or database credentials with direct write access.
- Vulnerabilities in the host application's authentication provider, session storage, or custom
  `auth.Via` guard.
- Models that explicitly bind untrusted HTTP input directly into `CreatedBy`, `UpdatedBy`, or
  `DeletedBy` fields.
