// Provenance: ported from src/Userstamps.php and src/UserstampsServiceProvider.php
// in wildside/userstamps 4.0.0 (MIT).

package laraveluserstamps

import (
	"context"
	"strings"

	"go.laravel.com"

	"github.com/bowerbird-si/laravel-go-userstamps"
)

// Option configures a [Package] or [Service].
type Option func(*serviceConfig)

type serviceConfig struct {
	resolver Resolver
	columns  *userstamps.ColumnConfig
}

// WithAppResolver configures an application-wide custom user ID resolver on the
// registered [*Service]. When set, it overrides go.laravel.com/auth.ID(ctx) for
// every operation running in that application unless overridden or cleared on
// ctx with [WithResolver], [ActingAs], [AsGuest], or [ClearResolver].
//
// PHP equivalent: Mattiverse\Userstamps\Userstamps::resolveUsing($callback).
func WithAppResolver(fn Resolver) Option {
	return func(cfg *serviceConfig) {
		cfg.resolver = fn
	}
}

// WithDefaultColumns overrides the fallback [userstamps.ColumnConfig] used for
// models that do not implement [ColumnConfigurer].
func WithDefaultColumns(columns userstamps.ColumnConfig) Option {
	return func(cfg *serviceConfig) {
		c := columns
		cfg.columns = &c
	}
}

// Package installs userstamps services in a Laravel for Go application via
// laravel.Options.Packages.
//
// Package is safe to reuse across parallel test applications because Register
// creates an isolated [*Service] per application.
//
// PHP equivalent: Mattiverse\Userstamps\UserstampsServiceProvider.
type Package struct {
	opts []Option
}

// New returns a userstamps [laravel.Package].
func New(opts ...Option) *Package {
	copied := make([]Option, len(opts))
	copy(copied, opts)
	return &Package{opts: copied}
}

// Register validates options and registers an isolated [*Service] on app.
func (p *Package) Register(app *laravel.Registrar) error {
	svc, err := NewService(p.opts...)
	if err != nil {
		return err
	}
	app.Services(svc)
	return nil
}

// Service holds application-scoped userstamps configuration (custom resolver
// and default column names). Retrieve it from any request, job, command, or
// application context with [From].
type Service struct {
	resolver Resolver
	columns  userstamps.ColumnConfig
}

// NewService constructs a standalone [*Service] without booting a Laravel
// application. Bind it to a context with [WithService].
func NewService(opts ...Option) (*Service, error) {
	var cfg serviceConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	cols := userstamps.DefaultColumns()
	if cfg.columns != nil {
		if err := cfg.columns.Validate(); err != nil {
			return nil, err
		}
		cols = *cfg.columns
	}
	return &Service{
		resolver: cfg.resolver,
		columns:  cols,
	}, nil
}

// Columns returns the service's default [userstamps.ColumnConfig].
func (s *Service) Columns() userstamps.ColumnConfig {
	if s == nil {
		return userstamps.DefaultColumns()
	}
	return s.columns
}

// Resolver returns the service's configured custom user ID resolver, or nil
// when using go.laravel.com/auth.ID(ctx).
func (s *Service) Resolver() Resolver {
	if s == nil {
		return nil
	}
	return s.resolver
}

// From returns the [*Service] registered on ctx's Laravel application.
//
// Like [laravel.ServicesOf], From panics when ctx does not carry an application
// scope or when [New] was not installed in laravel.Options.Packages.
func From(ctx context.Context) *Service {
	if svc, ok := ctx.Value(serviceKey{}).(*Service); ok && svc != nil {
		return svc
	}
	return laravel.ServicesOf[*Service](ctx)
}

// WithService returns a copy of ctx bound to svc, useful for standalone
// database tests that do not boot a full laravel.App.
func WithService(ctx context.Context, svc *Service) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, serviceKey{}, svc)
}

type serviceKey struct{}

// lookupService returns the active *Service from ctx if present, or nil when
// ctx has no application scope or no userstamps package installed.
func lookupService(ctx context.Context) (svc *Service) {
	if ctx == nil {
		return nil
	}
	if s, ok := ctx.Value(serviceKey{}).(*Service); ok && s != nil {
		return s
	}
	defer func() {
		if r := recover(); r != nil {
			if msg, ok := r.(string); ok && (strings.HasPrefix(msg, "laravel:") || strings.HasPrefix(msg, "laravel.ServicesOf ")) {
				svc = nil
				return
			}
			panic(r)
		}
	}()
	return laravel.ServicesOf[*Service](ctx)
}
