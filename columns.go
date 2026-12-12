// Provenance: ported from src/Traits/Userstamps.php in wildside/userstamps 4.0.0 (MIT).

package userstamps

import "fmt"

const (
	// DefaultCreatedBy is the default column name for the creator user ID.
	//
	// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::getCreatedByColumn() default.
	DefaultCreatedBy = "created_by"

	// DefaultUpdatedBy is the default column name for the editor user ID.
	//
	// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::getUpdatedByColumn() default.
	DefaultUpdatedBy = "updated_by"

	// DefaultDeletedBy is the default column name for the destroyer user ID.
	//
	// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::getDeletedByColumn() default.
	DefaultDeletedBy = "deleted_by"

	// DefaultDeletedAt is the default soft-delete timestamp column name.
	DefaultDeletedAt = "deleted_at"

	// MaxColumnNameLen is the maximum byte length accepted by ValidateColumnName.
	MaxColumnNameLen = 64
)

// ColumnConfig describes the database column names used for created_by,
// updated_by, and deleted_by stamping. An empty string disables stamping for
// that column, matching PHP's null column constants (CREATED_BY = null,
// UPDATED_BY = null, DELETED_BY = null).
//
// PHP equivalent: CREATED_BY, UPDATED_BY, and DELETED_BY constants on
// Mattiverse\Userstamps\Traits\Userstamps.
type ColumnConfig struct {
	CreatedBy string
	UpdatedBy string
	DeletedBy string
}

// ColumnOption configures a ColumnConfig in NewColumns.
type ColumnOption func(*ColumnConfig)

// DefaultColumns returns the default userstamps column names: created_by,
// updated_by, and deleted_by.
//
// PHP equivalent: getCreatedByColumn(), getUpdatedByColumn(), and
// getDeletedByColumn() defaults (including deleted_by on standard models).
func DefaultColumns() ColumnConfig {
	return ColumnConfig{
		CreatedBy: DefaultCreatedBy,
		UpdatedBy: DefaultUpdatedBy,
		DeletedBy: DefaultDeletedBy,
	}
}

// DisabledColumns returns a ColumnConfig with all three stamp columns disabled.
func DisabledColumns() ColumnConfig {
	return ColumnConfig{}
}

// NewColumns constructs a ColumnConfig starting from DefaultColumns, applies
// opts in order, and validates every enabled column name and uniqueness.
func NewColumns(opts ...ColumnOption) (ColumnConfig, error) {
	cfg := DefaultColumns()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if err := cfg.Validate(); err != nil {
		return ColumnConfig{}, err
	}
	return cfg, nil
}

// WithCreatedBy sets a custom created_by column name. Passing an empty string
// disables created_by stamping (equivalent to WithoutCreatedBy).
func WithCreatedBy(name string) ColumnOption {
	return func(c *ColumnConfig) {
		c.CreatedBy = name
	}
}

// WithUpdatedBy sets a custom updated_by column name. Passing an empty string
// disables updated_by stamping (equivalent to WithoutUpdatedBy).
func WithUpdatedBy(name string) ColumnOption {
	return func(c *ColumnConfig) {
		c.UpdatedBy = name
	}
}

// WithDeletedBy sets a custom deleted_by column name. Passing an empty string
// disables deleted_by stamping (equivalent to WithoutDeletedBy).
func WithDeletedBy(name string) ColumnOption {
	return func(c *ColumnConfig) {
		c.DeletedBy = name
	}
}

// WithoutCreatedBy disables created_by stamping (PHP: const CREATED_BY = null).
func WithoutCreatedBy() ColumnOption {
	return func(c *ColumnConfig) {
		c.CreatedBy = ""
	}
}

// WithoutUpdatedBy disables updated_by stamping (PHP: const UPDATED_BY = null).
func WithoutUpdatedBy() ColumnOption {
	return func(c *ColumnConfig) {
		c.UpdatedBy = ""
	}
}

// WithoutDeletedBy disables deleted_by stamping (PHP: const DELETED_BY = null).
func WithoutDeletedBy() ColumnOption {
	return func(c *ColumnConfig) {
		c.DeletedBy = ""
	}
}

// Validate checks that every enabled (non-empty) column name in c satisfies
// ValidateColumnName and that no two enabled columns share the same name.
func (c ColumnConfig) Validate() error {
	seen := make(map[string]struct{}, 3)
	for _, col := range []string{c.CreatedBy, c.UpdatedBy, c.DeletedBy} {
		if col == "" {
			continue
		}
		if err := ValidateColumnName(col); err != nil {
			return err
		}
		if _, dup := seen[col]; dup {
			return fmt.Errorf("%w: %q", ErrDuplicateColumnName, col)
		}
		seen[col] = struct{}{}
	}
	return nil
}

// Enabled returns the non-empty column names in canonical order: created_by,
// updated_by, deleted_by.
func (c ColumnConfig) Enabled() []string {
	out := make([]string, 0, 3)
	if c.CreatedBy != "" {
		out = append(out, c.CreatedBy)
	}
	if c.UpdatedBy != "" {
		out = append(out, c.UpdatedBy)
	}
	if c.DeletedBy != "" {
		out = append(out, c.DeletedBy)
	}
	return out
}

// ValidateColumnName reports whether name is a valid ASCII SQL column
// identifier: 1..=MaxColumnNameLen bytes matching [A-Za-z_][A-Za-z0-9_]*.
func ValidateColumnName(name string) error {
	if len(name) == 0 || len(name) > MaxColumnNameLen {
		return fmt.Errorf("%w: %q", ErrInvalidColumnName, name)
	}
	for i := range len(name) {
		ch := name[i]
		isLetter := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isDigit := ch >= '0' && ch <= '9'
		isUnderscore := ch == '_'
		if i == 0 {
			if !isLetter && !isUnderscore {
				return fmt.Errorf("%w: %q", ErrInvalidColumnName, name)
			}
			continue
		}
		if !isLetter && !isDigit && !isUnderscore {
			return fmt.Errorf("%w: %q", ErrInvalidColumnName, name)
		}
	}
	return nil
}
