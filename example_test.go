package userstamps_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(userstamps.Version != "")
	// Output: true
}
