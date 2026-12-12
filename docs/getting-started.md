# Getting started

Install `laravel-go-userstamps`, add userstamps columns in a migration, wire the three model hooks, and stamp records automatically from `go.laravel.com/auth`.

## Prerequisites

- Go 1.27 or newer
- A Laravel for Go 0.3 application (`go.laravel.com v0.3.0`)

## Installation

```shellscript
go get github.com/bowerbird-si/laravel-go-userstamps
```

Import the root package for `userstamps.Control` and `userstamps.ColumnConfig`, and the `laraveluserstamps` subpackage for Laravel for Go hooks, soft deletes, bulk queries, relationships, and Blueprint helpers:

```go
import (
	"github.com/bowerbird-si/laravel-go-userstamps"
	"github.com/bowerbird-si/laravel-go-userstamps/laraveluserstamps"
)
```

## 1. Add userstamps columns in a migration

Call `laraveluserstamps.Userstamps(table)` to add nullable `created_by` and `updated_by` foreign-ID columns, and `laraveluserstamps.UserstampSoftDeletes(table)` when the table also uses soft deletes:

```go
err := conn.Schema().Create(ctx, "posts", func(table *db.Blueprint) {
	table.ID()
	table.String("title")
	table.Timestamps()
	table.SoftDeletes()
	laraveluserstamps.Userstamps(table)
	laraveluserstamps.UserstampSoftDeletes(table)
})
```

## 2. Wire your model hooks

Embed `userstamps.Control` (zero value has stamping enabled, ignored by `db.Fields` and `encoding/json`) and forward `Creating`, `Updating`, and `Deleting` to `laraveluserstamps`:

```go
type Post struct {
	ID        int64
	Title     string
	CreatedAt *time.Time
	UpdatedAt *time.Time
	DeletedAt *time.Time
	CreatedBy *int64
	UpdatedBy *int64
	DeletedBy *int64
	Creator   *User `model:"belongs_to,foreign_key=created_by"`
	Editor    *User `model:"belongs_to,foreign_key=updated_by"`
	Destroyer *User `model:"belongs_to,foreign_key=deleted_by"`
	userstamps.Control
}

func (p *Post) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, p)
}

func (p *Post) Updating(ctx context.Context, values db.Values) error {
	return laraveluserstamps.Updating(ctx, p, values)
}

func (p *Post) Deleting(ctx context.Context) error {
	return laraveluserstamps.Deleting(ctx, p)
}
```

## 3. Stamp records automatically

By default, `laraveluserstamps` reads the authenticated user ID from `go.laravel.com/auth.ID(ctx)`. Inside HTTP routes using `auth.Session` or `auth.Via`, pass the request context directly; in jobs, commands, or tests, attach a user with `auth.WithUser(ctx, &user)`:

```go
post := Post{Title: "Draft"}
if err := model.Create(auth.WithUser(ctx, &author), &post); err != nil {
	return err
}
// post.CreatedBy == author.ID, post.UpdatedBy == author.ID

if err := model.Update(auth.WithUser(ctx, &editor), &post, db.Values{"title": "Published"}); err != nil {
	return err
}
// post.CreatedBy == author.ID, post.UpdatedBy == editor.ID

if _, err := laraveluserstamps.SoftDelete(auth.WithUser(ctx, &editor), &post); err != nil {
	return err
}
// post.DeletedBy == editor.ID, post.UpdatedBy == editor.ID

if _, err := laraveluserstamps.Restore(auth.WithUser(ctx, &author), &post); err != nil {
	return err
}
// post.DeletedBy == nil, post.UpdatedBy == author.ID

loaded, err := laraveluserstamps.Query[Post]().
	With("creator", "editor").
	Find(ctx, post.ID)
```

A runnable version of this example lives in [`laraveluserstamps/example_test.go`](../laraveluserstamps/example_test.go).

## Optional: register the Laravel package

When you need an application-wide custom user ID resolver or custom default column names across your app, install `laraveluserstamps.New(...)` in `laravel.Options.Packages`:

```go
laravel.Options{
	Packages: []laravel.Package{
		laraveluserstamps.New(
			laraveluserstamps.WithAppResolver(func(ctx context.Context) (any, error) {
				return currentActorID(ctx), nil
			}),
		),
	},
}
```

## Next

- [Models and migrations](models-and-migrations.md) for custom columns, UUIDs, soft deletes, and relationships.
- [Resolvers and stamping control](resolvers-and-control.md) for pausing stamping and bulk query helpers.
- [Migrating from PHP](migrating-from-php.md) for PHP-to-Go mappings and deliberate differences.
