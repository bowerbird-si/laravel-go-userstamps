// Provenance: ported from src/Listeners/Creating.php, Updating.php, Deleting.php,
// Restoring.php, and src/UserstampsScope.php in wildside/userstamps 4.0.0 (MIT).

package userstamps

// StampAssignment records a single column write planned by a lifecycle rule.
// When Set is true and Value is nil, the rule explicitly writes SQL NULL
// (overriding any database column default, matching PHP's Creating::handle).
type StampAssignment[ID comparable] struct {
	Set   bool
	Value *ID
}

// StampPlan describes the column mutations produced by a single lifecycle rule.
type StampPlan[ID comparable] struct {
	CreatedBy      StampAssignment[ID]
	UpdatedBy      StampAssignment[ID]
	DeletedBy      StampAssignment[ID]
	ClearDeletedBy bool
}

// HasChanges reports whether the plan writes or clears at least one stamp column.
func (p StampPlan[ID]) HasChanges() bool {
	return p.CreatedBy.Set || p.UpdatedBy.Set || p.DeletedBy.Set || p.ClearDeletedBy
}

// StampState models the framework-free userstamping state of a single record.
//
// Zero-value Control defaults to userstamping enabled. Use NewStampState to
// initialize Columns to DefaultColumns.
type StampState[ID comparable] struct {
	Control
	Columns     ColumnConfig
	SoftDeletes bool
	CreatedBy   *ID
	UpdatedBy   *ID
	DeletedBy   *ID
}

// NewStampState returns a StampState configured with DefaultColumns,
// softDeletes, and userstamping enabled.
func NewStampState[ID comparable](softDeletes bool) StampState[ID] {
	return StampState[ID]{
		Columns:     DefaultColumns(),
		SoftDeletes: softDeletes,
	}
}

// UsingSoftDeletes reports whether soft-delete stamping is enabled for this
// record.
//
// PHP equivalent: Userstamps::usingSoftDeletes().
func (s *StampState[ID]) UsingSoftDeletes() bool {
	return s != nil && s.SoftDeletes
}

// ApplyCreating evaluates OnCreating and applies the resulting assignments to s.
func (s *StampState[ID]) ApplyCreating(resolve func() (*ID, error)) (StampPlan[ID], error) {
	plan, err := OnCreating(s, resolve)
	if err != nil {
		return StampPlan[ID]{}, err
	}
	s.applyPlan(plan)
	return plan, nil
}

// ApplyUpdating evaluates OnUpdating and applies the resulting assignments to s.
func (s *StampState[ID]) ApplyUpdating(resolve func() (*ID, error)) (StampPlan[ID], error) {
	plan, err := OnUpdating(s, resolve)
	if err != nil {
		return StampPlan[ID]{}, err
	}
	s.applyPlan(plan)
	return plan, nil
}

// ApplyDeleting evaluates OnDeleting and applies the resulting assignments to s.
func (s *StampState[ID]) ApplyDeleting(resolve func() (*ID, error)) (StampPlan[ID], error) {
	plan, err := OnDeleting(s, resolve)
	if err != nil {
		return StampPlan[ID]{}, err
	}
	s.applyPlan(plan)
	return plan, nil
}

// ApplyRestoring evaluates OnRestoring and applies the resulting assignments to s.
func (s *StampState[ID]) ApplyRestoring(trashed bool, resolve func() (*ID, error)) (StampPlan[ID], error) {
	plan, err := OnRestoring(s, trashed, resolve)
	if err != nil {
		return StampPlan[ID]{}, err
	}
	s.applyPlan(plan)
	return plan, nil
}

func (s *StampState[ID]) applyPlan(plan StampPlan[ID]) {
	if plan.CreatedBy.Set {
		s.CreatedBy = clonePtr(plan.CreatedBy.Value)
	}
	if plan.UpdatedBy.Set {
		s.UpdatedBy = clonePtr(plan.UpdatedBy.Value)
	}
	if plan.ClearDeletedBy {
		s.DeletedBy = nil
	} else if plan.DeletedBy.Set {
		s.DeletedBy = clonePtr(plan.DeletedBy.Value)
	}
}

// OnCreating computes the stamp assignments for creating a record.
//
// Matching wildside/userstamps Creating::handle:
//   - If userstamping is stopped or CreatedBy column is disabled (""), it is a
//     no-op (UpdatedBy is also not stamped when CreatedBy is disabled).
//   - Unfilled CreatedBy (nil) is assigned the resolved actor (or explicit nil
//     when unauthenticated, overriding any SQL column default).
//   - If UpdatedBy column is enabled and unfilled (nil), it is also assigned the
//     resolved actor (or explicit nil when unauthenticated).
//   - Explicit non-nil CreatedBy and UpdatedBy values are preserved.
//   - resolve is invoked at most once, and zero times when all enabled creation
//     stamps are already populated.
//
// PHP equivalent: Mattiverse\Userstamps\Listeners\Creating::handle().
func OnCreating[ID comparable](state *StampState[ID], resolve func() (*ID, error)) (StampPlan[ID], error) {
	if state == nil {
		return StampPlan[ID]{}, ErrNilState
	}
	if err := state.Columns.Validate(); err != nil {
		return StampPlan[ID]{}, err
	}
	if !state.IsUserstamping() || state.Columns.CreatedBy == "" {
		return StampPlan[ID]{}, nil
	}

	needCreated := state.CreatedBy == nil
	needUpdated := state.Columns.UpdatedBy != "" && state.UpdatedBy == nil
	if !needCreated && !needUpdated {
		return StampPlan[ID]{}, nil
	}

	var actor *ID
	if resolve != nil {
		var err error
		actor, err = resolve()
		if err != nil {
			return StampPlan[ID]{}, err
		}
	}

	var plan StampPlan[ID]
	if needCreated {
		plan.CreatedBy = StampAssignment[ID]{Set: true, Value: clonePtr(actor)}
	}
	if needUpdated {
		plan.UpdatedBy = StampAssignment[ID]{Set: true, Value: clonePtr(actor)}
	}
	return plan, nil
}

// OnUpdating computes the stamp assignments for updating an existing record.
//
// Matching wildside/userstamps Updating::handle:
//   - If userstamping is stopped or UpdatedBy column is disabled (""), it is a
//     no-op.
//   - resolve is invoked at most once. When the resolved actor is nil
//     (unauthenticated), UpdatedBy is preserved unchanged.
//   - CreatedBy is never modified.
//
// PHP equivalent: Mattiverse\Userstamps\Listeners\Updating::handle().
func OnUpdating[ID comparable](state *StampState[ID], resolve func() (*ID, error)) (StampPlan[ID], error) {
	if state == nil {
		return StampPlan[ID]{}, ErrNilState
	}
	if err := state.Columns.Validate(); err != nil {
		return StampPlan[ID]{}, err
	}
	if !state.IsUserstamping() || state.Columns.UpdatedBy == "" {
		return StampPlan[ID]{}, nil
	}
	if resolve == nil {
		return StampPlan[ID]{}, nil
	}

	actor, err := resolve()
	if err != nil {
		return StampPlan[ID]{}, err
	}
	if actor == nil {
		return StampPlan[ID]{}, nil
	}

	return StampPlan[ID]{
		UpdatedBy: StampAssignment[ID]{Set: true, Value: clonePtr(actor)},
	}, nil
}

// OnDeleting computes the stamp assignments for deleting a soft-deleting record
// (both soft delete and pre-delete stamping during force delete).
//
// Matching wildside/userstamps Deleting::handle:
//   - Only runs when SoftDeletes is true (matches registerListeners).
//   - If userstamping is stopped or DeletedBy column is disabled (""), it is a
//     no-op.
//   - Preserves an explicit non-nil DeletedBy without invoking resolve.
//   - Never modifies UpdatedBy.
//
// PHP equivalent: Mattiverse\Userstamps\Listeners\Deleting::handle().
func OnDeleting[ID comparable](state *StampState[ID], resolve func() (*ID, error)) (StampPlan[ID], error) {
	if state == nil {
		return StampPlan[ID]{}, ErrNilState
	}
	if err := state.Columns.Validate(); err != nil {
		return StampPlan[ID]{}, err
	}
	if !state.SoftDeletes || !state.IsUserstamping() || state.Columns.DeletedBy == "" {
		return StampPlan[ID]{}, nil
	}
	if state.DeletedBy != nil {
		return StampPlan[ID]{}, nil
	}

	var actor *ID
	if resolve != nil {
		var err error
		actor, err = resolve()
		if err != nil {
			return StampPlan[ID]{}, err
		}
	}

	return StampPlan[ID]{
		DeletedBy: StampAssignment[ID]{Set: true, Value: clonePtr(actor)},
	}, nil
}

// OnRestoring computes the stamp assignments for restoring a soft-deleted
// record.
//
// Matching wildside/userstamps Restoring::handle combined with Eloquent's
// restore save:
//   - Only runs when SoftDeletes is true.
//   - When userstamping is enabled and DeletedBy column is enabled, clears
//     DeletedBy to nil (even when unauthenticated).
//   - When the record was trashed (or DeletedBy was non-nil and cleared),
//     userstamping is enabled, UpdatedBy column is enabled, and resolve returns
//     a non-nil actor, updates UpdatedBy to that actor.
//   - Restoring an already untrashed record whose DeletedBy is already nil is a
//     no-op and preserves UpdatedBy.
//
// PHP equivalent: Mattiverse\Userstamps\Listeners\Restoring::handle() + save.
func OnRestoring[ID comparable](state *StampState[ID], trashed bool, resolve func() (*ID, error)) (StampPlan[ID], error) {
	if state == nil {
		return StampPlan[ID]{}, ErrNilState
	}
	if err := state.Columns.Validate(); err != nil {
		return StampPlan[ID]{}, err
	}
	if !state.SoftDeletes {
		return StampPlan[ID]{}, nil
	}

	var plan StampPlan[ID]
	clearDeletedBy := state.IsUserstamping() && state.Columns.DeletedBy != ""
	if clearDeletedBy {
		plan.ClearDeletedBy = true
	}

	dirty := trashed || (clearDeletedBy && state.DeletedBy != nil)
	if dirty && state.IsUserstamping() && state.Columns.UpdatedBy != "" && resolve != nil {
		actor, err := resolve()
		if err != nil {
			return StampPlan[ID]{}, err
		}
		if actor != nil {
			plan.UpdatedBy = StampAssignment[ID]{Set: true, Value: clonePtr(actor)}
		}
	}

	return plan, nil
}

// BulkStampPlan describes the optional stamp column assignment for a bulk query
// update or delete operation.
type BulkStampPlan[ID comparable] struct {
	Set    bool
	Column string
	Value  *ID
}

// OnBulkUpdate computes the optional updated_by assignment for a bulk update.
//
// PHP equivalent: Mattiverse\Userstamps\UserstampsScope::updateWithUserstamps().
func OnBulkUpdate[ID comparable](stamping bool, cfg ColumnConfig, resolve func() (*ID, error)) (BulkStampPlan[ID], error) {
	if err := cfg.Validate(); err != nil {
		return BulkStampPlan[ID]{}, err
	}
	if !stamping || cfg.UpdatedBy == "" || resolve == nil {
		return BulkStampPlan[ID]{}, nil
	}
	actor, err := resolve()
	if err != nil {
		return BulkStampPlan[ID]{}, err
	}
	if actor == nil {
		return BulkStampPlan[ID]{}, nil
	}
	return BulkStampPlan[ID]{
		Set:    true,
		Column: cfg.UpdatedBy,
		Value:  clonePtr(actor),
	}, nil
}

// OnBulkDelete computes the optional deleted_by assignment for a bulk delete.
//
// PHP equivalent: Mattiverse\Userstamps\UserstampsScope::deleteWithUserstamps().
func OnBulkDelete[ID comparable](stamping bool, cfg ColumnConfig, resolve func() (*ID, error)) (BulkStampPlan[ID], error) {
	if err := cfg.Validate(); err != nil {
		return BulkStampPlan[ID]{}, err
	}
	if !stamping || cfg.DeletedBy == "" || resolve == nil {
		return BulkStampPlan[ID]{}, nil
	}
	actor, err := resolve()
	if err != nil {
		return BulkStampPlan[ID]{}, err
	}
	if actor == nil {
		return BulkStampPlan[ID]{}, nil
	}
	return BulkStampPlan[ID]{
		Set:    true,
		Column: cfg.DeletedBy,
		Value:  clonePtr(actor),
	}, nil
}

func clonePtr[ID comparable](p *ID) *ID {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
