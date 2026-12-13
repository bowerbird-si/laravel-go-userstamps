package laraveluserstamps_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-userstamps"
	"github.com/bowerbird-si/laravel-go-userstamps/laraveluserstamps"
)

func TestForceDeleteAndDeletingPreserveDBTruthOverStaleModel(t *testing.T) {
	_, ctx := openTestSQLite(t)

	// 1. User 1 creates, user 2 soft-deletes.
	post := softDeletesFoo{Bar: "alpha"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &post); err != nil {
		t.Fatalf("create: %v", err)
	}
	if ok, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(2)), &post); err != nil || !ok {
		t.Fatalf("first soft delete: (%v, %v)", ok, err)
	}

	// Capture stale copy holding deleted_by = 2.
	stale := post

	// 2. Another request restores and soft-deletes as user 3.
	fresh, err := laraveluserstamps.WithTrashed[softDeletesFoo]().Find(ctx, post.ID)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if ok, err := laraveluserstamps.Restore(laraveluserstamps.ActingAs(ctx, int64(1)), &fresh); err != nil || !ok {
		t.Fatalf("restore: (%v, %v)", ok, err)
	}
	if ok, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(3)), &fresh); err != nil || !ok {
		t.Fatalf("second soft delete: (%v, %v)", ok, err)
	}

	// 3. ForceDelete using the stale copy (holding deleted_by=2) MUST preserve DB truth (deleted_by=3).
	if err := laraveluserstamps.ForceDelete(laraveluserstamps.ActingAs(ctx, int64(1)), &stale); err != nil {
		t.Fatalf("ForceDelete stale: %v", err)
	}
	if got := readAuditRow(ctx, post.ID); got != int64(3) {
		t.Fatalf("AFTER DELETE trigger saw deleted_by=%v, want DB truth 3", got)
	}
	if stale.DeletedBy == nil || *stale.DeletedBy != 3 {
		t.Fatalf("stale.DeletedBy after ForceDelete = %v, want 3", stale.DeletedBy)
	}

	// 4. Same check via model.Delete (DeletingHook).
	post2 := softDeletesFoo{Bar: "beta"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &post2); err != nil {
		t.Fatalf("create post2: %v", err)
	}
	if ok, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(2)), &post2); err != nil || !ok {
		t.Fatalf("soft delete post2: (%v, %v)", ok, err)
	}
	stale2 := post2
	fresh2, err := laraveluserstamps.WithTrashed[softDeletesFoo]().Find(ctx, post2.ID)
	if err != nil {
		t.Fatalf("find post2: %v", err)
	}
	_, _ = laraveluserstamps.Restore(laraveluserstamps.ActingAs(ctx, int64(1)), &fresh2)
	_, _ = laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(3)), &fresh2)

	if err := model.Delete(laraveluserstamps.ActingAs(ctx, int64(1)), &stale2); err != nil {
		t.Fatalf("model.Delete stale2: %v", err)
	}
	if got := readAuditRow(ctx, post2.ID); got != int64(3) {
		t.Fatalf("AFTER DELETE trigger on model.Delete saw deleted_by=%v, want DB truth 3", got)
	}
	if stale2.DeletedBy == nil || *stale2.DeletedBy != 3 {
		t.Fatalf("stale2.DeletedBy after model.Delete = %v, want 3", stale2.DeletedBy)
	}
}

func TestDeletingRollbackLeavesInMemoryDeletedByUnchanged(t *testing.T) {
	conn, ctx := openTestSQLite(t)

	post := softDeletesFoo{Bar: "protected"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &post); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Install BEFORE DELETE trigger that aborts delete for bar='protected'.
	if _, err := conn.Unprepared(ctx,
		"CREATE TRIGGER block_protected_delete BEFORE DELETE ON foos "+
			"WHEN OLD.bar = 'protected' BEGIN SELECT RAISE(ABORT, 'delete blocked'); END"); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	err := model.Delete(laraveluserstamps.ActingAs(ctx, int64(2)), &post)
	if err == nil {
		t.Fatal("expected trigger abort error from model.Delete")
	}
	if post.DeletedBy != nil {
		t.Fatalf("failed model.Delete must not leave DeletedBy mutated in memory, got %d", *post.DeletedBy)
	}

	// Unblock and retry as user 3: must stamp 3, not stale failed actor 2.
	if _, err := conn.Unprepared(ctx, "DROP TRIGGER block_protected_delete"); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}
	if err := model.Delete(laraveluserstamps.ActingAs(ctx, int64(3)), &post); err != nil {
		t.Fatalf("retry model.Delete: %v", err)
	}
	if got := readAuditRow(ctx, post.ID); got != int64(3) {
		t.Fatalf("retry trigger saw deleted_by=%v, want 3", got)
	}
}

func TestDeleteHelpersWaitForOutermostCommit(t *testing.T) {
	for _, operation := range []struct {
		name   string
		remove func(context.Context, *softDeletesFoo) error
	}{
		{"soft delete", func(ctx context.Context, post *softDeletesFoo) error {
			deleted, err := laraveluserstamps.SoftDelete(ctx, post)
			if err == nil && !deleted {
				return errors.New("soft delete did not update a row")
			}
			return err
		}},
		{"force delete", laraveluserstamps.ForceDelete[softDeletesFoo]},
	} {
		t.Run(operation.name, func(t *testing.T) {
			_, ctx := openTestSQLite(t)
			post := softDeletesFoo{Bar: "outer transaction"}
			if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &post); err != nil {
				t.Fatalf("create: %v", err)
			}
			originalUpdatedAt := post.UpdatedAt
			assertUnchanged := func() {
				t.Helper()
				if post.DeletedAt != nil || post.DeletedBy != nil || post.UpdatedAt != originalUpdatedAt {
					t.Fatalf("delete mutated the model before commit: %+v", post)
				}
			}

			rollback := errors.New("roll back caller transaction")
			err := db.Transaction(laraveluserstamps.ActingAs(ctx, int64(2)), func(txCtx context.Context) error {
				if err := operation.remove(txCtx, &post); err != nil {
					return err
				}
				assertUnchanged()
				return rollback
			})
			if !errors.Is(err, rollback) {
				t.Fatalf("expected caller rollback, got %v", err)
			}
			assertUnchanged()
			if snap := snapshotFooDB(t, ctx, post.ID); snap == nil || snap["trashed"] != false || snap["deleted_by"] != nil {
				t.Fatalf("rollback did not restore the row: %v", snap)
			}

			err = db.Transaction(laraveluserstamps.ActingAs(ctx, int64(3)), func(txCtx context.Context) error {
				if err := operation.remove(txCtx, &post); err != nil {
					return err
				}
				assertUnchanged()
				return nil
			})
			if err != nil {
				t.Fatalf("commit delete: %v", err)
			}
			if post.DeletedBy == nil || *post.DeletedBy != 3 {
				t.Fatalf("committed delete should stamp actor 3: %+v", post)
			}
			if operation.name == "soft delete" && (post.DeletedAt == nil || post.UpdatedAt == originalUpdatedAt) {
				t.Fatalf("committed soft delete should update timestamps: %+v", post)
			}
		})
	}
}

type mixedWidthModel struct {
	ID        int64
	Bar       string
	CreatedBy *int64
	UpdatedBy *int8
	userstamps.Control
}

func (mixedWidthModel) TableName() string { return "foos" }
func (m *mixedWidthModel) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, m)
}
func (m *mixedWidthModel) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}

func TestCreatingStagesBothConversionsBeforeMutating(t *testing.T) {
	_, ctx := openTestSQLite(t)

	m := mixedWidthModel{Bar: "overflow"}
	// 128 fits in *int64 (CreatedBy) but overflows *int8 (UpdatedBy).
	err := model.Create(laraveluserstamps.ActingAs(ctx, int64(128)), &m)
	if !errors.Is(err, userstamps.ErrInvalidUserID) {
		t.Fatalf("expected ErrInvalidUserID, got %v", err)
	}
	if m.CreatedBy != nil || m.UpdatedBy != nil {
		t.Fatalf("failed Creating must leave both fields nil, got created=%v updated=%v", m.CreatedBy, m.UpdatedBy)
	}

	// Retry same struct as actor 7 -> both columns must become 7.
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(7)), &m); err != nil {
		t.Fatalf("retry create as 7: %v", err)
	}
	if m.CreatedBy == nil || *m.CreatedBy != 7 || m.UpdatedBy == nil || *m.UpdatedBy != 7 {
		t.Fatalf("expected created_by=7 updated_by=7, got created=%v updated=%v", m.CreatedBy, m.UpdatedBy)
	}
}

func TestBulkHardDeleteStableKeySetAndConnectionOverride(t *testing.T) {
	conn, ctx := openTestSQLite(t)

	m1 := standardFoo{Bar: "target"}
	m2 := standardFoo{Bar: "keep"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m1); err != nil {
		t.Fatalf("create m1: %v", err)
	}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m2); err != nil {
		t.Fatalf("create m2: %v", err)
	}

	// 1. Builder filtering on deleted_by IS NULL must stamp AND delete matching rows (not leave live stamped rows).
	q := laraveluserstamps.Query[standardFoo]().Where("bar", "=", "target").WhereNull("deleted_by")
	affected, err := laraveluserstamps.DeleteWithUserstamps(laraveluserstamps.ActingAs(ctx, int64(2)), q)
	if err != nil {
		t.Fatalf("DeleteWithUserstamps with WhereNull(deleted_by): %v", err)
	}
	if affected != 1 {
		t.Fatalf("affected = %d, want 1", affected)
	}
	if got := readAuditRow(ctx, m1.ID); got != int64(2) {
		t.Fatalf("AFTER DELETE trigger saw deleted_by=%v, want 2", got)
	}
	if snap := snapshotFooDB(t, ctx, m1.ID); snap != nil {
		t.Fatalf("m1 should be deleted, still exists: %v", snap)
	}

	// 2. Trigger failure during bulk hard delete rolls back deleted_by completely.
	if _, err := conn.Unprepared(ctx,
		"CREATE TRIGGER block_keep_delete BEFORE DELETE ON foos "+
			"WHEN OLD.bar = 'keep' BEGIN SELECT RAISE(ABORT, 'blocked'); END"); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	_, err = laraveluserstamps.DeleteWithUserstamps(
		laraveluserstamps.ActingAs(ctx, int64(3)),
		laraveluserstamps.Query[standardFoo]().Where("bar", "=", "keep"),
	)
	if err == nil {
		t.Fatal("expected error from trigger abort")
	}
	if snap := snapshotFooDB(t, ctx, m2.ID); snap == nil || snap["deleted_by"] != nil {
		t.Fatalf("rolled back bulk hard delete must leave deleted_by nil, got %v", snap)
	}

	// 3. Builder with .On(otherConn) fails closed with ErrBuilderConnectionOverride before writing.
	conn2, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open conn2: %v", err)
	}
	t.Cleanup(func() { _ = conn2.Close() })
	setupConformanceTables(t, conn2.Context(t.Context()), conn2)

	_, err = laraveluserstamps.DeleteWithUserstamps(
		laraveluserstamps.ActingAs(ctx, int64(2)),
		laraveluserstamps.Query[standardFoo]().On(conn2).Where("bar", "=", "keep"),
	)
	if !errors.Is(err, userstamps.ErrBuilderConnectionOverride) {
		t.Fatalf("expected ErrBuilderConnectionOverride, got %v", err)
	}
}

func TestBulkHardDeleteRollsBackWhenTriggersSkipRows(t *testing.T) {
	for _, event := range []string{"UPDATE", "DELETE"} {
		t.Run(event, func(t *testing.T) {
			conn, ctx := openTestSQLite(t)
			// The skipped row follows one complete chunk and shares its chunk
			// with another row that the trigger allows through.
			const rowCount = 502
			if _, err := conn.Unprepared(ctx, `
				WITH RECURSIVE ids(id) AS (
					SELECT 1 UNION ALL SELECT id + 1 FROM ids WHERE id < 502
				)
				INSERT INTO foos (id, bar) SELECT id, 'test' FROM ids
			`); err != nil {
				t.Fatalf("insert rows: %v", err)
			}
			if _, err := conn.Unprepared(ctx,
				"CREATE TRIGGER skip_last_row BEFORE "+event+" ON foos "+
					"WHEN OLD.id = 502 BEGIN SELECT RAISE(IGNORE); END"); err != nil {
				t.Fatalf("create trigger: %v", err)
			}

			affected, err := laraveluserstamps.DeleteWithUserstamps(
				laraveluserstamps.ActingAs(ctx, int64(2)),
				laraveluserstamps.Query[standardFoo]().OrderBy("id"),
			)
			if err == nil || affected != 0 {
				t.Fatalf("delete with skipped %s should return (0, error), got (%d, %v)", event, affected, err)
			}
			count, err := db.Table("foos").WhereNull("deleted_by").Count(ctx)
			if err != nil || count != rowCount {
				t.Fatalf("expected %d unstamped rows after rollback, got (%d, %v)", rowCount, count, err)
			}
			auditCount, err := db.Table("delete_audit").Count(ctx)
			if err != nil || auditCount != 0 {
				t.Fatalf("expected no audit entries after rollback, got (%d, %v)", auditCount, err)
			}
		})
	}
}

func TestBulkHardDeleteCountsDistinctRowsMatchedByJoin(t *testing.T) {
	conn, ctx := openTestSQLite(t)
	post := standardFoo{Bar: "joined row"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &post); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := conn.Unprepared(ctx, "CREATE TEMP TABLE matches (label TEXT)"); err != nil {
		t.Fatalf("create matches: %v", err)
	}
	if _, err := conn.Unprepared(ctx, "INSERT INTO matches (label) VALUES ('first'), ('second')"); err != nil {
		t.Fatalf("insert matches: %v", err)
	}
	affected, err := laraveluserstamps.DeleteWithUserstamps(
		laraveluserstamps.ActingAs(ctx, int64(2)),
		laraveluserstamps.Query[standardFoo]().CrossJoin("matches"),
	)
	if err != nil || affected != 1 {
		t.Fatalf("delete with duplicate joined keys: (%d, %v), want (1, nil)", affected, err)
	}
}

type missingStampFieldsFoo struct {
	ID  int64
	Bar string
	userstamps.Control
}

func (missingStampFieldsFoo) TableName() string { return "foos" }

func TestBulkWritesRejectMissingEnabledColumnsAndAllowDisabled(t *testing.T) {
	_, ctx := openTestSQLite(t)

	m := standardFoo{Bar: "row"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Enabled default columns missing from struct must fail with ErrMissingColumn.
	if _, err := laraveluserstamps.UpdateWithUserstamps(
		laraveluserstamps.ActingAs(ctx, int64(2)),
		laraveluserstamps.Query[missingStampFieldsFoo]().Where("id", "=", m.ID),
		db.Values{"bar": "edited"},
	); !errors.Is(err, userstamps.ErrMissingColumn) {
		t.Fatalf("UpdateWithUserstamps missing column: expected ErrMissingColumn, got %v", err)
	}

	if _, err := laraveluserstamps.DeleteWithUserstamps(
		laraveluserstamps.ActingAs(ctx, int64(2)),
		laraveluserstamps.Query[missingStampFieldsFoo]().Where("id", "=", m.ID),
	); !errors.Is(err, userstamps.ErrMissingColumn) {
		t.Fatalf("DeleteWithUserstamps missing column: expected ErrMissingColumn, got %v", err)
	}

	// Explicitly disabled columns (nullColumnsFoo) succeed without stamping.
	affected, err := laraveluserstamps.UpdateWithUserstamps(
		laraveluserstamps.ActingAs(ctx, int64(2)),
		laraveluserstamps.Query[nullColumnsFoo]().Where("id", "=", m.ID),
		db.Values{"bar": "disabled-update"},
	)
	if err != nil || affected != 1 {
		t.Fatalf("UpdateWithUserstamps disabled column: (%d, %v)", affected, err)
	}
	if snap := snapshotFooDB(t, ctx, m.ID); snap["updated_by"] != int64(1) {
		t.Fatalf("disabled UpdateWithUserstamps must preserve updated_by=1, got %v", snap["updated_by"])
	}

	affected, err = laraveluserstamps.DeleteWithUserstamps(
		laraveluserstamps.ActingAs(ctx, int64(2)),
		laraveluserstamps.Query[nullColumnsFoo]().Where("id", "=", m.ID),
	)
	if err != nil || affected != 1 {
		t.Fatalf("DeleteWithUserstamps disabled column: (%d, %v)", affected, err)
	}
	if snap := snapshotFooDB(t, ctx, m.ID); snap == nil || snap["trashed"] != true || snap["deleted_by"] != nil {
		t.Fatalf("disabled DeleteWithUserstamps should soft-delete with nil deleted_by, got %v", snap)
	}
}

type typoDeletedAtFoo struct {
	ID        int64
	Bar       string
	DeletedAt *time.Time
	CreatedBy *int64
	UpdatedBy *int64
	DeletedBy *int64
	userstamps.Control
}

func (typoDeletedAtFoo) TableName() string       { return "foos" }
func (typoDeletedAtFoo) DeletedAtColumn() string { return "deleted_at_typo" }

type badIdentDeletedAtFoo struct {
	ID        int64
	Bar       string
	DeletedAt *time.Time
	userstamps.Control
}

func (badIdentDeletedAtFoo) TableName() string       { return "foos" }
func (badIdentDeletedAtFoo) DeletedAtColumn() string { return "deleted_at; DROP TABLE foos" }

func TestMalformedDeletedAtColumnFailsClosed(t *testing.T) {
	_, ctx := openTestSQLite(t)

	m := typoDeletedAtFoo{ID: 1, Bar: "x"}
	if _, err := laraveluserstamps.SoftDelete(ctx, &m); !errors.Is(err, userstamps.ErrMissingColumn) {
		t.Fatalf("SoftDelete typo DeletedAtColumn: expected ErrMissingColumn, got %v", err)
	}
	if _, err := laraveluserstamps.DeleteWithUserstamps(ctx, model.Query[typoDeletedAtFoo]()); !errors.Is(err, userstamps.ErrMissingColumn) {
		t.Fatalf("DeleteWithUserstamps typo DeletedAtColumn: expected ErrMissingColumn, got %v", err)
	}

	bad := badIdentDeletedAtFoo{ID: 1, Bar: "x"}
	if _, err := laraveluserstamps.SoftDelete(ctx, &bad); !errors.Is(err, userstamps.ErrInvalidColumnName) {
		t.Fatalf("SoftDelete bad ident DeletedAtColumn: expected ErrInvalidColumnName, got %v", err)
	}

	assertPanics := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s: expected panic on malformed DeletedAtColumn", name)
			}
		}()
		fn()
	}
	assertPanics("Query[typoDeletedAtFoo]", func() { _ = laraveluserstamps.Query[typoDeletedAtFoo]() })
	assertPanics("Query[badIdentDeletedAtFoo]", func() { _ = laraveluserstamps.Query[badIdentDeletedAtFoo]() })
}

type disabledTypoDeletedAtFoo struct{ typoDeletedAtFoo }

func (disabledTypoDeletedAtFoo) UsingSoftDeletes() bool { return false }

type disabledWrongTypeDeletedAtFoo struct {
	typoDeletedAtFoo
	ArchivedAt time.Time
}

func (disabledWrongTypeDeletedAtFoo) UsingSoftDeletes() bool  { return false }
func (disabledWrongTypeDeletedAtFoo) DeletedAtColumn() string { return "archived_at" }

type disabledValidDeletedAtFoo struct{ typoDeletedAtFoo }

func (disabledValidDeletedAtFoo) UsingSoftDeletes() bool  { return false }
func (disabledValidDeletedAtFoo) DeletedAtColumn() string { return "deleted_at" }

func TestDisabledSoftDeletesStillValidatesExplicitDeletedAtColumn(t *testing.T) {
	_, ctx := openTestSQLite(t)
	if _, err := laraveluserstamps.DeleteWithUserstamps(ctx, model.Query[disabledTypoDeletedAtFoo]()); !errors.Is(err, userstamps.ErrMissingColumn) {
		t.Fatalf("missing explicit column: expected ErrMissingColumn, got %v", err)
	}
	if _, err := laraveluserstamps.DeleteWithUserstamps(ctx, model.Query[disabledWrongTypeDeletedAtFoo]()); !errors.Is(err, userstamps.ErrMissingColumn) {
		t.Fatalf("wrong explicit column type: expected ErrMissingColumn, got %v", err)
	}
	if _, err := laraveluserstamps.SoftDelete(ctx, &disabledValidDeletedAtFoo{}); !errors.Is(err, userstamps.ErrSoftDeletesNotEnabled) {
		t.Fatalf("valid disabled soft deletes: expected ErrSoftDeletesNotEnabled, got %v", err)
	}
}

type syncAuditJob struct {
	Bar string
}

func (j syncAuditJob) Handle(ctx context.Context) error {
	m := softDeletesFoo{Bar: j.Bar}
	return model.Create(ctx, &m)
}

type syncExplicitActorJob struct {
	Bar     string
	ActorID int64
}

func (j syncExplicitActorJob) Handle(ctx context.Context) error {
	m := softDeletesFoo{Bar: j.Bar}
	return model.Create(laraveluserstamps.ActingAs(ctx, j.ActorID), &m)
}

func TestDispatchSyncJobDoesNotInheritActorOrSuppression(t *testing.T) {
	conn, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	setupConformanceTables(t, conn.Context(t.Context()), conn)

	client := laraveltest.New(t, laravel.Options{
		DB:      conn,
		Drivers: []db.Driver{sqlite.Driver},
		Jobs:    []any{syncAuditJob{}, syncExplicitActorJob{}},
		Packages: []laravel.Package{
			laraveluserstamps.New(),
		},
	})

	// Caller context has ActingAs(1) AND WithoutUserstamping: neither may leak into DispatchSync!
	outerCtx := laraveluserstamps.WithoutUserstamping(laraveluserstamps.ActingAs(client.Context(), int64(1)))

	// 1. Job without its own actor must NOT inherit ActingAs(1) -> created_by must be NULL.
	if err := queue.DispatchSync(outerCtx, syncAuditJob{Bar: "sync-guest"}); err != nil {
		t.Fatalf("DispatchSync guest job: %v", err)
	}
	row1, err := laraveluserstamps.Query[softDeletesFoo]().Where("bar", "=", "sync-guest").First(client.Context())
	if err != nil {
		t.Fatalf("find sync-guest: %v", err)
	}
	if row1.CreatedBy != nil || row1.UpdatedBy != nil {
		t.Fatalf("DispatchSync job inherited outer ActingAs: created_by=%v updated_by=%v", row1.CreatedBy, row1.UpdatedBy)
	}

	// 2. Job with its own explicit ActingAs(3) must NOT inherit outer WithoutUserstamping -> created_by must be 3.
	if err := queue.DispatchSync(outerCtx, syncExplicitActorJob{Bar: "sync-actor", ActorID: 3}); err != nil {
		t.Fatalf("DispatchSync actor job: %v", err)
	}
	row2, err := laraveluserstamps.Query[softDeletesFoo]().Where("bar", "=", "sync-actor").First(client.Context())
	if err != nil {
		t.Fatalf("find sync-actor: %v", err)
	}
	if row2.CreatedBy == nil || *row2.CreatedBy != 3 {
		t.Fatalf("DispatchSync job inherited outer WithoutUserstamping: created_by=%v, want 3", row2.CreatedBy)
	}
}

func TestQueryWhereGroupExcludesTrashedRows(t *testing.T) {
	_, ctx := openTestSQLite(t)

	live := softDeletesFoo{Bar: "draft"}
	trashed := softDeletesFoo{Bar: "review"}
	_ = model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &live)
	_ = model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &trashed)
	_, _ = laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(2)), &trashed)

	grouped := laraveluserstamps.Query[softDeletesFoo]().WhereGroup(func(q *model.Builder[softDeletesFoo]) *model.Builder[softDeletesFoo] {
		return q.Where("bar", "=", "draft").OrWhere("bar", "=", "review")
	})

	rows, err := grouped.Get(ctx)
	if err != nil {
		t.Fatalf("grouped Get: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != live.ID {
		t.Fatalf("grouped query returned %+v, want only live row %d", rows, live.ID)
	}

	// Bulk soft-delete on grouped query must NOT overwrite trashed row's deleted_by=2.
	affected, err := laraveluserstamps.DeleteWithUserstamps(laraveluserstamps.ActingAs(ctx, int64(3)), grouped)
	if err != nil || affected != 1 {
		t.Fatalf("grouped DeleteWithUserstamps = (%d, %v), want (1, nil)", affected, err)
	}
	if snap := snapshotFooDB(t, ctx, trashed.ID); snap["deleted_by"] != int64(2) {
		t.Fatalf("trashed row deleted_by overwritten: got %v, want 2", snap["deleted_by"])
	}
}

func TestRestoreActiveRowWithExistingDeletedByIsNoOp(t *testing.T) {
	_, ctx := openTestSQLite(t)

	m := softDeletesFoo{Bar: "active-with-del"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m); err != nil {
		t.Fatalf("create: %v", err)
	}
	// Simulate an active row (deleted_at IS NULL) that somehow has deleted_by = 2 in DB.
	if _, err := db.Table("foos").Where("id", "=", m.ID).Update(ctx, db.Values{"deleted_by": int64(2)}); err != nil {
		t.Fatalf("set deleted_by: %v", err)
	}
	loaded, err := model.Find[softDeletesFoo](ctx, m.ID)
	if err != nil {
		t.Fatalf("find: %v", err)
	}

	restored, err := laraveluserstamps.Restore(laraveluserstamps.ActingAs(ctx, int64(3)), &loaded)
	if err != nil || restored {
		t.Fatalf("Restore on active row = (%v, %v), want (false, nil)", restored, err)
	}
	if snap := snapshotFooDB(t, ctx, m.ID); snap["deleted_by"] != int64(2) || snap["updated_by"] != int64(1) {
		t.Fatalf("active row stamps must remain unchanged, got %v", snap)
	}
}

type customStringID string

func TestTypedNilAndDefinedEmptyStringAndMixedSessionViaGuards(t *testing.T) {
	// 1. Typed-nil pointer must not panic on IsUserstamping, ColumnsOf, UsingSoftDeletes.
	var nilPost *softDeletesFoo
	if !laraveluserstamps.IsUserstamping(context.Background(), nilPost) {
		t.Fatal("IsUserstamping(nilPost) should default to true without panicking")
	}
	if _, err := laraveluserstamps.ColumnsOf(context.Background(), nilPost); !errors.Is(err, userstamps.ErrNilModel) {
		t.Fatalf("ColumnsOf(nilPost) = %v, want ErrNilModel", err)
	}
	if laraveluserstamps.UsingSoftDeletes(nilPost) {
		t.Fatal("UsingSoftDeletes(nilPost) should be false")
	}

	// 2. Defined string type with empty value "" normalizes to guest (nil).
	_, ctx := openTestSQLite(t)
	u := uuidSoftDeletesFoo{Bar: "defined-empty"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, customStringID("")), &u); err != nil {
		t.Fatalf("create with defined empty string: %v", err)
	}
	if u.CreatedBy != nil || u.UpdatedBy != nil {
		t.Fatalf("defined empty string must stamp nil, got created=%v updated=%v", u.CreatedBy, u.UpdatedBy)
	}

	// 3. Mixed-guard HTTP test: active auth.Session cookie for user 1 + auth.Via token for user 2.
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
			laraveluserstamps.New(),
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[syntheticUser]{})
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Post("/login-1", func(r *web.Request) *web.Response {
					user1 := syntheticUser{ID: 1, Name: "User One"}
					if err := auth.Login(r, &user1, false); err != nil {
						return web.Fail(err)
					}
					return web.Text("ok")
				})
				route.Post("/web-posts", func(r *web.Request) *web.Response {
					p := softDeletesFoo{Bar: "web-session"}
					if err := model.Create(r, &p); err != nil {
						return web.Fail(err)
					}
					return web.JSON(map[string]any{"created_by": p.CreatedBy})
				})
			},
			API: func(route *routing.Router, _ *config.Config) {
				route.Middleware(auth.Via(func(r *web.Request) (*syntheticUser, error) {
					if r.Header.Get("X-API-Token") == "user-2-token" {
						return &syntheticUser{ID: 2, Name: "User Two"}, nil
					}
					return nil, nil
				})).Post("/api-posts", func(r *web.Request) *web.Response {
					var input struct {
						Bar string `json:"bar"`
					}
					if err := r.JSONInto(&input); err != nil {
						return web.Fail(err)
					}
					p := softDeletesFoo{Bar: input.Bar}
					if err := model.Create(r, &p); err != nil {
						return web.Fail(err)
					}
					return web.JSON(map[string]any{"created_by": p.CreatedBy})
				})
			},
		},
	})

	// Log in as user 1 in the browser session cookie jar.
	client.Post("/login-1", nil).AssertOK()

	// Web route stamps session user 1.
	webRes := client.Post("/web-posts", nil).AssertOK()
	var webOut struct {
		CreatedBy *int64 `json:"created_by"`
	}
	if err := json.Unmarshal([]byte(webRes.Body), &webOut); err != nil {
		t.Fatalf("decode webOut: %v", err)
	}
	if webOut.CreatedBy == nil || *webOut.CreatedBy != 1 {
		t.Fatalf("web session route stamped %v, want 1", webOut.CreatedBy)
	}

	// API route with BOTH the ambient user-1 session cookie AND user-2 bearer token stamps ONLY user 2.
	apiRes := client.WithHeader("X-API-Token", "user-2-token").
		PostJSON("/api/api-posts", map[string]string{"bar": "mixed-guard"}).
		AssertOK()
	var apiOut struct {
		CreatedBy *int64 `json:"created_by"`
	}
	if err := json.Unmarshal([]byte(apiRes.Body), &apiOut); err != nil {
		t.Fatalf("decode apiOut: %v", err)
	}
	if apiOut.CreatedBy == nil || *apiOut.CreatedBy != 2 {
		t.Fatalf("mixed-guard API route stamped %v, want 2 (not ambient session user 1)", apiOut.CreatedBy)
	}
}

func TestSameStructLifecycleSequencesInOuterTransaction(t *testing.T) {
	conn, ctx := openTestSQLite(t)

	// 1. SoftDelete -> Restore inside one outer transaction:
	//    - On commit, Restore runs after SoftDelete in FIFO order so Trashed(&m) is false and DeletedBy is nil.
	m1 := softDeletesFoo{Bar: "sd-restore-commit"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m1); err != nil {
		t.Fatalf("create m1: %v", err)
	}
	if err := db.Transaction(ctx, func(txCtx context.Context) error {
		ok, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(txCtx, int64(2)), &m1)
		if err != nil || !ok {
			t.Fatalf("SoftDelete m1 = (%v, %v)", ok, err)
		}
		ok, err = laraveluserstamps.Restore(laraveluserstamps.ActingAs(txCtx, int64(3)), &m1)
		if err != nil || !ok {
			t.Fatalf("Restore m1 = (%v, %v)", ok, err)
		}
		return nil
	}); err != nil {
		t.Fatalf("tx commit m1: %v", err)
	}
	if laraveluserstamps.Trashed(&m1) || m1.DeletedBy != nil {
		t.Fatalf("after SoftDelete->Restore commit, want untrashed & nil DeletedBy; got deleted_at=%v deleted_by=%v", m1.DeletedAt, m1.DeletedBy)
	}
	if m1.UpdatedBy == nil || *m1.UpdatedBy != 3 {
		t.Fatalf("after SoftDelete->Restore commit, want updated_by=3, got %v", m1.UpdatedBy)
	}

	// 2. Restore inside an outer transaction that rolls back must leave in-memory fields untouched.
	m2 := softDeletesFoo{Bar: "restore-rollback"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m2); err != nil {
		t.Fatalf("create m2: %v", err)
	}
	if ok, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(2)), &m2); err != nil || !ok {
		t.Fatalf("SoftDelete m2 = (%v, %v)", ok, err)
	}
	origDeletedAt := *m2.DeletedAt
	sentinel := errors.New("rollback restore")
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		ok, err := laraveluserstamps.Restore(laraveluserstamps.ActingAs(txCtx, int64(3)), &m2)
		if err != nil || !ok {
			t.Fatalf("Restore m2 = (%v, %v)", ok, err)
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel rollback, got %v", err)
	}
	if !laraveluserstamps.Trashed(&m2) || !m2.DeletedAt.Equal(origDeletedAt) || m2.DeletedBy == nil || *m2.DeletedBy != 2 {
		t.Fatalf("rolled-back Restore mutated m2: deleted_at=%v deleted_by=%v", m2.DeletedAt, m2.DeletedBy)
	}

	// 3. Outside SoftDelete (actor 2) -> inside outer tx Restore (actor 3) -> ForceDelete (actor 4):
	//    ForceDelete must resolve current actor 4 rather than reusing m3's stale pre-restore DeletedBy=2.
	if _, err := conn.Unprepared(ctx, `CREATE TABLE IF NOT EXISTS lifecycle_audit (row_id INTEGER, deleted_by INTEGER)`); err != nil {
		t.Fatalf("create audit table: %v", err)
	}
	if _, err := conn.Unprepared(ctx, `CREATE TRIGGER IF NOT EXISTS trg_foos_after_del AFTER DELETE ON foos BEGIN INSERT INTO lifecycle_audit(row_id, deleted_by) VALUES (OLD.id, OLD.deleted_by); END`); err != nil {
		t.Fatalf("create audit trigger: %v", err)
	}

	m3 := softDeletesFoo{Bar: "restore-forcedelete"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m3); err != nil {
		t.Fatalf("create m3: %v", err)
	}
	if ok, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(2)), &m3); err != nil || !ok {
		t.Fatalf("SoftDelete m3 = (%v, %v)", ok, err)
	}
	if err := db.Transaction(ctx, func(txCtx context.Context) error {
		if ok, err := laraveluserstamps.Restore(laraveluserstamps.ActingAs(txCtx, int64(3)), &m3); err != nil || !ok {
			t.Fatalf("Restore m3 = (%v, %v)", ok, err)
		}
		return laraveluserstamps.ForceDelete(laraveluserstamps.ActingAs(txCtx, int64(4)), &m3)
	}); err != nil {
		t.Fatalf("Restore->ForceDelete tx: %v", err)
	}
	if laraveluserstamps.Trashed(&m3) || m3.DeletedBy == nil || *m3.DeletedBy != 4 {
		t.Fatalf("after Restore->ForceDelete commit, want untrashed & deleted_by=4; got deleted_at=%v deleted_by=%v", m3.DeletedAt, m3.DeletedBy)
	}
	var auditedDeletedBy int64
	if err := db.Table("lifecycle_audit").Select("deleted_by").Where("row_id", "=", m3.ID).FirstInto(ctx, &auditedDeletedBy); err != nil {
		t.Fatalf("query audit for m3: %v", err)
	}
	if auditedDeletedBy != 4 {
		t.Fatalf("AFTER DELETE observed OLD.deleted_by=%d, want 4", auditedDeletedBy)
	}

	// 4. Outside SoftDelete (actor 2) -> inside outer tx Restore (actor 3) -> Deleting hook (actor 5):
	//    Deleting must also resolve actor 5 instead of stale pre-restore DeletedBy=2.
	m4 := softDeletesFoo{Bar: "restore-deleting"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m4); err != nil {
		t.Fatalf("create m4: %v", err)
	}
	if ok, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(2)), &m4); err != nil || !ok {
		t.Fatalf("SoftDelete m4 = (%v, %v)", ok, err)
	}
	if err := db.Transaction(ctx, func(txCtx context.Context) error {
		if ok, err := laraveluserstamps.Restore(laraveluserstamps.ActingAs(txCtx, int64(3)), &m4); err != nil || !ok {
			t.Fatalf("Restore m4 = (%v, %v)", ok, err)
		}
		return laraveluserstamps.Deleting(laraveluserstamps.ActingAs(txCtx, int64(5)), &m4)
	}); err != nil {
		t.Fatalf("Restore->Deleting tx: %v", err)
	}
	if laraveluserstamps.Trashed(&m4) || m4.DeletedBy == nil || *m4.DeletedBy != 5 {
		t.Fatalf("after Restore->Deleting commit, want untrashed & deleted_by=5; got deleted_at=%v deleted_by=%v", m4.DeletedAt, m4.DeletedBy)
	}
	if snap := snapshotFooDB(t, ctx, m4.ID); snap["deleted_by"] != int64(5) {
		t.Fatalf("DB deleted_by after Restore->Deleting = %v, want 5", snap["deleted_by"])
	}

	// 5. Repeated SoftDelete on an already-trashed row with a failing resolver must return (false, nil)
	//    without invoking the resolver.
	m5 := softDeletesFoo{Bar: "repeat-softdelete-failing-resolver"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &m5); err != nil {
		t.Fatalf("create m5: %v", err)
	}
	if ok, err := laraveluserstamps.SoftDelete(laraveluserstamps.ActingAs(ctx, int64(2)), &m5); err != nil || !ok {
		t.Fatalf("initial SoftDelete m5 = (%v, %v)", ok, err)
	}
	resolverErr := errors.New("resolver unavailable")
	failCtx := laraveluserstamps.WithResolver(ctx, func(context.Context) (any, error) {
		return nil, resolverErr
	})
	if ok, err := laraveluserstamps.SoftDelete(failCtx, &m5); err != nil || ok {
		t.Fatalf("repeated SoftDelete with failing resolver = (%v, %v), want (false, nil)", ok, err)
	}
}

func TestBulkHardDeleteAllowsAlreadyStampedRowWhenUpdateReportsZeroChanges(t *testing.T) {
	conn, ctx := openTestSQLite(t)

	// Simulate MySQL clientFoundRows=false behavior on SQLite by using a BEFORE UPDATE
	// trigger that ignores no-op updates where NEW.deleted_by == OLD.deleted_by, so
	// SQLite's rows-affected count is 0 for an already-stamped row while deleted_by
	// already equals the current actor.
	if _, err := conn.Unprepared(ctx, `CREATE TRIGGER trg_ignore_noop_stamp BEFORE UPDATE OF deleted_by ON foos WHEN OLD.deleted_by IS NEW.deleted_by BEGIN SELECT RAISE(IGNORE); END`); err != nil {
		t.Fatalf("create noop trigger: %v", err)
	}

	a := standardFoo{Bar: "bulk-already-stamped"}
	b := standardFoo{Bar: "bulk-needs-stamp"}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &a); err != nil {
		t.Fatalf("create a: %v", err)
	}
	if err := model.Create(laraveluserstamps.ActingAs(ctx, int64(1)), &b); err != nil {
		t.Fatalf("create b: %v", err)
	}
	if _, err := db.Table("foos").Where("id", "=", a.ID).Update(ctx, db.Values{"deleted_by": int64(9)}); err != nil {
		t.Fatalf("pre-stamp a: %v", err)
	}

	q := laraveluserstamps.Query[standardFoo]().WhereIn("id", []any{a.ID, b.ID})
	deleted, err := laraveluserstamps.DeleteWithUserstamps(laraveluserstamps.ActingAs(ctx, int64(9)), q)
	if err != nil || deleted != 2 {
		t.Fatalf("DeleteWithUserstamps with already-stamped row = (%d, %v), want (2, nil)", deleted, err)
	}
}
