# laravel-go-userstamps

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-userstamps/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-userstamps/actions/workflows/ci.yml) [![status: pre-release](https://img.shields.io/badge/status-pre--release-orange?style=flat)](#status-and-licence) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://github.com/bowerbird-si/laravel-go-userstamps/blob/main/docs/index.md) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2060%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE)
<!-- /kit:badges -->

Go port of [`wildside/userstamps`](https://github.com/mattiverse/Laravel-Userstamps): automatically maintain `created_by`, `updated_by`, and `deleted_by` columns on Laravel for Go models.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** in development, not released yet.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-userstamps
```

```go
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
```

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [wildside/userstamps](https://github.com/mattiverse/Laravel-Userstamps) 4.0.0 (commit `c8481e12b07d`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 38 | 34 | 4 | 0 | 60 | 2026-12-12 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-userstamps/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

None yet. Every deliberate difference is listed here, with its reason.

## Installation and configuration

See the [guide](https://github.com/bowerbird-si/laravel-go-userstamps/blob/main/docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-userstamps` | `go.laravel.com` v0.3.0 | v0.3.0 | v0.3.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
24 tests · 60 PHP fixtures · 1 fuzz target (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-userstamps`](https://github.com/bowerbird-si/laravel-rust-userstamps): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [wildside/userstamps](https://github.com/mattiverse/Laravel-Userstamps). Its licence notice is in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
