# Migrating from PHP

Side-by-side mapping from `wildside/userstamps` 4.0.0 in PHP to `laravel-go-userstamps`, plus every deliberate difference recorded in `parity.toml`.

## API mapping

| PHP (`wildside/userstamps` 4.0.0) | Go (`laravel-go-userstamps`) |
| --- | --- |
| `use Wildside\Userstamps\Userstamps;` (or `Mattiverse\Userstamps\Traits\Userstamps`) | Embed `userstamps.Control` and delegate `Creating`, `Updating`, `Deleting` hooks to `laraveluserstamps` |
| `const CREATED_BY = 'alt_created_by';` | Implement `UserstampsColumns() userstamps.ColumnConfig` |
| `const UPDATED_BY = null;` | Set `UpdatedBy: ""` in `userstamps.ColumnConfig` |
| `$model->stopUserstamping()` / `startUserstamping()` / `isUserstamping()` | `m.StopUserstamping()` / `m.StartUserstamping()` / `m.IsUserstamping()` (or context `WithoutUserstamping(ctx)`) |
| `Model::usingSoftDeletes()` | `laraveluserstamps.UsingSoftDeletes(&m)` |
| `Userstamps::resolveUsing($fn)` | `laraveluserstamps.New(laraveluserstamps.WithAppResolver(fn))` or `laraveluserstamps.WithResolver(ctx, fn)` |
| `Userstamps::getUserId()` | `laraveluserstamps.ResolveUserID(ctx)` |
| `$model->creator` / `editor` / `destroyer` | Native `model:"belongs_to,foreign_key=..."` fields or `Creator[User](ctx, &m)` / `Editor[User]` / `Destroyer[User]` |
| `$model->delete()` (soft delete) | `laraveluserstamps.SoftDelete(ctx, &m)` |
| `$model->restore()` | `laraveluserstamps.Restore(ctx, &m)` |
| `$model->forceDelete()` | `laraveluserstamps.ForceDelete(ctx, &m)` |
| `Model::where(...)->updateWithUserstamps($vals)` | `laraveluserstamps.UpdateWithUserstamps(ctx, q, vals)` |
| `Model::where(...)->deleteWithUserstamps()` | `laraveluserstamps.DeleteWithUserstamps(ctx, q)` |
| `$table->userstamps()` / `userstampSoftDeletes()` | `laraveluserstamps.Userstamps(table)` / `UserstampSoftDeletes(table)` |
| `$table->dropUserstamps()` / `dropUserstampSoftDeletes()` | `laraveluserstamps.DropUserstamps(table)` / `DropUserstampSoftDeletes(table)` |
| `$table->userstampsUuid()` / `userstampsUuidSoftDeletes()` | `laraveluserstamps.UserstampsUUID(table)` / `UserstampsUUIDSoftDeletes(table)` |
| `$table->dropUserstampsUuid()` / `dropUserstampsUuidSoftDeletes()` | `laraveluserstamps.DropUserstampsUUID(table)` / `DropUserstampsUUIDSoftDeletes(table)` |

## Before and after

PHP:

```php
class Post extends Model
{
    use SoftDeletes, Userstamps;

    const CREATED_BY = 'author_id';
    const UPDATED_BY = 'editor_id';
    const DELETED_BY = 'deleter_id';
}

$post = Post::create(['title' => 'Draft']);
$post->update(['title' => 'Published']);
$post->delete();
$post->restore();
```

Go:

```go
type Post struct {
	ID        int64
	Title     string
	CreatedAt *time.Time
	UpdatedAt *time.Time
	DeletedAt *time.Time
	AuthorID  *int64 `db:"author_id"`
	EditorID  *int64 `db:"editor_id"`
	DeleterID *int64 `db:"deleter_id"`
	userstamps.Control
}

func (Post) UserstampsColumns() userstamps.ColumnConfig {
	return userstamps.ColumnConfig{
		CreatedBy: "author_id",
		UpdatedBy: "editor_id",
		DeletedBy: "deleter_id",
	}
}

func (p *Post) Creating(ctx context.Context) error              { return laraveluserstamps.Creating(ctx, p) }
func (p *Post) Updating(ctx context.Context, v db.Values) error { return laraveluserstamps.Updating(ctx, p, v) }
func (p *Post) Deleting(ctx context.Context) error              { return laraveluserstamps.Deleting(ctx, p) }

post := Post{Title: "Draft"}
_ = model.Create(ctx, &post)
_ = model.Update(ctx, &post, db.Values{"title": "Published"})
_, _ = laraveluserstamps.SoftDelete(ctx, &post)
_, _ = laraveluserstamps.Restore(ctx, &post)
```

## Deliberate differences from PHP

Four abilities in [`parity.toml`](../parity.toml) are deliberately marked `diverged`:

1. **Explicit updates on soft delete (`stamping.soft_delete_dirty_attributes`):** PHP's `Deleting::handle` calls `$model->save()`, which flushes unrelated dirty Eloquent attributes alongside `deleted_by`. Laravel for Go 0.3 models are plain structs without `$original` dirty tracking, so `SoftDelete` writes only `deleted_at`, `deleted_by`, and `updated_at` (guarded by `deleted_at IS NULL`). Persist other field edits explicitly with `model.Update` or `model.Save` before calling `SoftDelete`.
2. **Single resolver evaluation per write (`resolver.evaluation_count`):** PHP calls `Userstamps::getUserId()` once per unfilled column in `Creating` and twice in `Updating` (guard and assignment). Go evaluates the resolver at most once per write operation—and zero times on create when all enabled creation stamps are already set—preventing redundant work and inconsistent mid-operation values.
3. **Statically typed user model (`relations.user_class`):** PHP resolves the user model class dynamically from `config('auth.providers.users.model')`. Go relationships are statically typed on your user model struct (`*User` on `model:"belongs_to,foreign_key=..."` or generic `Creator[User](ctx, &post)`).
4. **No implicit `creator_id` fallback when a stamp column is disabled (`relations.null_column_fallback`):** When `CREATED_BY = null` in PHP, `$model->creator()` falls back to Eloquent's inferred `creator_id` foreign key. In Go, disabling a column (`CreatedBy: ""`) causes `Creator[User](ctx, &post)` to return `(nil, nil)`.

## Migration traps

- **Do not tag stamp columns `db:",default"`:** `go.laravel.com/model.Create` omits zero fields tagged `db:",default"`, which would allow a SQL column default to populate `created_by` on guest inserts instead of writing explicit `NULL`.
- **Use `laraveluserstamps.Query[T]()` for soft-deleting models:** `model.Query[T]()` in `go.laravel.com` v0.3.0 does not add `WHERE deleted_at IS NULL` automatically.
- **No global mutable resolver:** replace static `Userstamps::resolveUsing(...)` calls in PHP tests with `laraveluserstamps.WithResolver(ctx, ...)` or per-app `laraveluserstamps.New(WithAppResolver(...))` so parallel `t.Parallel()` tests remain isolated.
