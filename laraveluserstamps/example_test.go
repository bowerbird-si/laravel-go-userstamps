package laraveluserstamps_test

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"github.com/bowerbird-si/laravel-go-userstamps"
	"github.com/bowerbird-si/laravel-go-userstamps/laraveluserstamps"
)

type exampleUser struct {
	ID   int64
	Name string
}

func (exampleUser) TableName() string         { return "users" }
func (u exampleUser) AuthIdentifier() string  { return strconv.FormatInt(u.ID, 10) }
func (exampleUser) AuthPassword() string      { return "" }
func (exampleUser) AuthRememberToken() string { return "" }

type examplePost struct {
	ID        int64
	Title     string
	CreatedAt *time.Time
	UpdatedAt *time.Time
	DeletedAt *time.Time
	CreatedBy *int64
	UpdatedBy *int64
	DeletedBy *int64
	Creator   *exampleUser `model:"belongs_to,foreign_key=created_by"`
	Editor    *exampleUser `model:"belongs_to,foreign_key=updated_by"`
	Destroyer *exampleUser `model:"belongs_to,foreign_key=deleted_by"`
	userstamps.Control
}

func (examplePost) TableName() string { return "posts" }

func (p *examplePost) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, p)
}

func (p *examplePost) Updating(ctx context.Context, values db.Values) error {
	return laraveluserstamps.Updating(ctx, p, values)
}

func (p *examplePost) Deleting(ctx context.Context) error {
	return laraveluserstamps.Deleting(ctx, p)
}

func Example() {
	conn, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	ctx := conn.Context(context.Background())

	_ = conn.Schema().Create(ctx, "users", func(table *db.Blueprint) {
		table.ID()
		table.String("name")
	})
	_ = conn.Schema().Create(ctx, "posts", func(table *db.Blueprint) {
		table.ID()
		table.String("title")
		table.Timestamps()
		table.SoftDeletes()
		laraveluserstamps.Userstamps(table)
		laraveluserstamps.UserstampSoftDeletes(table)
	})

	author := exampleUser{Name: "User One"}
	editor := exampleUser{Name: "User Two"}
	_ = model.Create(ctx, &author)
	_ = model.Create(ctx, &editor)

	post := examplePost{Title: "Draft"}
	_ = model.Create(auth.WithUser(ctx, &author), &post)
	_ = model.Update(auth.WithUser(ctx, &editor), &post, db.Values{"title": "Published"})
	_, _ = laraveluserstamps.SoftDelete(auth.WithUser(ctx, &editor), &post)
	_, _ = laraveluserstamps.Restore(auth.WithUser(ctx, &author), &post)

	loaded, _ := laraveluserstamps.Query[examplePost]().
		With("creator", "editor").
		Find(ctx, post.ID)

	fmt.Printf("title=%s creator=%s editor=%s trashed=%v\n",
		loaded.Title, loaded.Creator.Name, loaded.Editor.Name, laraveluserstamps.Trashed(&loaded))
	// Output: title=Published creator=User One editor=User One trashed=false
}
