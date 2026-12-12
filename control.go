// Provenance: ported from src/Traits/Userstamps.php in wildside/userstamps 4.0.0 (MIT).

package userstamps

// Controller is implemented by models or state holders that support pausing and
// resuming userstamping per instance. Embedding [Control] implements Controller
// with zero-value defaults enabled.
//
// PHP equivalent: Mattiverse\Userstamps\Traits\Userstamps::isUserstamping(),
// stopUserstamping(), and startUserstamping().
type Controller interface {
	IsUserstamping() bool
	StopUserstamping()
	StartUserstamping()
}

// Control embeds per-instance userstamping control on any Go struct. Its zero
// value has userstamping enabled (IsUserstamping returns true).
//
// Because Control contains only an unexported field, database scanners (such as
// go.laravel.com/db and go.laravel.com/model) and encoding/json ignore it
// automatically, and two struct copies with the same primary key maintain
// independent stamping state just like PHP model instances. Like any plain Go
// model struct, concurrent writes to the same struct pointer require external
// synchronization.
//
// PHP equivalent: $userstamping, isUserstamping(), stopUserstamping(), and
// startUserstamping() on Mattiverse\Userstamps\Traits\Userstamps.
type Control struct {
	stopped bool
}

// IsUserstamping reports whether automatic userstamping is currently enabled
// on this instance.
//
// PHP equivalent: Userstamps::isUserstamping().
func (c Control) IsUserstamping() bool {
	return !c.stopped
}

// StopUserstamping pauses automatic userstamping on this instance until
// StartUserstamping is called.
//
// PHP equivalent: Userstamps::stopUserstamping().
func (c *Control) StopUserstamping() {
	c.stopped = true
}

// StartUserstamping resumes automatic userstamping on this instance.
//
// PHP equivalent: Userstamps::startUserstamping().
func (c *Control) StartUserstamping() {
	c.stopped = false
}
