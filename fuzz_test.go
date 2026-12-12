package userstamps_test

import (
	"errors"
	"testing"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

func FuzzValidateColumnName(f *testing.F) {
	seeds := []string{
		"created_by",
		"updated_by",
		"deleted_by",
		"_leading",
		"A1_b2",
		"",
		"1starts_with_digit",
		"bad-name",
		"bad name",
		"col; DROP TABLE users;--",
		"col\"quote",
		"col`backtick",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		err := userstamps.ValidateColumnName(name)
		if err == nil {
			if len(name) == 0 || len(name) > userstamps.MaxColumnNameLen {
				t.Fatalf("accepted out-of-range length %d for %q", len(name), name)
			}
			for i := range len(name) {
				ch := name[i]
				ok := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' || (i > 0 && ch >= '0' && ch <= '9')
				if !ok {
					t.Fatalf("accepted invalid byte %q at %d in %q", ch, i, name)
				}
			}
		} else if !errors.Is(err, userstamps.ErrInvalidColumnName) {
			t.Fatalf("expected ErrInvalidColumnName, got %v", err)
		}
	})
}
