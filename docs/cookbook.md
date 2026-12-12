# Cookbook

End-to-end recipes for common production patterns: stateless API routes, custom UUID columns, silent seeders, background jobs, and audited bulk deletes.

## Recipe 1: Stateless bearer-token API route with `auth.Via`

### Goal

Stamp `created_by` and `updated_by` automatically on an API endpoint authenticated by a custom bearer-token guard (`auth.Via`) without reading browser sessions.

### Setup

Register your `auth.Via` middleware on the API router. No extra userstamps middleware is required because `laraveluserstamps` reads `go.laravel.com/auth.ID(ctx)` directly from the request context.

### Complete code

```go
route.Middleware(auth.Via(func(r *web.Request) (*User, error) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return lookupTokenUser(r, token)
})).Post("/posts", func(r *web.Request) *web.Response {
	var input struct {
		Title string `json:"title"`
	}
	if err := r.DecodeJSON(&input); err != nil {
		return web.Fail(err)
	}

	post := Post{Title: input.Title}
	if err := model.Create(r, &post); err != nil {
		return web.Fail(err)
	}
	return web.JSON(post)
})
```

### How it works and pitfalls

`auth.Via` binds only the token guard onto `r`, so `auth.ID(r)` returns that guard's user ID even if the client sent an unrelated session cookie. Always bind request JSON into a dedicated input struct rather than directly into `Post` so callers cannot forge `CreatedBy` or `UpdatedBy` (see [Security](security.md)).

## Recipe 2: UUID user IDs with custom column names

### Goal

Use string UUID user identifiers stored in `author_uuid`, `editor_uuid`, and `deleter_uuid` columns.

### Setup

Validate your custom `ColumnConfig` once and reuse it in both the migration and the model's `UserstampsColumns()` method.

### Complete code

```go
var docColumns = userstamps.ColumnConfig{
	CreatedBy: "author_uuid",
	UpdatedBy: "editor_uuid",
	DeletedBy: "deleter_uuid",
}

// Migration
err := conn.Schema().Create(ctx, "documents", func(table *db.Blueprint) {
	table.ID()
	table.String("title")
	table.Timestamps()
	table.SoftDeletes()
	if err := laraveluserstamps.UserstampsUUIDWith(table, docColumns); err != nil {
		panic(err)
	}
	if err := laraveluserstamps.UserstampsUUIDSoftDeletesWith(table, docColumns); err != nil {
		panic(err)
	}
})

// Model
type Document struct {
	ID          int64
	Title       string
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	DeletedAt   *time.Time
	AuthorUUID  *string `db:"author_uuid"`
	EditorUUID  *string `db:"editor_uuid"`
	DeleterUUID *string `db:"deleter_uuid"`
	userstamps.Control
}

func (Document) UserstampsColumns() userstamps.ColumnConfig { return docColumns }
func (d *Document) Creating(ctx context.Context) error      { return laraveluserstamps.Creating(ctx, d) }
func (d *Document) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, d, v)
}
func (d *Document) Deleting(ctx context.Context) error { return laraveluserstamps.Deleting(ctx, d) }
```

### How it works and pitfalls

`*With` migration helpers validate column names before touching the Blueprint. If you also declare `belongs_to` relationships, match the `foreign_key` tag option to your custom column names (for example `model:"belongs_to,foreign_key=author_uuid"`).

## Recipe 3: Seed data without overwriting audit stamps

### Goal

Run a database seeder or backfill job without stamping the current operator's user ID, while preserving historical `created_by` values.

### Complete code

```go
func seedHistoricalPosts(ctx context.Context, rows []Post) error {
	silentCtx := laraveluserstamps.WithoutUserstamping(ctx)
	for i := range rows {
		if err := model.Create(silentCtx, &rows[i]); err != nil {
			return err
		}
	}
	return nil
}
```

### How it works and pitfalls

`WithoutUserstamping(ctx)` pauses stamping only for writes that receive `silentCtx`. Alternatively, if you leave userstamping enabled and populate `rows[i].CreatedBy` explicitly before `model.Create`, `Creating` preserves your explicit value and fills only `UpdatedBy` if it was left `nil`.

## Recipe 4: Background job acting as a system actor

### Goal

Attribute writes executed inside a queued job or scheduled command to a dedicated system or triggering user ID.

### Complete code

```go
type PublishScheduledPost struct {
	PostID   int64
	AuthorID int64
}

func (j PublishScheduledPost) Handle(ctx context.Context) error {
	post, err := laraveluserstamps.Query[Post]().Find(ctx, j.PostID)
	if err != nil {
		return err
	}
	actCtx := laraveluserstamps.ActingAs(ctx, j.AuthorID)
	return model.Update(actCtx, &post, db.Values{"status": "published"})
}
```

### How it works and pitfalls

Queued jobs have no HTTP session (`auth.ID(ctx) == ""`), so without `ActingAs` or `auth.WithUser`, `Updating` leaves `updated_by` unchanged. Using `ActingAs(ctx, j.AuthorID)` avoids an extra database query to load the full `User` struct when you only need to stamp the ID.

## Recipe 5: Framework-free core rules in a non-Laravel service

### Goal

Reuse the exact `wildside/userstamps` lifecycle rules inside a plain Go service or 32-bit worker binary without importing `go.laravel.com`.

### Complete code

```go
state := userstamps.NewStampState[int64](true)
author := int64(1)
editor := int64(2)

plan, err := state.ApplyCreating(func() (*int64, error) { return &author, nil })
if err != nil {
	return err
}
// plan.CreatedBy.Set == true, *plan.CreatedBy.Value == 1

_, err = state.ApplyUpdating(func() (*int64, error) { return &editor, nil })
if err != nil {
	return err
}
// *state.CreatedBy == 1, *state.UpdatedBy == 2
```

### How it works and pitfalls

The root `userstamps` package has zero `go.laravel.com` imports and builds cleanly on `GOARCH=386`.
