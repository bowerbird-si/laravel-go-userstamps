package laraveluserstamps_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"github.com/bowerbird-si/laravel-go-userstamps"
	"github.com/bowerbird-si/laravel-go-userstamps/laraveluserstamps"
)

type dbFixtureFile struct {
	Group string          `json:"group"`
	Cases []dbFixtureCase `json:"cases"`
}

type dbFixtureCase struct {
	ID  string          `json:"id"`
	In  json.RawMessage `json:"in"`
	Out json.RawMessage `json:"out"`
}

func loadDBFixture(t *testing.T, name string) dbFixtureFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "conformance", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var f dbFixtureFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	return f
}

// Synthetic user model matching the PHP conformance harness.
type syntheticUser struct {
	ID   int64
	Name string
}

func (syntheticUser) TableName() string         { return "users" }
func (u syntheticUser) AuthIdentifier() string  { return strconv.FormatInt(u.ID, 10) }
func (syntheticUser) AuthPassword() string      { return "" }
func (syntheticUser) AuthRememberToken() string { return "" }

type standardFoo struct {
	ID           int64
	Bar          string
	CreatedBy    *int64
	UpdatedBy    *int64
	DeletedBy    *int64
	AltCreatedBy *int64
	AltUpdatedBy *int64
	AltDeletedBy *int64
	userstamps.Control
}

func (standardFoo) TableName() string                     { return "foos" }
func (m *standardFoo) Creating(ctx context.Context) error { return laraveluserstamps.Creating(ctx, m) }
func (m *standardFoo) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}
func (m *standardFoo) Deleting(ctx context.Context) error { return laraveluserstamps.Deleting(ctx, m) }

type softDeletesFoo struct {
	ID           int64
	Bar          string
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
	DeletedAt    *time.Time
	CreatedBy    *int64
	UpdatedBy    *int64
	DeletedBy    *int64
	AltCreatedBy *int64
	AltUpdatedBy *int64
	AltDeletedBy *int64
	Creator      *syntheticUser `model:"belongs_to,foreign_key=created_by"`
	Editor       *syntheticUser `model:"belongs_to,foreign_key=updated_by"`
	Destroyer    *syntheticUser `model:"belongs_to,foreign_key=deleted_by"`
	userstamps.Control
}

func (softDeletesFoo) TableName() string { return "foos" }
func (m *softDeletesFoo) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, m)
}
func (m *softDeletesFoo) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}
func (m *softDeletesFoo) Deleting(ctx context.Context) error {
	return laraveluserstamps.Deleting(ctx, m)
}

type customColumnsFoo struct {
	ID           int64
	Bar          string
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
	DeletedAt    *time.Time
	CreatedBy    *int64
	UpdatedBy    *int64
	DeletedBy    *int64
	AltCreatedBy *int64
	AltUpdatedBy *int64
	AltDeletedBy *int64
	Creator      *syntheticUser `model:"belongs_to,foreign_key=alt_created_by"`
	Editor       *syntheticUser `model:"belongs_to,foreign_key=alt_updated_by"`
	Destroyer    *syntheticUser `model:"belongs_to,foreign_key=alt_deleted_by"`
	userstamps.Control
}

func (customColumnsFoo) TableName() string { return "foos" }
func (customColumnsFoo) UserstampsColumns() userstamps.ColumnConfig {
	return userstamps.ColumnConfig{
		CreatedBy: "alt_created_by",
		UpdatedBy: "alt_updated_by",
		DeletedBy: "alt_deleted_by",
	}
}
func (m *customColumnsFoo) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, m)
}
func (m *customColumnsFoo) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}
func (m *customColumnsFoo) Deleting(ctx context.Context) error {
	return laraveluserstamps.Deleting(ctx, m)
}

type nullColumnsFoo struct {
	ID           int64
	Bar          string
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
	DeletedAt    *time.Time
	CreatedBy    *int64
	UpdatedBy    *int64
	DeletedBy    *int64
	AltCreatedBy *int64
	AltUpdatedBy *int64
	AltDeletedBy *int64
	userstamps.Control
}

func (nullColumnsFoo) TableName() string { return "foos" }
func (nullColumnsFoo) UserstampsColumns() userstamps.ColumnConfig {
	return userstamps.DisabledColumns()
}
func (m *nullColumnsFoo) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, m)
}
func (m *nullColumnsFoo) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}
func (m *nullColumnsFoo) Deleting(ctx context.Context) error {
	return laraveluserstamps.Deleting(ctx, m)
}

type nullCreatedOnlyFoo struct {
	ID           int64
	Bar          string
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
	DeletedAt    *time.Time
	CreatedBy    *int64
	UpdatedBy    *int64
	DeletedBy    *int64
	AltCreatedBy *int64
	AltUpdatedBy *int64
	AltDeletedBy *int64
	userstamps.Control
}

func (nullCreatedOnlyFoo) TableName() string { return "foos" }
func (nullCreatedOnlyFoo) UserstampsColumns() userstamps.ColumnConfig {
	return userstamps.ColumnConfig{UpdatedBy: "updated_by", DeletedBy: "deleted_by"}
}
func (m *nullCreatedOnlyFoo) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, m)
}
func (m *nullCreatedOnlyFoo) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}
func (m *nullCreatedOnlyFoo) Deleting(ctx context.Context) error {
	return laraveluserstamps.Deleting(ctx, m)
}

type nullUpdatedOnlyFoo struct {
	ID           int64
	Bar          string
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
	DeletedAt    *time.Time
	CreatedBy    *int64
	UpdatedBy    *int64
	DeletedBy    *int64
	AltCreatedBy *int64
	AltUpdatedBy *int64
	AltDeletedBy *int64
	userstamps.Control
}

func (nullUpdatedOnlyFoo) TableName() string { return "foos" }
func (nullUpdatedOnlyFoo) UserstampsColumns() userstamps.ColumnConfig {
	return userstamps.ColumnConfig{CreatedBy: "created_by", DeletedBy: "deleted_by"}
}
func (m *nullUpdatedOnlyFoo) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, m)
}
func (m *nullUpdatedOnlyFoo) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}
func (m *nullUpdatedOnlyFoo) Deleting(ctx context.Context) error {
	return laraveluserstamps.Deleting(ctx, m)
}

type nullDeletedOnlyFoo struct {
	ID           int64
	Bar          string
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
	DeletedAt    *time.Time
	CreatedBy    *int64
	UpdatedBy    *int64
	DeletedBy    *int64
	AltCreatedBy *int64
	AltUpdatedBy *int64
	AltDeletedBy *int64
	userstamps.Control
}

func (nullDeletedOnlyFoo) TableName() string { return "foos" }
func (nullDeletedOnlyFoo) UserstampsColumns() userstamps.ColumnConfig {
	return userstamps.ColumnConfig{CreatedBy: "created_by", UpdatedBy: "updated_by"}
}
func (m *nullDeletedOnlyFoo) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, m)
}
func (m *nullDeletedOnlyFoo) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}
func (m *nullDeletedOnlyFoo) Deleting(ctx context.Context) error {
	return laraveluserstamps.Deleting(ctx, m)
}

type uuidSoftDeletesFoo struct {
	ID        int64
	Bar       string
	CreatedAt *time.Time
	UpdatedAt *time.Time
	DeletedAt *time.Time
	CreatedBy *string
	UpdatedBy *string
	DeletedBy *string
	userstamps.Control
}

func (uuidSoftDeletesFoo) TableName() string { return "uuid_foos" }
func (m *uuidSoftDeletesFoo) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, m)
}
func (m *uuidSoftDeletesFoo) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}
func (m *uuidSoftDeletesFoo) Deleting(ctx context.Context) error {
	return laraveluserstamps.Deleting(ctx, m)
}

type defaultColumnsFoo struct {
	ID        int64
	Bar       string
	CreatedBy *int64
	UpdatedBy *int64
	userstamps.Control
}

func (defaultColumnsFoo) TableName() string { return "default_foos" }
func (m *defaultColumnsFoo) Creating(ctx context.Context) error {
	return laraveluserstamps.Creating(ctx, m)
}
func (m *defaultColumnsFoo) Updating(ctx context.Context, v db.Values) error {
	return laraveluserstamps.Updating(ctx, m, v)
}

func openTestSQLite(t *testing.T) (*db.DB, context.Context) {
	t.Helper()
	conn, err := db.Open(db.Config{
		URL: "sqlite::memory:",
	}, sqlite.Driver)
	if err != nil {
		t.Fatalf("db.Open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := conn.Context(t.Context())
	setupConformanceTables(t, ctx, conn)
	return conn, ctx
}

func setupConformanceTables(t *testing.T, ctx context.Context, conn *db.DB) {
	t.Helper()
	if err := conn.Schema().Create(ctx, "users", func(table *db.Blueprint) {
		table.ID()
		table.String("name")
	}); err != nil {
		t.Fatalf("create users: %v", err)
	}

	if err := conn.Schema().Create(ctx, "foos", func(table *db.Blueprint) {
		table.ID()
		table.String("bar")
		table.Timestamps()
		table.SoftDeletes()
		laraveluserstamps.Userstamps(table)
		laraveluserstamps.UserstampSoftDeletes(table)
		if err := laraveluserstamps.UserstampsWith(table, userstamps.ColumnConfig{
			CreatedBy: "alt_created_by",
			UpdatedBy: "alt_updated_by",
		}); err != nil {
			t.Fatalf("alt userstamps: %v", err)
		}
		if err := laraveluserstamps.UserstampSoftDeletesWith(table, userstamps.ColumnConfig{
			DeletedBy: "alt_deleted_by",
		}); err != nil {
			t.Fatalf("alt soft deletes: %v", err)
		}
	}); err != nil {
		t.Fatalf("create foos: %v", err)
	}

	if err := conn.Schema().Create(ctx, "default_foos", func(table *db.Blueprint) {
		table.ID()
		table.String("bar")
		table.SoftDeletes()
		table.BigInteger("created_by").Unsigned().Nullable().Default(99)
		table.BigInteger("updated_by").Unsigned().Nullable().Default(99)
		table.BigInteger("deleted_by").Unsigned().Nullable().Default(99)
	}); err != nil {
		t.Fatalf("create default_foos: %v", err)
	}

	if err := conn.Schema().Create(ctx, "delete_audit", func(table *db.Blueprint) {
		table.ID()
		table.BigInteger("row_id").Unsigned()
		table.BigInteger("deleted_by").Unsigned().Nullable()
	}); err != nil {
		t.Fatalf("create delete_audit: %v", err)
	}

	if _, err := conn.Unprepared(ctx,
		"CREATE TRIGGER foos_after_delete AFTER DELETE ON foos "+
			"BEGIN INSERT INTO delete_audit (row_id, deleted_by) VALUES (OLD.id, OLD.deleted_by); END"); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	if err := conn.Schema().Create(ctx, "uuid_foos", func(table *db.Blueprint) {
		table.ID()
		table.String("bar")
		table.Timestamps()
		table.SoftDeletes()
		laraveluserstamps.UserstampsUUID(table)
		laraveluserstamps.UserstampsUUIDSoftDeletes(table)
	}); err != nil {
		t.Fatalf("create uuid_foos: %v", err)
	}

	for _, u := range []syntheticUser{
		{ID: 1, Name: "User One"},
		{ID: 2, Name: "User Two"},
		{ID: 3, Name: "User Three"},
	} {
		if err := db.Table("users").Insert(ctx, db.Values{"id": u.ID, "name": u.Name}); err != nil {
			t.Fatalf("seed user %d: %v", u.ID, err)
		}
	}
}

type actorEnv struct {
	authUserID  *int64
	resolverSet bool
	resolverVal any
}

func (a actorEnv) context(base context.Context) context.Context {
	ctx := base
	if a.authUserID != nil {
		u := syntheticUser{ID: *a.authUserID}
		ctx = auth.WithUser(ctx, &u)
	}
	if a.resolverSet {
		val := a.resolverVal
		ctx = laraveluserstamps.WithResolver(ctx, func(context.Context) (any, error) {
			return val, nil
		})
	}
	return ctx
}

type dbFooRow struct {
	ID           int64      `db:"id"`
	Bar          string     `db:"bar"`
	DeletedAt    *time.Time `db:"deleted_at"`
	CreatedBy    *int64     `db:"created_by"`
	UpdatedBy    *int64     `db:"updated_by"`
	DeletedBy    *int64     `db:"deleted_by"`
	AltCreatedBy *int64     `db:"alt_created_by"`
	AltUpdatedBy *int64     `db:"alt_updated_by"`
	AltDeletedBy *int64     `db:"alt_deleted_by"`
}

type dbUUIDFooRow struct {
	ID        int64      `db:"id"`
	Bar       string     `db:"bar"`
	DeletedAt *time.Time `db:"deleted_at"`
	CreatedBy *string    `db:"created_by"`
	UpdatedBy *string    `db:"updated_by"`
	DeletedBy *string    `db:"deleted_by"`
}

type dbDefaultFooRow struct {
	ID        int64      `db:"id"`
	Bar       string     `db:"bar"`
	DeletedAt *time.Time `db:"deleted_at"`
	CreatedBy *int64     `db:"created_by"`
	UpdatedBy *int64     `db:"updated_by"`
	DeletedBy *int64     `db:"deleted_by"`
}

type dbAuditRow struct {
	RowID     int64  `db:"row_id"`
	DeletedBy *int64 `db:"deleted_by"`
}

func snapshotFooDB(t *testing.T, ctx context.Context, id int64) map[string]any {
	t.Helper()
	var row dbFooRow
	err := db.Table("foos").Where("id", "=", id).FirstInto(ctx, &row)
	if err != nil {
		return nil
	}
	return map[string]any{
		"bar":            row.Bar,
		"trashed":        row.DeletedAt != nil,
		"created_by":     ptrInt64ToAny(row.CreatedBy),
		"updated_by":     ptrInt64ToAny(row.UpdatedBy),
		"deleted_by":     ptrInt64ToAny(row.DeletedBy),
		"alt_created_by": ptrInt64ToAny(row.AltCreatedBy),
		"alt_updated_by": ptrInt64ToAny(row.AltUpdatedBy),
		"alt_deleted_by": ptrInt64ToAny(row.AltDeletedBy),
	}
}

func snapshotUUIDFooDB(t *testing.T, ctx context.Context, id int64) map[string]any {
	t.Helper()
	var row dbUUIDFooRow
	err := db.Table("uuid_foos").Where("id", "=", id).FirstInto(ctx, &row)
	if err != nil {
		return nil
	}
	return map[string]any{
		"bar":        row.Bar,
		"trashed":    row.DeletedAt != nil,
		"created_by": ptrStrToAny(row.CreatedBy),
		"updated_by": ptrStrToAny(row.UpdatedBy),
		"deleted_by": ptrStrToAny(row.DeletedBy),
	}
}

func snapshotDefaultFooDB(t *testing.T, ctx context.Context, id int64) map[string]any {
	t.Helper()
	var row dbDefaultFooRow
	err := db.Table("default_foos").Where("id", "=", id).FirstInto(ctx, &row)
	if err != nil {
		return nil
	}
	return map[string]any{
		"bar":        row.Bar,
		"trashed":    row.DeletedAt != nil,
		"created_by": ptrInt64ToAny(row.CreatedBy),
		"updated_by": ptrInt64ToAny(row.UpdatedBy),
		"deleted_by": ptrInt64ToAny(row.DeletedBy),
	}
}

func readAuditRow(ctx context.Context, rowID int64) any {
	var a dbAuditRow
	if err := db.Table("delete_audit").Where("row_id", "=", rowID).FirstInto(ctx, &a); err != nil {
		return nil
	}
	return ptrInt64ToAny(a.DeletedBy)
}

func runDBLifecycleForModel[T any](
	t *testing.T,
	ctx context.Context,
	inSteps []map[string]any,
	expOut struct {
		UsingSoftDeletes bool              `json:"using_soft_deletes"`
		Columns          map[string]any    `json:"columns"`
		Steps            []json.RawMessage `json:"steps"`
	},
	setBar func(*T, string),
	setExplicit func(*T, map[string]any),
	setExplicitDeletedBy func(*T, any),
	getID func(*T) int64,
	getMemory func(*T) map[string]any,
	getDB func(int64) map[string]any,
	isSoftDelete bool,
	isDefaults bool,
) {
	t.Helper()
	var zero T
	if laraveluserstamps.UsingSoftDeletes(&zero) != expOut.UsingSoftDeletes {
		t.Fatalf("UsingSoftDeletes = %v, want %v", laraveluserstamps.UsingSoftDeletes(&zero), expOut.UsingSoftDeletes)
	}
	cols, err := laraveluserstamps.ColumnsOf(ctx, &zero)
	if err != nil {
		t.Fatalf("ColumnsOf: %v", err)
	}
	assertColMatch(t, "created_by", cols.CreatedBy, expOut.Columns["created_by"])
	assertColMatch(t, "updated_by", cols.UpdatedBy, expOut.Columns["updated_by"])
	assertColMatch(t, "deleted_by", cols.DeletedBy, expOut.Columns["deleted_by"])

	var env actorEnv
	var current *T
	stepIdx := 0

	for _, step := range inSteps {
		op := step["op"].(string)
		switch op {
		case "auth":
			env.authUserID = anyToInt64Ptr(step["user_id"])
			continue
		case "resolver":
			mode, _ := step["mode"].(string)
			if mode == "" {
				mode = "value"
			}
			switch mode {
			case "clear":
				env.resolverSet = false
				env.resolverVal = nil
			case "return_null":
				env.resolverSet = true
				env.resolverVal = nil
			default:
				env.resolverSet = true
				if f, ok := step["value"].(float64); ok {
					env.resolverVal = int64(f)
				} else {
					env.resolverVal = step["value"]
				}
			}
			continue
		case "reload":
			fresh, err := model.Find[T](ctx, getID(current))
			if err != nil {
				t.Fatalf("reload Find: %v", err)
			}
			current = &fresh
			continue
		}

		var exp struct {
			Op               string         `json:"op"`
			IsUserstamping   bool           `json:"is_userstamping"`
			ExistsInDB       bool           `json:"exists_in_db"`
			Trashed          bool           `json:"trashed"`
			TriggerDeletedBy any            `json:"trigger_deleted_by"`
			Memory           map[string]any `json:"memory"`
			DB               map[string]any `json:"db"`
		}
		if err := json.Unmarshal(expOut.Steps[stepIdx], &exp); err != nil {
			t.Fatalf("unmarshal step %d: %v", stepIdx, err)
		}
		stepIdx++
		stepCtx := env.context(ctx)

		switch op {
		case "create", "create_stopped":
			var m T
			setBar(&m, step["bar"].(string))
			if op == "create_stopped" {
				if ctrl, ok := any(&m).(userstamps.Controller); ok {
					ctrl.StopUserstamping()
				}
			}
			if explicit, ok := step["explicit"].(map[string]any); ok {
				setExplicit(&m, explicit)
			}
			if err := model.Create(stepCtx, &m); err != nil {
				t.Fatalf("step %d (%s): model.Create: %v", stepIdx-1, op, err)
			}
			current = &m
		case "update":
			if err := model.Update(stepCtx, current, db.Values{"bar": step["bar"].(string)}); err != nil {
				t.Fatalf("step %d (%s): model.Update: %v", stepIdx-1, op, err)
			}
		case "stop_userstamping":
			any(current).(userstamps.Controller).StopUserstamping()
			if laraveluserstamps.IsUserstamping(stepCtx, current) != exp.IsUserstamping {
				t.Fatalf("step %d (%s): is_userstamping mismatch", stepIdx-1, op)
			}
			continue
		case "start_userstamping":
			any(current).(userstamps.Controller).StartUserstamping()
			if laraveluserstamps.IsUserstamping(stepCtx, current) != exp.IsUserstamping {
				t.Fatalf("step %d (%s): is_userstamping mismatch", stepIdx-1, op)
			}
			continue
		case "delete":
			if v, ok := step["explicit_deleted_by"]; ok {
				setExplicitDeletedBy(current, v)
			}
			if isSoftDelete {
				if _, err := laraveluserstamps.SoftDelete(stepCtx, current); err != nil {
					t.Fatalf("step %d (%s): SoftDelete: %v", stepIdx-1, op, err)
				}
			} else {
				if err := model.Delete(stepCtx, current); err != nil {
					t.Fatalf("step %d (%s): model.Delete: %v", stepIdx-1, op, err)
				}
			}
		case "restore":
			if _, err := laraveluserstamps.Restore(stepCtx, current); err != nil {
				t.Fatalf("step %d (%s): Restore: %v", stepIdx-1, op, err)
			}
		case "force_delete":
			if err := laraveluserstamps.ForceDelete(stepCtx, current); err != nil {
				t.Fatalf("step %d (%s): ForceDelete: %v", stepIdx-1, op, err)
			}
		default:
			t.Fatalf("unknown op %q", op)
		}

		if got := laraveluserstamps.IsUserstamping(stepCtx, current); got != exp.IsUserstamping {
			t.Fatalf("step %d (%s): is_userstamping=%v want %v", stepIdx-1, op, got, exp.IsUserstamping)
		}
		dbRow := getDB(getID(current))
		if (dbRow != nil) != exp.ExistsInDB {
			t.Fatalf("step %d (%s): exists_in_db=%v want %v", stepIdx-1, op, dbRow != nil, exp.ExistsInDB)
		}
		var gotTrashed bool
		if op == "force_delete" {
			gotTrashed = laraveluserstamps.Trashed(current)
		} else if dbRow != nil {
			gotTrashed = dbRow["trashed"].(bool)
		}
		if gotTrashed != exp.Trashed {
			t.Fatalf("step %d (%s): trashed=%v want %v", stepIdx-1, op, gotTrashed, exp.Trashed)
		}
		if op == "force_delete" {
			trig := readAuditRow(ctx, getID(current))
			if !equalDBVal(trig, exp.TriggerDeletedBy) {
				t.Fatalf("step %d (%s): trigger_deleted_by=%v want %v", stepIdx-1, op, trig, exp.TriggerDeletedBy)
			}
		}
		gotMem := getMemory(current)
		if isDefaults {
			// Verify created_by and updated_by in memory (defaults table deleted_by is DB-only).
			for _, k := range []string{"created_by", "updated_by"} {
				if !equalDBVal(gotMem[k], exp.Memory[k]) {
					t.Fatalf("step %d (%s): memory.%s=%v want %v", stepIdx-1, op, k, gotMem[k], exp.Memory[k])
				}
			}
		} else if !equalDBMap(gotMem, exp.Memory) {
			t.Fatalf("step %d (%s): memory=%v want %v", stepIdx-1, op, gotMem, exp.Memory)
		}
		if exp.DB == nil {
			if dbRow != nil {
				t.Fatalf("step %d (%s): db=%v want nil", stepIdx-1, op, dbRow)
			}
		} else if !equalDBMap(dbRow, exp.DB) {
			t.Fatalf("step %d (%s): db=%v want %v", stepIdx-1, op, dbRow, exp.DB)
		}
	}

	if stepIdx != len(expOut.Steps) {
		t.Fatalf("executed %d steps, fixture had %d", stepIdx, len(expOut.Steps))
	}
}

func runDBLifecycleGroup(t *testing.T, fixtureName string) {
	t.Helper()
	f := loadDBFixture(t, fixtureName)
	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			_, ctx := openTestSQLite(t)
			var in struct {
				Model string           `json:"model"`
				Steps []map[string]any `json:"steps"`
			}
			if err := json.Unmarshal(c.In, &in); err != nil {
				t.Fatalf("unmarshal in: %v", err)
			}
			var out struct {
				UsingSoftDeletes bool              `json:"using_soft_deletes"`
				Columns          map[string]any    `json:"columns"`
				Steps            []json.RawMessage `json:"steps"`
			}
			if err := json.Unmarshal(c.Out, &out); err != nil {
				t.Fatalf("unmarshal out: %v", err)
			}

			switch in.Model {
			case "standard":
				runDBLifecycleForModel(t, ctx, in.Steps, out,
					func(m *standardFoo, b string) { m.Bar = b },
					func(m *standardFoo, e map[string]any) {
						if v, ok := e["created_by"]; ok {
							m.CreatedBy = anyToInt64Ptr(v)
						}
						if v, ok := e["updated_by"]; ok {
							m.UpdatedBy = anyToInt64Ptr(v)
						}
					},
					func(m *standardFoo, v any) { m.DeletedBy = anyToInt64Ptr(v) },
					func(m *standardFoo) int64 { return m.ID },
					func(m *standardFoo) map[string]any {
						return map[string]any{
							"created_by": ptrInt64ToAny(m.CreatedBy), "updated_by": ptrInt64ToAny(m.UpdatedBy), "deleted_by": ptrInt64ToAny(m.DeletedBy),
							"alt_created_by": ptrInt64ToAny(m.AltCreatedBy), "alt_updated_by": ptrInt64ToAny(m.AltUpdatedBy), "alt_deleted_by": ptrInt64ToAny(m.AltDeletedBy),
						}
					},
					func(id int64) map[string]any { return snapshotFooDB(t, ctx, id) },
					false, false,
				)
			case "soft_deletes":
				runDBLifecycleForModel(t, ctx, in.Steps, out,
					func(m *softDeletesFoo, b string) { m.Bar = b },
					func(m *softDeletesFoo, e map[string]any) {
						if v, ok := e["created_by"]; ok {
							m.CreatedBy = anyToInt64Ptr(v)
						}
						if v, ok := e["updated_by"]; ok {
							m.UpdatedBy = anyToInt64Ptr(v)
						}
					},
					func(m *softDeletesFoo, v any) { m.DeletedBy = anyToInt64Ptr(v) },
					func(m *softDeletesFoo) int64 { return m.ID },
					func(m *softDeletesFoo) map[string]any {
						return map[string]any{
							"created_by": ptrInt64ToAny(m.CreatedBy), "updated_by": ptrInt64ToAny(m.UpdatedBy), "deleted_by": ptrInt64ToAny(m.DeletedBy),
							"alt_created_by": ptrInt64ToAny(m.AltCreatedBy), "alt_updated_by": ptrInt64ToAny(m.AltUpdatedBy), "alt_deleted_by": ptrInt64ToAny(m.AltDeletedBy),
						}
					},
					func(id int64) map[string]any { return snapshotFooDB(t, ctx, id) },
					true, false,
				)
			case "custom_columns":
				runDBLifecycleForModel(t, ctx, in.Steps, out,
					func(m *customColumnsFoo, b string) { m.Bar = b },
					func(m *customColumnsFoo, e map[string]any) {
						if v, ok := e["alt_created_by"]; ok {
							m.AltCreatedBy = anyToInt64Ptr(v)
						}
						if v, ok := e["alt_updated_by"]; ok {
							m.AltUpdatedBy = anyToInt64Ptr(v)
						}
					},
					func(m *customColumnsFoo, v any) { m.AltDeletedBy = anyToInt64Ptr(v) },
					func(m *customColumnsFoo) int64 { return m.ID },
					func(m *customColumnsFoo) map[string]any {
						return map[string]any{
							"created_by": ptrInt64ToAny(m.CreatedBy), "updated_by": ptrInt64ToAny(m.UpdatedBy), "deleted_by": ptrInt64ToAny(m.DeletedBy),
							"alt_created_by": ptrInt64ToAny(m.AltCreatedBy), "alt_updated_by": ptrInt64ToAny(m.AltUpdatedBy), "alt_deleted_by": ptrInt64ToAny(m.AltDeletedBy),
						}
					},
					func(id int64) map[string]any { return snapshotFooDB(t, ctx, id) },
					true, false,
				)
			case "null_columns":
				runDBLifecycleForModel(t, ctx, in.Steps, out,
					func(m *nullColumnsFoo, b string) { m.Bar = b },
					func(*nullColumnsFoo, map[string]any) {},
					func(*nullColumnsFoo, any) {},
					func(m *nullColumnsFoo) int64 { return m.ID },
					func(m *nullColumnsFoo) map[string]any {
						return map[string]any{
							"created_by": ptrInt64ToAny(m.CreatedBy), "updated_by": ptrInt64ToAny(m.UpdatedBy), "deleted_by": ptrInt64ToAny(m.DeletedBy),
							"alt_created_by": ptrInt64ToAny(m.AltCreatedBy), "alt_updated_by": ptrInt64ToAny(m.AltUpdatedBy), "alt_deleted_by": ptrInt64ToAny(m.AltDeletedBy),
						}
					},
					func(id int64) map[string]any { return snapshotFooDB(t, ctx, id) },
					true, false,
				)
			case "null_created_only":
				runDBLifecycleForModel(t, ctx, in.Steps, out,
					func(m *nullCreatedOnlyFoo, b string) { m.Bar = b },
					func(*nullCreatedOnlyFoo, map[string]any) {},
					func(m *nullCreatedOnlyFoo, v any) { m.DeletedBy = anyToInt64Ptr(v) },
					func(m *nullCreatedOnlyFoo) int64 { return m.ID },
					func(m *nullCreatedOnlyFoo) map[string]any {
						return map[string]any{
							"created_by": ptrInt64ToAny(m.CreatedBy), "updated_by": ptrInt64ToAny(m.UpdatedBy), "deleted_by": ptrInt64ToAny(m.DeletedBy),
							"alt_created_by": ptrInt64ToAny(m.AltCreatedBy), "alt_updated_by": ptrInt64ToAny(m.AltUpdatedBy), "alt_deleted_by": ptrInt64ToAny(m.AltDeletedBy),
						}
					},
					func(id int64) map[string]any { return snapshotFooDB(t, ctx, id) },
					true, false,
				)
			case "null_updated_only":
				runDBLifecycleForModel(t, ctx, in.Steps, out,
					func(m *nullUpdatedOnlyFoo, b string) { m.Bar = b },
					func(*nullUpdatedOnlyFoo, map[string]any) {},
					func(m *nullUpdatedOnlyFoo, v any) { m.DeletedBy = anyToInt64Ptr(v) },
					func(m *nullUpdatedOnlyFoo) int64 { return m.ID },
					func(m *nullUpdatedOnlyFoo) map[string]any {
						return map[string]any{
							"created_by": ptrInt64ToAny(m.CreatedBy), "updated_by": ptrInt64ToAny(m.UpdatedBy), "deleted_by": ptrInt64ToAny(m.DeletedBy),
							"alt_created_by": ptrInt64ToAny(m.AltCreatedBy), "alt_updated_by": ptrInt64ToAny(m.AltUpdatedBy), "alt_deleted_by": ptrInt64ToAny(m.AltDeletedBy),
						}
					},
					func(id int64) map[string]any { return snapshotFooDB(t, ctx, id) },
					true, false,
				)
			case "null_deleted_only":
				runDBLifecycleForModel(t, ctx, in.Steps, out,
					func(m *nullDeletedOnlyFoo, b string) { m.Bar = b },
					func(*nullDeletedOnlyFoo, map[string]any) {},
					func(*nullDeletedOnlyFoo, any) {},
					func(m *nullDeletedOnlyFoo) int64 { return m.ID },
					func(m *nullDeletedOnlyFoo) map[string]any {
						return map[string]any{
							"created_by": ptrInt64ToAny(m.CreatedBy), "updated_by": ptrInt64ToAny(m.UpdatedBy), "deleted_by": ptrInt64ToAny(m.DeletedBy),
							"alt_created_by": ptrInt64ToAny(m.AltCreatedBy), "alt_updated_by": ptrInt64ToAny(m.AltUpdatedBy), "alt_deleted_by": ptrInt64ToAny(m.AltDeletedBy),
						}
					},
					func(id int64) map[string]any { return snapshotFooDB(t, ctx, id) },
					true, false,
				)
			case "uuid_soft_deletes":
				runDBLifecycleForModel(t, ctx, in.Steps, out,
					func(m *uuidSoftDeletesFoo, b string) { m.Bar = b },
					func(*uuidSoftDeletesFoo, map[string]any) {},
					func(m *uuidSoftDeletesFoo, v any) {
						if s, ok := v.(string); ok {
							m.DeletedBy = &s
						}
					},
					func(m *uuidSoftDeletesFoo) int64 { return m.ID },
					func(m *uuidSoftDeletesFoo) map[string]any {
						return map[string]any{
							"created_by": ptrStrToAny(m.CreatedBy), "updated_by": ptrStrToAny(m.UpdatedBy), "deleted_by": ptrStrToAny(m.DeletedBy),
						}
					},
					func(id int64) map[string]any { return snapshotUUIDFooDB(t, ctx, id) },
					true, false,
				)
			case "defaults":
				runDBLifecycleForModel(t, ctx, in.Steps, out,
					func(m *defaultColumnsFoo, b string) { m.Bar = b },
					func(*defaultColumnsFoo, map[string]any) {},
					func(*defaultColumnsFoo, any) {},
					func(m *defaultColumnsFoo) int64 { return m.ID },
					func(m *defaultColumnsFoo) map[string]any {
						return map[string]any{
							"created_by": ptrInt64ToAny(m.CreatedBy), "updated_by": ptrInt64ToAny(m.UpdatedBy), "deleted_by": nil,
						}
					},
					func(id int64) map[string]any { return snapshotDefaultFooDB(t, ctx, id) },
					false, true,
				)
			default:
				t.Fatalf("unknown model %q", in.Model)
			}
		})
	}
}

func TestDBLifecycleFixturesMatchPHP(t *testing.T) {
	runDBLifecycleGroup(t, "lifecycle.json")
}

func TestDBColumnsAndResolverFixturesMatchPHP(t *testing.T) {
	runDBLifecycleGroup(t, "columns-and-resolver.json")
}

func TestDBRelationsFixturesMatchPHP(t *testing.T) {
	f := loadDBFixture(t, "relations.json")
	type userOut struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	type relOut struct {
		Creator   *userOut `json:"creator"`
		Editor    *userOut `json:"editor"`
		Destroyer *userOut `json:"destroyer"`
	}

	assertUser := func(t *testing.T, label string, got *syntheticUser, want *userOut) {
		t.Helper()
		if want == nil {
			if got != nil {
				t.Fatalf("%s: got %+v, want nil", label, got)
			}
			return
		}
		if got == nil || got.ID != want.ID || got.Name != want.Name {
			t.Fatalf("%s: got %+v, want %+v", label, got, want)
		}
	}

	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			_, ctx := openTestSQLite(t)
			var in struct {
				Model string           `json:"model"`
				Steps []map[string]any `json:"steps"`
			}
			if err := json.Unmarshal(c.In, &in); err != nil {
				t.Fatalf("unmarshal in: %v", err)
			}
			var out relOut
			if err := json.Unmarshal(c.Out, &out); err != nil {
				t.Fatalf("unmarshal out: %v", err)
			}

			var env actorEnv
			switch in.Model {
			case "soft_deletes":
				var m softDeletesFoo
				for _, step := range in.Steps {
					stepCtx := env.context(ctx)
					switch step["op"].(string) {
					case "auth":
						env.authUserID = anyToInt64Ptr(step["user_id"])
					case "create":
						m = softDeletesFoo{Bar: step["bar"].(string)}
						if err := model.Create(stepCtx, &m); err != nil {
							t.Fatalf("create: %v", err)
						}
					case "update":
						if err := model.Update(stepCtx, &m, db.Values{"bar": step["bar"].(string)}); err != nil {
							t.Fatalf("update: %v", err)
						}
					case "delete":
						if _, err := laraveluserstamps.SoftDelete(stepCtx, &m); err != nil {
							t.Fatalf("soft delete: %v", err)
						}
					case "restore":
						if _, err := laraveluserstamps.Restore(stepCtx, &m); err != nil {
							t.Fatalf("restore: %v", err)
						}
					}
				}
				// Verify eager-loaded belongs_to relations AND helper loaders.
				loaded, err := laraveluserstamps.WithTrashed[softDeletesFoo]().
					With("creator", "editor", "destroyer").
					Find(ctx, m.ID)
				if err != nil {
					t.Fatalf("eager load: %v", err)
				}
				assertUser(t, "eager.creator", loaded.Creator, out.Creator)
				assertUser(t, "eager.editor", loaded.Editor, out.Editor)
				assertUser(t, "eager.destroyer", loaded.Destroyer, out.Destroyer)

				creator, err := laraveluserstamps.Creator[syntheticUser](ctx, &loaded)
				if err != nil {
					t.Fatalf("Creator: %v", err)
				}
				editor, err := laraveluserstamps.Editor[syntheticUser](ctx, &loaded)
				if err != nil {
					t.Fatalf("Editor: %v", err)
				}
				destroyer, err := laraveluserstamps.Destroyer[syntheticUser](ctx, &loaded)
				if err != nil {
					t.Fatalf("Destroyer: %v", err)
				}
				assertUser(t, "helper.creator", creator, out.Creator)
				assertUser(t, "helper.editor", editor, out.Editor)
				assertUser(t, "helper.destroyer", destroyer, out.Destroyer)

			case "custom_columns":
				var m customColumnsFoo
				for _, step := range in.Steps {
					stepCtx := env.context(ctx)
					switch step["op"].(string) {
					case "auth":
						env.authUserID = anyToInt64Ptr(step["user_id"])
					case "create":
						m = customColumnsFoo{Bar: step["bar"].(string)}
						if err := model.Create(stepCtx, &m); err != nil {
							t.Fatalf("create: %v", err)
						}
					case "update":
						if err := model.Update(stepCtx, &m, db.Values{"bar": step["bar"].(string)}); err != nil {
							t.Fatalf("update: %v", err)
						}
					case "delete":
						if _, err := laraveluserstamps.SoftDelete(stepCtx, &m); err != nil {
							t.Fatalf("soft delete: %v", err)
						}
					case "restore":
						if _, err := laraveluserstamps.Restore(stepCtx, &m); err != nil {
							t.Fatalf("restore: %v", err)
						}
					}
				}
				loaded, err := laraveluserstamps.WithTrashed[customColumnsFoo]().
					With("creator", "editor", "destroyer").
					Find(ctx, m.ID)
				if err != nil {
					t.Fatalf("eager load: %v", err)
				}
				assertUser(t, "eager.creator", loaded.Creator, out.Creator)
				assertUser(t, "eager.editor", loaded.Editor, out.Editor)
				assertUser(t, "eager.destroyer", loaded.Destroyer, out.Destroyer)

				creator, err := laraveluserstamps.Creator[syntheticUser](ctx, &loaded)
				if err != nil {
					t.Fatalf("Creator: %v", err)
				}
				editor, err := laraveluserstamps.Editor[syntheticUser](ctx, &loaded)
				if err != nil {
					t.Fatalf("Editor: %v", err)
				}
				destroyer, err := laraveluserstamps.Destroyer[syntheticUser](ctx, &loaded)
				if err != nil {
					t.Fatalf("Destroyer: %v", err)
				}
				assertUser(t, "helper.creator", creator, out.Creator)
				assertUser(t, "helper.editor", editor, out.Editor)
				assertUser(t, "helper.destroyer", destroyer, out.Destroyer)
			default:
				t.Fatalf("unknown relations model %q", in.Model)
			}
		})
	}
}

func TestDBQueryScopeFixturesMatchPHP(t *testing.T) {
	f := loadDBFixture(t, "query-scope.json")
	type queryOut struct {
		Affected    int64            `json:"affected"`
		Rows        []map[string]any `json:"rows"`
		DeleteAudit []map[string]any `json:"delete_audit"`
	}

	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			_, ctx := openTestSQLite(t)
			var rawIn struct {
				Model  string            `json:"model"`
				Seed   []json.RawMessage `json:"seed"`
				Action json.RawMessage   `json:"action"`
			}
			if err := json.Unmarshal(c.In, &rawIn); err != nil {
				t.Fatalf("unmarshal in: %v", err)
			}
			var out queryOut
			if err := json.Unmarshal(c.Out, &out); err != nil {
				t.Fatalf("unmarshal out: %v", err)
			}
			var actionMap map[string]any
			if err := json.Unmarshal(rawIn.Action, &actionMap); err != nil {
				t.Fatalf("unmarshal action: %v", err)
			}

			runAction := func(base context.Context) context.Context {
				var env actorEnv
				env.authUserID = anyToInt64Ptr(actionMap["auth"])
				if res, hasRes := actionMap["resolver"]; hasRes {
					env.resolverSet = true
					if f, ok := res.(float64); ok {
						env.resolverVal = int64(f)
					} else {
						env.resolverVal = res
					}
				}
				return env.context(base)
			}

			op := actionMap["op"].(string)
			scope, _ := actionMap["scope"].(string)
			if scope == "" {
				scope = "default"
			}
			whereBar := actionMap["where_bar"].(string)
			setBar, _ := actionMap["set_bar"].(string)

			var affected int64
			var err error

			switch rawIn.Model {
			case "standard":
				for _, rawSeed := range rawIn.Seed {
					var s map[string]any
					_ = json.Unmarshal(rawSeed, &s)
					env := actorEnv{authUserID: anyToInt64Ptr(s["auth"])}
					m := standardFoo{Bar: s["bar"].(string)}
					if err := model.Create(env.context(ctx), &m); err != nil {
						t.Fatalf("seed create: %v", err)
					}
				}
				b := laraveluserstamps.Query[standardFoo]().Where("bar", "=", whereBar)
				actCtx := runAction(ctx)
				if op == "update_with_userstamps" {
					affected, err = laraveluserstamps.UpdateWithUserstamps(actCtx, b, db.Values{"bar": setBar})
				} else {
					affected, err = laraveluserstamps.DeleteWithUserstamps(actCtx, b)
				}

			case "soft_deletes":
				for _, rawSeed := range rawIn.Seed {
					var s map[string]any
					_ = json.Unmarshal(rawSeed, &s)
					env := actorEnv{authUserID: anyToInt64Ptr(s["auth"])}
					m := softDeletesFoo{Bar: s["bar"].(string)}
					if err := model.Create(env.context(ctx), &m); err != nil {
						t.Fatalf("seed create: %v", err)
					}
					if sd, hasSD := s["soft_delete_as"]; hasSD {
						sdEnv := actorEnv{authUserID: anyToInt64Ptr(sd)}
						if _, err := laraveluserstamps.SoftDelete(sdEnv.context(ctx), &m); err != nil {
							t.Fatalf("seed soft delete: %v", err)
						}
					}
				}
				var b *model.Builder[softDeletesFoo]
				switch scope {
				case "default":
					b = laraveluserstamps.Query[softDeletesFoo]()
				case "with_trashed":
					b = laraveluserstamps.WithTrashed[softDeletesFoo]()
				case "only_trashed":
					b = laraveluserstamps.OnlyTrashed(laraveluserstamps.WithTrashed[softDeletesFoo]())
				}
				b = b.Where("bar", "=", whereBar)
				actCtx := runAction(ctx)
				if op == "update_with_userstamps" {
					affected, err = laraveluserstamps.UpdateWithUserstamps(actCtx, b, db.Values{"bar": setBar})
				} else {
					affected, err = laraveluserstamps.DeleteWithUserstamps(actCtx, b)
				}

			case "custom_columns":
				for _, rawSeed := range rawIn.Seed {
					var s map[string]any
					_ = json.Unmarshal(rawSeed, &s)
					env := actorEnv{authUserID: anyToInt64Ptr(s["auth"])}
					m := customColumnsFoo{Bar: s["bar"].(string)}
					if err := model.Create(env.context(ctx), &m); err != nil {
						t.Fatalf("seed create: %v", err)
					}
				}
				b := laraveluserstamps.Query[customColumnsFoo]().Where("bar", "=", whereBar)
				actCtx := runAction(ctx)
				if op == "update_with_userstamps" {
					affected, err = laraveluserstamps.UpdateWithUserstamps(actCtx, b, db.Values{"bar": setBar})
				} else {
					affected, err = laraveluserstamps.DeleteWithUserstamps(actCtx, b)
				}

			default:
				t.Fatalf("unknown query-scope model %q", rawIn.Model)
			}

			if err != nil {
				t.Fatalf("action %s failed: %v", op, err)
			}
			if affected != out.Affected {
				t.Fatalf("affected = %d, want %d", affected, out.Affected)
			}

			var dbRows []dbFooRow
			if err := db.Table("foos").OrderBy("id").GetInto(ctx, &dbRows); err != nil {
				t.Fatalf("read foos: %v", err)
			}
			if len(dbRows) != len(out.Rows) {
				t.Fatalf("rows count = %d, want %d", len(dbRows), len(out.Rows))
			}
			for i, r := range dbRows {
				got := map[string]any{
					"id":             r.ID,
					"bar":            r.Bar,
					"trashed":        r.DeletedAt != nil,
					"created_by":     ptrInt64ToAny(r.CreatedBy),
					"updated_by":     ptrInt64ToAny(r.UpdatedBy),
					"deleted_by":     ptrInt64ToAny(r.DeletedBy),
					"alt_created_by": ptrInt64ToAny(r.AltCreatedBy),
					"alt_updated_by": ptrInt64ToAny(r.AltUpdatedBy),
					"alt_deleted_by": ptrInt64ToAny(r.AltDeletedBy),
				}
				if !equalDBMap(got, out.Rows[i]) {
					t.Fatalf("row %d: got %v want %v", i, got, out.Rows[i])
				}
			}

			var auditRows []dbAuditRow
			if err := db.Table("delete_audit").OrderBy("id").GetInto(ctx, &auditRows); err != nil {
				t.Fatalf("read delete_audit: %v", err)
			}
			if len(auditRows) != len(out.DeleteAudit) {
				t.Fatalf("audit count = %d, want %d", len(auditRows), len(out.DeleteAudit))
			}
			for i, a := range auditRows {
				got := map[string]any{
					"row_id":     a.RowID,
					"deleted_by": ptrInt64ToAny(a.DeletedBy),
				}
				if !equalDBMap(got, out.DeleteAudit[i]) {
					t.Fatalf("audit %d: got %v want %v", i, got, out.DeleteAudit[i])
				}
			}
		})
	}
}

func TestDBMigrationFixturesMatchPHP(t *testing.T) {
	f := loadDBFixture(t, "migrations.json")
	type migIn struct {
		Create []string `json:"create"`
		Alter  []string `json:"alter"`
	}
	type migCol struct {
		Name     string `json:"name"`
		Type     string `json:"type"`
		Nullable bool   `json:"nullable"`
	}
	type migOut struct {
		Columns []migCol `json:"columns"`
	}
	type pragmaCol struct {
		CID     int     `db:"cid"`
		Name    string  `db:"name"`
		Type    string  `db:"type"`
		NotNull int     `db:"notnull"`
		DfltVal *string `db:"dflt_value"`
		PK      int     `db:"pk"`
	}

	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			conn, ctx := openTestSQLite(t)
			var in migIn
			if err := json.Unmarshal(c.In, &in); err != nil {
				t.Fatalf("unmarshal in: %v", err)
			}
			var out migOut
			if err := json.Unmarshal(c.Out, &out); err != nil {
				t.Fatalf("unmarshal out: %v", err)
			}

			if err := conn.Schema().Create(ctx, "migration_target", func(table *db.Blueprint) {
				for _, op := range in.Create {
					switch op {
					case "id":
						table.ID()
					case "uuid_id":
						table.UUID("id").Primary()
					case "userstamps":
						laraveluserstamps.Userstamps(table)
					case "userstampSoftDeletes":
						laraveluserstamps.UserstampSoftDeletes(table)
					case "userstampsUuid":
						laraveluserstamps.UserstampsUUID(table)
					case "userstampsUuidSoftDeletes":
						laraveluserstamps.UserstampsUUIDSoftDeletes(table)
					default:
						t.Fatalf("unknown create op %q", op)
					}
				}
			}); err != nil {
				t.Fatalf("Schema().Create: %v", err)
			}

			if len(in.Alter) > 0 {
				if err := conn.Schema().Alter(ctx, "migration_target", func(table *db.Blueprint) {
					for _, op := range in.Alter {
						switch op {
						case "dropUserstamps":
							laraveluserstamps.DropUserstamps(table)
						case "dropUserstampSoftDeletes":
							laraveluserstamps.DropUserstampSoftDeletes(table)
						case "dropUserstampsUuid":
							laraveluserstamps.DropUserstampsUUID(table)
						case "dropUserstampsUuidSoftDeletes":
							laraveluserstamps.DropUserstampsUUIDSoftDeletes(table)
						default:
							t.Fatalf("unknown alter op %q", op)
						}
					}
				}); err != nil {
					t.Fatalf("Schema().Alter: %v", err)
				}
			}

			rawCols, err := db.Select[pragmaCol](ctx, "PRAGMA table_info(migration_target)")
			if err != nil {
				t.Fatalf("PRAGMA table_info: %v", err)
			}
			got := make([]migCol, 0, len(rawCols))
			for _, rc := range rawCols {
				got = append(got, migCol{
					Name:     rc.Name,
					Type:     strings.ToLower(rc.Type),
					Nullable: rc.NotNull == 0,
				})
			}
			if !reflect.DeepEqual(got, out.Columns) {
				t.Fatalf("columns = %+v, want %+v", got, out.Columns)
			}
		})
	}
}

func assertColMatch(t *testing.T, name, got string, want any) {
	t.Helper()
	if want == nil {
		if got != "" {
			t.Fatalf("column %s = %q, want nil", name, got)
		}
		return
	}
	if got != want.(string) {
		t.Fatalf("column %s = %q, want %q", name, got, want.(string))
	}
}

func anyToInt64Ptr(v any) *int64 {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case float64:
		n := int64(x)
		return &n
	case int64:
		return &x
	case int:
		n := int64(x)
		return &n
	}
	return nil
}

func ptrInt64ToAny(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func ptrStrToAny(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func equalDBVal(got, want any) bool {
	if got == nil && want == nil {
		return true
	}
	if got == nil || want == nil {
		return false
	}
	switch w := want.(type) {
	case float64:
		if gi, ok := got.(int64); ok {
			return gi == int64(w)
		}
		if gf, ok := got.(float64); ok {
			return gf == w
		}
		return false
	default:
		return reflect.DeepEqual(got, want)
	}
}

func equalDBMap(got, want map[string]any) bool {
	if len(got) != len(want) {
		return false
	}
	for k, wv := range want {
		gv, ok := got[k]
		if !ok || !equalDBVal(gv, wv) {
			return false
		}
	}
	return true
}
