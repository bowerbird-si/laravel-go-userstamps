package userstamps_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

func TestColumnConfigValidationAndOptions(t *testing.T) {
	def := userstamps.DefaultColumns()
	if def.CreatedBy != "created_by" || def.UpdatedBy != "updated_by" || def.DeletedBy != "deleted_by" {
		t.Fatalf("unexpected default columns: %+v", def)
	}
	if err := def.Validate(); err != nil {
		t.Fatalf("default columns should be valid: %v", err)
	}

	custom, err := userstamps.NewColumns(
		userstamps.WithCreatedBy("alt_created_by"),
		userstamps.WithUpdatedBy("alt_updated_by"),
		userstamps.WithoutDeletedBy(),
	)
	if err != nil {
		t.Fatalf("NewColumns failed: %v", err)
	}
	if custom.CreatedBy != "alt_created_by" || custom.UpdatedBy != "alt_updated_by" || custom.DeletedBy != "" {
		t.Fatalf("unexpected custom columns: %+v", custom)
	}
	if got := custom.Enabled(); len(got) != 2 || got[0] != "alt_created_by" || got[1] != "alt_updated_by" {
		t.Fatalf("unexpected enabled columns: %v", got)
	}

	disabled := userstamps.DisabledColumns()
	if err := disabled.Validate(); err != nil {
		t.Fatalf("disabled columns should validate: %v", err)
	}
	if len(disabled.Enabled()) != 0 {
		t.Fatalf("expected 0 enabled columns, got %v", disabled.Enabled())
	}

	if _, err := userstamps.NewColumns(
		userstamps.WithCreatedBy("same_col"),
		userstamps.WithUpdatedBy("same_col"),
	); !errors.Is(err, userstamps.ErrDuplicateColumnName) {
		t.Fatalf("expected ErrDuplicateColumnName, got %v", err)
	}

	invalidNames := []string{
		"1col",
		"col-name",
		"col name",
		"created_by; DROP TABLE users",
		"created_by\"",
		"created_by`",
		"über",
		strings.Repeat("a", userstamps.MaxColumnNameLen+1),
	}
	for _, bad := range invalidNames {
		if err := userstamps.ValidateColumnName(bad); !errors.Is(err, userstamps.ErrInvalidColumnName) {
			t.Fatalf("expected ErrInvalidColumnName for %q, got %v", bad, err)
		}
		if _, err := userstamps.NewColumns(userstamps.WithCreatedBy(bad)); !errors.Is(err, userstamps.ErrInvalidColumnName) {
			t.Fatalf("expected ErrInvalidColumnName from NewColumns for %q, got %v", bad, err)
		}
	}
}

func TestControlPerInstanceIsolationAndJSONIgnored(t *testing.T) {
	type record struct {
		ID int64 `json:"id"`
		userstamps.Control
	}

	a := record{ID: 42}
	b := record{ID: 42}

	if !a.IsUserstamping() || !b.IsUserstamping() {
		t.Fatal("zero-value Control must default to IsUserstamping() == true")
	}

	a.StopUserstamping()
	if a.IsUserstamping() {
		t.Fatal("expected a.IsUserstamping() == false after StopUserstamping")
	}
	if !b.IsUserstamping() {
		t.Fatal("stopping a must not affect distinct struct b with the same primary key")
	}

	a.StartUserstamping()
	if !a.IsUserstamping() {
		t.Fatal("expected a.IsUserstamping() == true after StartUserstamping")
	}

	a.StopUserstamping()
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	if string(raw) != `{"id":42}` {
		t.Fatalf("Control must not appear in JSON output, got %s", raw)
	}
}

func TestResolverEvaluatedAtMostOnceAndSkippedWhenExplicit(t *testing.T) {
	id1 := int64(1)
	id2 := int64(2)
	id3 := int64(3)

	// 1. Explicit both on create => 0 evaluations
	state := userstamps.NewStampState[int64](true)
	state.CreatedBy = &id2
	state.UpdatedBy = &id3
	calls := 0
	resolve := func() (*int64, error) {
		calls++
		return &id1, nil
	}
	if _, err := state.ApplyCreating(resolve); err != nil {
		t.Fatalf("ApplyCreating failed: %v", err)
	}
	if calls != 0 {
		t.Fatalf("expected 0 resolver calls when explicit stamps set, got %d", calls)
	}

	// 2. Unfilled both on create => 1 evaluation (not 2)
	state = userstamps.NewStampState[int64](true)
	calls = 0
	if _, err := state.ApplyCreating(resolve); err != nil {
		t.Fatalf("ApplyCreating failed: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 resolver call on create, got %d", calls)
	}

	// 3. Update => 1 evaluation (not 2)
	calls = 0
	if _, err := state.ApplyUpdating(resolve); err != nil {
		t.Fatalf("ApplyUpdating failed: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 resolver call on update, got %d", calls)
	}

	// 4. Delete with explicit deleted_by => 0 evaluations
	state.DeletedBy = &id3
	calls = 0
	if _, err := state.ApplyDeleting(resolve); err != nil {
		t.Fatalf("ApplyDeleting failed: %v", err)
	}
	if calls != 0 {
		t.Fatalf("expected 0 resolver calls on delete with explicit deleted_by, got %d", calls)
	}
}

func TestNilStateAndResolverErrorPropagation(t *testing.T) {
	sentinel := errors.New("resolver failed")
	failResolve := func() (*int64, error) { return nil, sentinel }

	if _, err := userstamps.OnCreating[int64](nil, nil); !errors.Is(err, userstamps.ErrNilState) {
		t.Fatalf("expected ErrNilState, got %v", err)
	}
	if _, err := userstamps.OnUpdating[int64](nil, nil); !errors.Is(err, userstamps.ErrNilState) {
		t.Fatalf("expected ErrNilState, got %v", err)
	}
	if _, err := userstamps.OnDeleting[int64](nil, nil); !errors.Is(err, userstamps.ErrNilState) {
		t.Fatalf("expected ErrNilState, got %v", err)
	}
	if _, err := userstamps.OnRestoring[int64](nil, true, nil); !errors.Is(err, userstamps.ErrNilState) {
		t.Fatalf("expected ErrNilState, got %v", err)
	}

	state := userstamps.NewStampState[int64](true)
	if _, err := state.ApplyCreating(failResolve); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error from ApplyCreating, got %v", err)
	}
	if _, err := state.ApplyUpdating(failResolve); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error from ApplyUpdating, got %v", err)
	}
	if _, err := state.ApplyDeleting(failResolve); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error from ApplyDeleting, got %v", err)
	}
	if _, err := state.ApplyRestoring(true, failResolve); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error from ApplyRestoring, got %v", err)
	}
	if _, err := userstamps.OnBulkUpdate(true, userstamps.DefaultColumns(), failResolve); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error from OnBulkUpdate, got %v", err)
	}
	if _, err := userstamps.OnBulkDelete(true, userstamps.DefaultColumns(), failResolve); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error from OnBulkDelete, got %v", err)
	}
}

func TestMigrationOpValidation(t *testing.T) {
	if _, err := userstamps.NewMigrationColumn("bad-col", userstamps.ColumnKindForeignID, true); !errors.Is(err, userstamps.ErrInvalidColumnName) {
		t.Fatalf("expected ErrInvalidColumnName, got %v", err)
	}
	if _, err := userstamps.NewMigrationColumn("created_by", userstamps.ColumnKind(99), true); !errors.Is(err, userstamps.ErrInvalidMigrationOp) {
		t.Fatalf("expected ErrInvalidMigrationOp, got %v", err)
	}
	badOp := userstamps.MigrationOp{Kind: userstamps.MigrationOpKind(99)}
	if err := badOp.Validate(); !errors.Is(err, userstamps.ErrInvalidMigrationOp) {
		t.Fatalf("expected ErrInvalidMigrationOp, got %v", err)
	}
}
