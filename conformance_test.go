package userstamps_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

type fixtureFile struct {
	Group string        `json:"group"`
	Cases []fixtureCase `json:"cases"`
}

type fixtureCase struct {
	ID  string          `json:"id"`
	In  json.RawMessage `json:"in"`
	Out json.RawMessage `json:"out"`
}

func loadFixtureFile(t *testing.T, name string) fixtureFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "conformance", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var f fixtureFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	return f
}

func modelSpecForFixture(t *testing.T, model string) (userstamps.ColumnConfig, bool) {
	t.Helper()
	switch model {
	case "standard", "defaults":
		return userstamps.DefaultColumns(), false
	case "soft_deletes", "uuid_soft_deletes":
		return userstamps.DefaultColumns(), true
	case "custom_columns":
		cfg, err := userstamps.NewColumns(
			userstamps.WithCreatedBy("alt_created_by"),
			userstamps.WithUpdatedBy("alt_updated_by"),
			userstamps.WithDeletedBy("alt_deleted_by"),
		)
		if err != nil {
			t.Fatalf("custom columns: %v", err)
		}
		return cfg, true
	case "null_columns":
		return userstamps.DisabledColumns(), true
	case "null_created_only":
		cfg, err := userstamps.NewColumns(userstamps.WithoutCreatedBy())
		if err != nil {
			t.Fatalf("null_created_only: %v", err)
		}
		return cfg, true
	case "null_updated_only":
		cfg, err := userstamps.NewColumns(userstamps.WithoutUpdatedBy())
		if err != nil {
			t.Fatalf("null_updated_only: %v", err)
		}
		return cfg, true
	case "null_deleted_only":
		cfg, err := userstamps.NewColumns(userstamps.WithoutDeletedBy())
		if err != nil {
			t.Fatalf("null_deleted_only: %v", err)
		}
		return cfg, true
	default:
		t.Fatalf("unknown fixture model %q", model)
		return userstamps.ColumnConfig{}, false
	}
}

type lifecycleIn struct {
	Model string           `json:"model"`
	Steps []map[string]any `json:"steps"`
}

type lifecycleOut struct {
	UsingSoftDeletes bool              `json:"using_soft_deletes"`
	Columns          map[string]any    `json:"columns"`
	Steps            []lifecycleStepDB `json:"steps"`
}

type lifecycleStepDB struct {
	Op               string         `json:"op"`
	IsUserstamping   bool           `json:"is_userstamping"`
	ExistsInDB       bool           `json:"exists_in_db"`
	Trashed          bool           `json:"trashed"`
	TriggerDeletedBy any            `json:"trigger_deleted_by"`
	Memory           map[string]any `json:"memory"`
	DB               map[string]any `json:"db"`
}

func runLifecycleGroup(t *testing.T, filename string) {
	t.Helper()
	f := loadFixtureFile(t, filename)
	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			var in lifecycleIn
			if err := json.Unmarshal(c.In, &in); err != nil {
				t.Fatalf("unmarshal in: %v", err)
			}
			var out lifecycleOut
			if err := json.Unmarshal(c.Out, &out); err != nil {
				t.Fatalf("unmarshal out: %v", err)
			}

			cfg, softDeletes := modelSpecForFixture(t, in.Model)
			state := userstamps.StampState[string]{
				Columns:     cfg,
				SoftDeletes: softDeletes,
			}

			if state.UsingSoftDeletes() != out.UsingSoftDeletes {
				t.Fatalf("UsingSoftDeletes = %v, want %v", state.UsingSoftDeletes(), out.UsingSoftDeletes)
			}
			checkCol := func(key, got string) {
				want := out.Columns[key]
				if want == nil {
					if got != "" {
						t.Fatalf("column %s = %q, want nil", key, got)
					}
					return
				}
				if got != want.(string) {
					t.Fatalf("column %s = %q, want %q", key, got, want.(string))
				}
			}
			checkCol("created_by", cfg.CreatedBy)
			checkCol("updated_by", cfg.UpdatedBy)
			checkCol("deleted_by", cfg.DeletedBy)

			var authID *string
			resolverSet := false
			var resolverVal *string
			resolve := func() (*string, error) {
				if resolverSet {
					return resolverVal, nil
				}
				return authID, nil
			}

			var (
				bar        string
				existsInDB bool
				trashed    bool
				dbRow      map[string]any
				stepIdx    int
			)

			// Seed simulated DB defaults row helper.
			isCustom := in.Model == "custom_columns"
			allCols := []string{"created_by", "updated_by", "deleted_by"}
			if in.Model != "uuid_soft_deletes" && in.Model != "defaults" {
				allCols = append(allCols, "alt_created_by", "alt_updated_by", "alt_deleted_by")
			}

			snapshotMemory := func() map[string]any {
				m := make(map[string]any, len(allCols))
				for _, col := range allCols {
					m[col] = nil
				}
				if cfg.CreatedBy != "" && state.CreatedBy != nil {
					m[cfg.CreatedBy] = *state.CreatedBy
				}
				if cfg.UpdatedBy != "" && state.UpdatedBy != nil {
					m[cfg.UpdatedBy] = *state.UpdatedBy
				}
				if cfg.DeletedBy != "" && state.DeletedBy != nil {
					m[cfg.DeletedBy] = *state.DeletedBy
				}
				return m
			}

			for _, step := range in.Steps {
				op := step["op"].(string)
				switch op {
				case "auth":
					authID = jsonToStringPtr(step["user_id"])
					continue
				case "resolver":
					mode, _ := step["mode"].(string)
					if mode == "" {
						mode = "value"
					}
					switch mode {
					case "clear":
						resolverSet = false
						resolverVal = nil
					case "return_null":
						resolverSet = true
						resolverVal = nil
					default:
						resolverSet = true
						resolverVal = jsonToStringPtr(step["value"])
					}
					continue
				case "reload":
					// In-memory state mirrors DB on reload.
					continue
				}

				if stepIdx >= len(out.Steps) {
					t.Fatalf("extra step %q at index %d", op, stepIdx)
				}
				exp := out.Steps[stepIdx]
				stepIdx++

				var triggerDeletedBy any
				switch op {
				case "create", "create_stopped":
					state = userstamps.StampState[string]{
						Columns:     cfg,
						SoftDeletes: softDeletes,
					}
					if op == "create_stopped" {
						state.StopUserstamping()
					}
					if explicit, ok := step["explicit"].(map[string]any); ok {
						if v, ok := explicit[cfg.CreatedBy]; ok && cfg.CreatedBy != "" {
							state.CreatedBy = jsonToStringPtr(v)
						}
						if v, ok := explicit[cfg.UpdatedBy]; ok && cfg.UpdatedBy != "" {
							state.UpdatedBy = jsonToStringPtr(v)
						}
					}
					plan, err := state.ApplyCreating(resolve)
					if err != nil {
						t.Fatalf("ApplyCreating: %v", err)
					}
					bar = step["bar"].(string)
					existsInDB = true
					trashed = false
					dbRow = make(map[string]any, len(allCols)+2)
					dbRow["bar"] = bar
					dbRow["trashed"] = false
					for _, col := range allCols {
						if in.Model == "defaults" {
							dbRow[col] = "99"
						} else {
							dbRow[col] = nil
						}
					}
					if state.CreatedBy != nil && cfg.CreatedBy != "" {
						dbRow[cfg.CreatedBy] = *state.CreatedBy
					} else if plan.CreatedBy.Set && cfg.CreatedBy != "" {
						dbRow[cfg.CreatedBy] = nil
					}
					if state.UpdatedBy != nil && cfg.UpdatedBy != "" {
						dbRow[cfg.UpdatedBy] = *state.UpdatedBy
					} else if plan.UpdatedBy.Set && cfg.UpdatedBy != "" {
						dbRow[cfg.UpdatedBy] = nil
					}

				case "update":
					newBar := step["bar"].(string)
					if newBar != bar {
						bar = newBar
						plan, err := state.ApplyUpdating(resolve)
						if err != nil {
							t.Fatalf("ApplyUpdating: %v", err)
						}
						dbRow["bar"] = bar
						if plan.UpdatedBy.Set && cfg.UpdatedBy != "" {
							if plan.UpdatedBy.Value == nil {
								dbRow[cfg.UpdatedBy] = nil
							} else {
								dbRow[cfg.UpdatedBy] = *plan.UpdatedBy.Value
							}
						}
					}

				case "stop_userstamping":
					state.StopUserstamping()
					if state.IsUserstamping() != exp.IsUserstamping {
						t.Fatalf("step %d (%s): is_userstamping=%v want %v", stepIdx-1, op, state.IsUserstamping(), exp.IsUserstamping)
					}
					continue

				case "start_userstamping":
					state.StartUserstamping()
					if state.IsUserstamping() != exp.IsUserstamping {
						t.Fatalf("step %d (%s): is_userstamping=%v want %v", stepIdx-1, op, state.IsUserstamping(), exp.IsUserstamping)
					}
					continue

				case "delete":
					if v, ok := step["explicit_deleted_by"]; ok && cfg.DeletedBy != "" {
						state.DeletedBy = jsonToStringPtr(v)
					}
					plan, err := state.ApplyDeleting(resolve)
					if err != nil {
						t.Fatalf("ApplyDeleting: %v", err)
					}
					if softDeletes {
						trashed = true
						dbRow["trashed"] = true
						if cfg.DeletedBy != "" {
							if plan.DeletedBy.Set {
								if plan.DeletedBy.Value == nil {
									dbRow[cfg.DeletedBy] = nil
								} else {
									dbRow[cfg.DeletedBy] = *plan.DeletedBy.Value
								}
							} else if state.DeletedBy != nil && state.IsUserstamping() {
								dbRow[cfg.DeletedBy] = *state.DeletedBy
							}
						}
					} else {
						existsInDB = false
						trashed = false
						dbRow = nil
					}

				case "restore":
					plan, err := state.ApplyRestoring(trashed, resolve)
					if err != nil {
						t.Fatalf("ApplyRestoring: %v", err)
					}
					trashed = false
					dbRow["trashed"] = false
					if plan.ClearDeletedBy && cfg.DeletedBy != "" {
						dbRow[cfg.DeletedBy] = nil
					}
					if plan.UpdatedBy.Set && cfg.UpdatedBy != "" && plan.UpdatedBy.Value != nil {
						dbRow[cfg.UpdatedBy] = *plan.UpdatedBy.Value
					}

				case "force_delete":
					plan, err := state.ApplyDeleting(resolve)
					if err != nil {
						t.Fatalf("ApplyDeleting on force_delete: %v", err)
					}
					if cfg.DeletedBy != "" && plan.DeletedBy.Set {
						if plan.DeletedBy.Value == nil {
							dbRow[cfg.DeletedBy] = nil
						} else {
							dbRow[cfg.DeletedBy] = *plan.DeletedBy.Value
						}
					}
					if !isCustom {
						triggerDeletedBy = dbRow["deleted_by"]
					}
					existsInDB = false
					dbRow = nil

				default:
					t.Fatalf("unknown op %q", op)
				}

				if state.IsUserstamping() != exp.IsUserstamping {
					t.Fatalf("step %d (%s): is_userstamping=%v want %v", stepIdx-1, op, state.IsUserstamping(), exp.IsUserstamping)
				}
				if existsInDB != exp.ExistsInDB {
					t.Fatalf("step %d (%s): exists_in_db=%v want %v", stepIdx-1, op, existsInDB, exp.ExistsInDB)
				}
				if trashed != exp.Trashed {
					t.Fatalf("step %d (%s): trashed=%v want %v", stepIdx-1, op, trashed, exp.Trashed)
				}
				if op == "force_delete" {
					if !equalJSONScalar(triggerDeletedBy, exp.TriggerDeletedBy) {
						t.Fatalf("step %d (%s): trigger_deleted_by=%v want %v", stepIdx-1, op, triggerDeletedBy, exp.TriggerDeletedBy)
					}
				}
				gotMem := snapshotMemory()
				if !equalJSONMap(gotMem, exp.Memory) {
					t.Fatalf("step %d (%s): memory=%v want %v", stepIdx-1, op, gotMem, exp.Memory)
				}
				if exp.DB == nil {
					if dbRow != nil {
						t.Fatalf("step %d (%s): db=%v want nil", stepIdx-1, op, dbRow)
					}
				} else if !equalJSONMap(dbRow, exp.DB) {
					t.Fatalf("step %d (%s): db=%v want %v", stepIdx-1, op, dbRow, exp.DB)
				}
			}

			if stepIdx != len(out.Steps) {
				t.Fatalf("ran %d steps, fixture had %d", stepIdx, len(out.Steps))
			}
		})
	}
}

func TestLifecycleFixturesMatchPHP(t *testing.T) {
	runLifecycleGroup(t, "lifecycle.json")
}

func TestColumnsAndResolverFixturesMatchPHP(t *testing.T) {
	runLifecycleGroup(t, "columns-and-resolver.json")
}

func TestQueryScopePlansMatchPHP(t *testing.T) {
	f := loadFixtureFile(t, "query-scope.json")
	type queryAction struct {
		Op       string `json:"op"`
		Scope    string `json:"scope"`
		Auth     any    `json:"auth"`
		Resolver any    `json:"resolver"`
		HasRes   bool
		WhereBar string `json:"where_bar"`
		SetBar   string `json:"set_bar"`
	}
	type queryOut struct {
		Affected    int              `json:"affected"`
		Rows        []map[string]any `json:"rows"`
		DeleteAudit []map[string]any `json:"delete_audit"`
	}

	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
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

			cfg, softDeletes := modelSpecForFixture(t, rawIn.Model)
			allCols := []string{"created_by", "updated_by", "deleted_by", "alt_created_by", "alt_updated_by", "alt_deleted_by"}

			var rows []map[string]any
			for idx, rawSeed := range rawIn.Seed {
				var m map[string]any
				if err := json.Unmarshal(rawSeed, &m); err != nil {
					t.Fatalf("unmarshal seed: %v", err)
				}
				state := userstamps.StampState[string]{Columns: cfg, SoftDeletes: softDeletes}
				seedAuth := jsonToStringPtr(m["auth"])
				if _, err := state.ApplyCreating(func() (*string, error) { return seedAuth, nil }); err != nil {
					t.Fatalf("seed create: %v", err)
				}
				trashed := false
				if sd, hasSD := m["soft_delete_as"]; hasSD {
					sdAuth := jsonToStringPtr(sd)
					if _, err := state.ApplyDeleting(func() (*string, error) { return sdAuth, nil }); err != nil {
						t.Fatalf("seed delete: %v", err)
					}
					trashed = true
				}
				row := map[string]any{
					"id":      float64(idx + 1),
					"bar":     m["bar"].(string),
					"trashed": trashed,
				}
				for _, col := range allCols {
					row[col] = nil
				}
				if state.CreatedBy != nil && cfg.CreatedBy != "" {
					row[cfg.CreatedBy] = *state.CreatedBy
				}
				if state.UpdatedBy != nil && cfg.UpdatedBy != "" {
					row[cfg.UpdatedBy] = *state.UpdatedBy
				}
				if state.DeletedBy != nil && cfg.DeletedBy != "" {
					row[cfg.DeletedBy] = *state.DeletedBy
				}
				rows = append(rows, row)
			}

			var actionMap map[string]any
			if err := json.Unmarshal(rawIn.Action, &actionMap); err != nil {
				t.Fatalf("unmarshal action: %v", err)
			}
			var act queryAction
			if err := json.Unmarshal(rawIn.Action, &act); err != nil {
				t.Fatalf("unmarshal action struct: %v", err)
			}
			_, act.HasRes = actionMap["resolver"]

			resolve := func() (*string, error) {
				if act.HasRes {
					return jsonToStringPtr(act.Resolver), nil
				}
				return jsonToStringPtr(act.Auth), nil
			}
			scope := act.Scope
			if scope == "" {
				scope = "default"
			}
			matches := func(row map[string]any) bool {
				if row["bar"].(string) != act.WhereBar {
					return false
				}
				if softDeletes {
					tr := row["trashed"].(bool)
					switch scope {
					case "default":
						return !tr
					case "only_trashed":
						return tr
					case "with_trashed":
						return true
					}
				}
				return true
			}

			affected := 0
			var audit []map[string]any
			switch act.Op {
			case "update_with_userstamps":
				plan, err := userstamps.OnBulkUpdate(true, cfg, resolve)
				if err != nil {
					t.Fatalf("OnBulkUpdate: %v", err)
				}
				for _, row := range rows {
					if !matches(row) {
						continue
					}
					affected++
					row["bar"] = act.SetBar
					if plan.Set && plan.Value != nil {
						row[plan.Column] = *plan.Value
					}
				}
			case "delete_with_userstamps":
				plan, err := userstamps.OnBulkDelete(true, cfg, resolve)
				if err != nil {
					t.Fatalf("OnBulkDelete: %v", err)
				}
				var kept []map[string]any
				for _, row := range rows {
					if !matches(row) {
						kept = append(kept, row)
						continue
					}
					affected++
					if plan.Set && plan.Value != nil {
						row[plan.Column] = *plan.Value
					}
					if softDeletes {
						row["trashed"] = true
						kept = append(kept, row)
					} else {
						audit = append(audit, map[string]any{
							"row_id":     row["id"],
							"deleted_by": row["deleted_by"],
						})
					}
				}
				rows = kept
			default:
				t.Fatalf("unknown query op %q", act.Op)
			}

			if affected != out.Affected {
				t.Fatalf("affected=%d want %d", affected, out.Affected)
			}
			if len(rows) != len(out.Rows) {
				t.Fatalf("row count=%d want %d", len(rows), len(out.Rows))
			}
			for i := range rows {
				if !equalJSONMap(rows[i], out.Rows[i]) {
					t.Fatalf("row %d: got %v want %v", i, rows[i], out.Rows[i])
				}
			}
			if len(audit) != len(out.DeleteAudit) {
				t.Fatalf("audit count=%d want %d", len(audit), len(out.DeleteAudit))
			}
			for i := range audit {
				if !equalJSONMap(audit[i], out.DeleteAudit[i]) {
					t.Fatalf("audit %d: got %v want %v", i, audit[i], out.DeleteAudit[i])
				}
			}
		})
	}
}

func TestMigrationSpecsMatchPHP(t *testing.T) {
	f := loadFixtureFile(t, "migrations.json")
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

	cfg := userstamps.DefaultColumns()
	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			var in migIn
			if err := json.Unmarshal(c.In, &in); err != nil {
				t.Fatalf("unmarshal in: %v", err)
			}
			var out migOut
			if err := json.Unmarshal(c.Out, &out); err != nil {
				t.Fatalf("unmarshal out: %v", err)
			}

			var cols []migCol
			applyOps := func(ops []userstamps.MigrationOp, err error) {
				if err != nil {
					t.Fatalf("migration ops error: %v", err)
				}
				for _, op := range ops {
					if err := op.Validate(); err != nil {
						t.Fatalf("op.Validate: %v", err)
					}
					switch op.Kind {
					case userstamps.OpAddColumn:
						cols = append(cols, migCol{
							Name:     op.Column.Name,
							Type:     op.Column.Kind.SQLiteType(),
							Nullable: op.Column.Nullable,
						})
					case userstamps.OpDropColumn:
						var next []migCol
						for _, existing := range cols {
							if existing.Name != op.Column.Name {
								next = append(next, existing)
							}
						}
						cols = next
					}
				}
			}

			for _, op := range in.Create {
				switch op {
				case "id":
					cols = append(cols, migCol{Name: "id", Type: "integer", Nullable: false})
				case "uuid_id":
					cols = append(cols, migCol{Name: "id", Type: "varchar", Nullable: false})
				case "userstamps":
					applyOps(userstamps.MigrationUserstamps(cfg))
				case "userstampSoftDeletes":
					applyOps(userstamps.MigrationUserstampSoftDeletes(cfg))
				case "userstampsUuid":
					applyOps(userstamps.MigrationUserstampsUUID(cfg))
				case "userstampsUuidSoftDeletes":
					applyOps(userstamps.MigrationUserstampsUUIDSoftDeletes(cfg))
				default:
					t.Fatalf("unknown create op %q", op)
				}
			}
			for _, op := range in.Alter {
				switch op {
				case "dropUserstamps":
					applyOps(userstamps.MigrationDropUserstamps(cfg))
				case "dropUserstampSoftDeletes":
					applyOps(userstamps.MigrationDropUserstampSoftDeletes(cfg))
				case "dropUserstampsUuid":
					applyOps(userstamps.MigrationDropUserstampsUUID(cfg))
				case "dropUserstampsUuidSoftDeletes":
					applyOps(userstamps.MigrationDropUserstampsUUIDSoftDeletes(cfg))
				default:
					t.Fatalf("unknown alter op %q", op)
				}
			}

			if !reflect.DeepEqual(cols, out.Columns) {
				t.Fatalf("columns = %+v, want %+v", cols, out.Columns)
			}
		})
	}
}

func jsonToStringPtr(v any) *string {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case string:
		return &x
	case float64:
		s := json.Number(trimFloatInt(x)).String()
		return &s
	default:
		b, _ := json.Marshal(x)
		s := string(b)
		return &s
	}
}

func trimFloatInt(f float64) string {
	b, _ := json.Marshal(int64(f))
	return string(b)
}

func equalJSONScalar(got, want any) bool {
	if got == nil && want == nil {
		return true
	}
	if got == nil || want == nil {
		return false
	}
	switch w := want.(type) {
	case bool:
		g, ok := got.(bool)
		return ok && g == w
	case string:
		g, ok := got.(string)
		return ok && g == w
	case float64:
		if gs, ok := got.(string); ok {
			return gs == trimFloatInt(w)
		}
		if gf, ok := got.(float64); ok {
			return gf == w
		}
		return false
	default:
		return reflect.DeepEqual(got, want)
	}
}

func equalJSONMap(got, want map[string]any) bool {
	if len(got) != len(want) {
		return false
	}
	for k, wv := range want {
		gv, ok := got[k]
		if !ok || !equalJSONScalar(gv, wv) {
			return false
		}
	}
	return true
}
