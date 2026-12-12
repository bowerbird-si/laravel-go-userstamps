package userstamps_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

func Example() {
	state := userstamps.NewStampState[int64](true)
	author := int64(1)
	editor := int64(2)

	_, _ = state.ApplyCreating(func() (*int64, error) { return &author, nil })
	_, _ = state.ApplyUpdating(func() (*int64, error) { return &editor, nil })
	_, _ = state.ApplyDeleting(func() (*int64, error) { return &editor, nil })

	fmt.Printf("created_by=%d updated_by=%d deleted_by=%d\n",
		*state.CreatedBy, *state.UpdatedBy, *state.DeletedBy)
	// Output: created_by=1 updated_by=2 deleted_by=2
}
