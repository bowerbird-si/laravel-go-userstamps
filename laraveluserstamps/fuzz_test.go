package laraveluserstamps

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

func FuzzConvertUserID(f *testing.F) {
	seeds := []string{
		"",
		"0",
		"1",
		"-1",
		"42",
		"127",
		"128",
		"-128",
		"-129",
		"9223372036854775807",
		"9223372036854775808",
		"18446744073709551615",
		"18446744073709551616",
		"not-a-number",
		"42abc",
		" 42 ",
		"01900000-0000-7000-8000-000000000001",
		"01900000-0000-7000-8000-00000000000g",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	targets := []reflect.Type{
		reflect.TypeFor[*int64](),
		reflect.TypeFor[*int8](),
		reflect.TypeFor[*uint64](),
		reflect.TypeFor[*string](),
		reflect.TypeFor[*uuid.UUID](),
	}

	f.Fuzz(func(t *testing.T, input string) {
		for _, target := range targets {
			v, ok, err := convertUserID(input, target)
			if input == "" {
				if err != nil || ok {
					t.Fatalf("empty input to %s: got ok=%v err=%v, want ok=false err=nil", target, ok, err)
				}
				continue
			}
			if err != nil {
				if !errors.Is(err, userstamps.ErrInvalidUserID) {
					t.Fatalf("input %q to %s: expected ErrInvalidUserID, got %v", input, target, err)
				}
				continue
			}
			if !ok || !v.IsValid() || v.Type() != target || v.IsNil() {
				t.Fatalf("input %q to %s: invalid converted value ok=%v type=%v", input, target, ok, v.Type())
			}
		}
	})
}
