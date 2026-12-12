package laraveluserstamps_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-userstamps"
	"github.com/bowerbird-si/laravel-go-userstamps/laraveluserstamps"
)

func TestPerInstanceSameKeyIsolation(t *testing.T) {
	_, ctx := openTestSQLite(t)
	user1 := syntheticUser{ID: 1}
	user2 := syntheticUser{ID: 2}

	postA := softDeletesFoo{Bar: "initial"}
	if err := model.Create(auth.WithUser(ctx, &user1), &postA); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Load a second independent copy with the exact same primary key.
	postB, err := model.Find[softDeletesFoo](ctx, postA.ID)
	if err != nil {
		t.Fatalf("find: %v", err)
	}

	postA.StopUserstamping()
	if postA.IsUserstamping() {
		t.Fatal("postA should be stopped")
	}
	if !postB.IsUserstamping() {
		t.Fatal("postB must stay active when postA is stopped")
	}

	// Updating via stopped postA leaves updated_by at 1.
	if err := model.Update(auth.WithUser(ctx, &user2), &postA, db.Values{"bar": "from-a"}); err != nil {
		t.Fatalf("update A: %v", err)
	}
	if postA.UpdatedBy == nil || *postA.UpdatedBy != 1 {
		t.Fatalf("expected updated_by=1 after stopped postA update, got %v", postA.UpdatedBy)
	}

	// Updating via active postB stamps updated_by = 2.
	if err := model.Update(auth.WithUser(ctx, &user2), &postB, db.Values{"bar": "from-b"}); err != nil {
		t.Fatalf("update B: %v", err)
	}
	if postB.UpdatedBy == nil || *postB.UpdatedBy != 2 {
		t.Fatalf("expected updated_by=2 after active postB update, got %v", postB.UpdatedBy)
	}
}

func TestContextSuppressionAndGoroutineIsolation(t *testing.T) {
	_, ctx := openTestSQLite(t)
	actorCtx := laraveluserstamps.ActingAs(ctx, int64(1))
	stoppedCtx := laraveluserstamps.WithoutUserstamping(actorCtx)
	resumedCtx := laraveluserstamps.WithUserstamping(stoppedCtx)

	m1 := softDeletesFoo{Bar: "stopped"}
	if err := model.Create(stoppedCtx, &m1); err != nil {
		t.Fatalf("create stopped: %v", err)
	}
	if m1.CreatedBy != nil || m1.UpdatedBy != nil {
		t.Fatalf("expected nil stamps in WithoutUserstamping ctx, got created=%v updated=%v", m1.CreatedBy, m1.UpdatedBy)
	}

	m2 := softDeletesFoo{Bar: "resumed"}
	if err := model.Create(resumedCtx, &m2); err != nil {
		t.Fatalf("create resumed: %v", err)
	}
	if m2.CreatedBy == nil || *m2.CreatedBy != 1 {
		t.Fatalf("expected created_by=1 in WithUserstamping ctx, got %v", m2.CreatedBy)
	}

	// Type-specific suppression affects only softDeletesFoo, not standardFoo.
	typeStopped := laraveluserstamps.WithoutUserstampingFor[softDeletesFoo](actorCtx)
	m3 := softDeletesFoo{Bar: "type-stopped"}
	if err := model.Create(typeStopped, &m3); err != nil {
		t.Fatalf("create type-stopped: %v", err)
	}
	if m3.CreatedBy != nil {
		t.Fatalf("expected nil created_by for suppressed type, got %v", *m3.CreatedBy)
	}
	m4 := standardFoo{Bar: "other-type"}
	if err := model.Create(typeStopped, &m4); err != nil {
		t.Fatalf("create other type: %v", err)
	}
	if m4.CreatedBy == nil || *m4.CreatedBy != 1 {
		t.Fatalf("expected created_by=1 for unsuppressed type, got %v", m4.CreatedBy)
	}

	// Concurrent goroutine with its own context is unaffected by stoppedCtx.
	var wg sync.WaitGroup
	wg.Add(1)
	var m5 softDeletesFoo
	var goroutineErr error
	go func() {
		defer wg.Done()
		m5 = softDeletesFoo{Bar: "concurrent"}
		goroutineErr = model.Create(actorCtx, &m5)
	}()
	wg.Wait()
	if goroutineErr != nil {
		t.Fatalf("concurrent create: %v", goroutineErr)
	}
	if m5.CreatedBy == nil || *m5.CreatedBy != 1 {
		t.Fatalf("expected created_by=1 in sibling goroutine, got %v", m5.CreatedBy)
	}
}

func TestStaleSoftDeleteRestoreAndForceDeleteGuards(t *testing.T) {
	_, ctx := openTestSQLite(t)

	post := softDeletesFoo{Bar: "alpha"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &post); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Hold a stale copy before soft delete.
	stale := post

	deleted, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(2)), &post)
	if err != nil || !deleted {
		t.Fatalf("first SoftDelete = (%v, %v), want (true, nil)", deleted, err)
	}

	// Second SoftDelete from stale copy as user 3 must NOT overwrite deleted_by=2 or mutate stale.
	deleted2, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(3)), &stale)
	if err != nil || deleted2 {
		t.Fatalf("stale SoftDelete = (%v, %v), want (false, nil)", deleted2, err)
	}
	if stale.DeletedBy != nil || stale.DeletedAt != nil {
		t.Fatalf("stale struct must not be mutated on 0-row SoftDelete: deleted_by=%v deleted_at=%v", stale.DeletedBy, stale.DeletedAt)
	}

	fresh, err := laraveluserstamps.WithTrashed[softDeletesFoo]().Find(ctx, post.ID)
	if err != nil {
		t.Fatalf("find trashed: %v", err)
	}
	if fresh.DeletedBy == nil || *fresh.DeletedBy != 2 {
		t.Fatalf("DB deleted_by must remain 2, got %v", fresh.DeletedBy)
	}

	// Restore succeeds once; second Restore is a no-op and preserves updated_by.
	restored, err := laraveluserstamps.Restore(laraveluserstamps.ActingAs(ctx, int64(3)), &fresh)
	if err != nil || !restored {
		t.Fatalf("first Restore = (%v, %v), want (true, nil)", restored, err)
	}
	restored2, err := laraveluserstamps.Restore(laraveluserstamps.ActingAs(ctx, int64(1)), &fresh)
	if err != nil || restored2 {
		t.Fatalf("second Restore = (%v, %v), want (false, nil)", restored2, err)
	}
	if fresh.UpdatedBy == nil || *fresh.UpdatedBy != 3 {
		t.Fatalf("updated_by must remain 3 after no-op Restore, got %v", fresh.UpdatedBy)
	}

	// ForceDelete on missing row returns *db.NotFoundError without mutating m.
	ghost := softDeletesFoo{ID: 99999, Bar: "missing"}
	err = laraveluserstamps.ForceDelete(laraveluserstamps.ActingAs(ctx, int64(2)), &ghost)
	var notFound *db.NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("expected *db.NotFoundError, got %v", err)
	}
	if ghost.DeletedBy != nil {
		t.Fatalf("ghost.DeletedBy must remain nil on failed ForceDelete, got %v", *ghost.DeletedBy)
	}
}

func TestInvalidUserIDAndDisabledColumnBehavior(t *testing.T) {
	_, ctx := openTestSQLite(t)

	// Non-numeric string for *int64 must fail with ErrInvalidUserID, never stamp 0.
	badCtx := laraveluserstamps.ActingAs(ctx, "not-a-number")
	m := softDeletesFoo{Bar: "bad-id"}
	if err := model.Create(badCtx, &m); !errors.Is(err, userstamps.ErrInvalidUserID) {
		t.Fatalf("expected ErrInvalidUserID, got %v", err)
	}

	// Disabled columns return (nil, nil) from Creator/Editor/Destroyer (no creator_id fallback).
	n := nullColumnsFoo{Bar: "disabled"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &n); err != nil {
		t.Fatalf("create nullColumnsFoo: %v", err)
	}
	if u, err := laraveluserstamps.Creator[syntheticUser](ctx, &n); err != nil || u != nil {
		t.Fatalf("expected (nil, nil) for disabled created_by, got (%+v, %v)", u, err)
	}
	if u, err := laraveluserstamps.Editor[syntheticUser](ctx, &n); err != nil || u != nil {
		t.Fatalf("expected (nil, nil) for disabled updated_by, got (%+v, %v)", u, err)
	}
	if u, err := laraveluserstamps.Destroyer[syntheticUser](ctx, &n); err != nil || u != nil {
		t.Fatalf("expected (nil, nil) for disabled deleted_by, got (%+v, %v)", u, err)
	}

	// SoftDelete/Restore on standard model returns ErrSoftDeletesNotEnabled.
	std := standardFoo{Bar: "std"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &std); err != nil {
		t.Fatalf("create std: %v", err)
	}
	if _, err := laraveluserstamps.SoftDelete(ctx, &std); !errors.Is(err, userstamps.ErrSoftDeletesNotEnabled) {
		t.Fatalf("expected ErrSoftDeletesNotEnabled, got %v", err)
	}
	if _, err := laraveluserstamps.Restore(ctx, &std); !errors.Is(err, userstamps.ErrSoftDeletesNotEnabled) {
		t.Fatalf("expected ErrSoftDeletesNotEnabled, got %v", err)
	}
}

func TestResolverEvaluationCountInDB(t *testing.T) {
	_, ctx := openTestSQLite(t)

	calls := 0
	resCtx := laraveluserstamps.WithResolver(ctx, func(context.Context) (any, error) {
		calls++
		return int64(1), nil
	})

	// Explicit both on create => 0 calls.
	id2 := int64(2)
	id3 := int64(3)
	m := softDeletesFoo{Bar: "explicit", CreatedBy: &id2, UpdatedBy: &id3}
	if err := model.Create(resCtx, &m); err != nil {
		t.Fatalf("create explicit: %v", err)
	}
	if calls != 0 {
		t.Fatalf("expected 0 resolver calls for explicit stamps, got %d", calls)
	}

	// Unfilled create => 1 call (not 2).
	m2 := softDeletesFoo{Bar: "auto"}
	if err := model.Create(resCtx, &m2); err != nil {
		t.Fatalf("create auto: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 resolver call for create, got %d", calls)
	}

	// Update => 1 call (not 2).
	calls = 0
	if err := model.Update(resCtx, &m2, db.Values{"bar": "edited"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 resolver call for update, got %d", calls)
	}
}

func TestModelDeleteHookStampsBeforeDelete(t *testing.T) {
	_, ctx := openTestSQLite(t)
	m := softDeletesFoo{Bar: "direct-delete"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := model.Delete(laraveluserstamps.ActingAs(ctx, int64(2)), &m); err != nil {
		t.Fatalf("model.Delete: %v", err)
	}
	if got := readAuditRow(ctx, m.ID); got != int64(2) {
		t.Fatalf("AFTER DELETE trigger saw deleted_by=%v, want 2", got)
	}
}

func TestLaravelPackageAppIsolationAndHTTPRouteGuards(t *testing.T) {
	newApp := func(t *testing.T, opts ...laraveluserstamps.Option) (*laraveltest.Client, context.Context) {
		t.Helper()
		conn, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		setupConformanceTables(t, conn.Context(t.Context()), conn)

		client := laraveltest.New(t, laravel.Options{
			DB:      conn,
			Drivers: []db.Driver{sqlite.Driver},
			Packages: []laravel.Package{
				laraveluserstamps.New(opts...),
			},
			Routes: laravel.Routes{
				API: func(route *routing.Router, _ *config.Config) {
					route.Middleware(auth.Via(func(r *web.Request) (*syntheticUser, error) {
						if r.Header.Get("X-Test-Token") == "token-2" {
							return &syntheticUser{ID: 2, Name: "User Two"}, nil
						}
						return nil, nil
					})).Post("/posts", func(r *web.Request) *web.Response {
						post := softDeletesFoo{Bar: "via-api"}
						if err := model.Create(r, &post); err != nil {
							return web.Fail(err)
						}
						return web.JSON(map[string]any{
							"id":         post.ID,
							"created_by": post.CreatedBy,
							"updated_by": post.UpdatedBy,
						})
					})
				},
			},
		})
		return client, client.Context()
	}

	// App A uses default live auth.ID(ctx) (no custom app resolver).
	clientA, ctxA := newApp(t)
	// App B registers a custom app resolver returning user 3.
	_, ctxB := newApp(t, laraveluserstamps.WithAppResolver(func(context.Context) (any, error) {
		return int64(3), nil
	}))

	// Request on App A with X-Test-Token stamps user 2 via auth.Via -> auth.ID(ctx).
	res := clientA.WithHeader("X-Test-Token", "token-2").Post("/api/posts", nil).AssertOK()
	var payload struct {
		ID        int64  `json:"id"`
		CreatedBy *int64 `json:"created_by"`
		UpdatedBy *int64 `json:"updated_by"`
	}
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.CreatedBy == nil || *payload.CreatedBy != 2 || payload.UpdatedBy == nil || *payload.UpdatedBy != 2 {
		t.Fatalf("expected created_by=2 updated_by=2 from auth.Via, got %+v", payload)
	}

	// App B stamps user 3 via its isolated Package Service resolver, while App A remains unaffected.
	if svcB := laraveluserstamps.From(ctxB); svcB.Resolver() == nil {
		t.Fatal("expected App B service to carry custom resolver")
	}
	postB := softDeletesFoo{Bar: "app-b"}
	if err := model.Create(ctxB, &postB); err != nil {
		t.Fatalf("create in App B: %v", err)
	}
	if postB.CreatedBy == nil || *postB.CreatedBy != 3 {
		t.Fatalf("expected App B created_by=3, got %v", postB.CreatedBy)
	}

	// ClearResolver inside App B falls back to auth.ID(ctx) (guest -> nil).
	postBClear := softDeletesFoo{Bar: "app-b-clear"}
	if err := model.Create(laraveluserstamps.ClearResolver(ctxB), &postBClear); err != nil {
		t.Fatalf("create cleared in App B: %v", err)
	}
	if postBClear.CreatedBy != nil {
		t.Fatalf("expected nil created_by after ClearResolver, got %v", *postBClear.CreatedBy)
	}

	// App A without auth still stamps guest (nil), proving App B's resolver did not leak.
	postAGuest := softDeletesFoo{Bar: "app-a-guest"}
	if err := model.Create(ctxA, &postAGuest); err != nil {
		t.Fatalf("create in App A: %v", err)
	}
	if postAGuest.CreatedBy != nil {
		t.Fatalf("expected nil created_by in App A guest, got %v", *postAGuest.CreatedBy)
	}
}
