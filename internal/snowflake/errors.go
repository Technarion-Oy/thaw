// SPDX-License-Identifier: GPL-3.0-or-later

package snowflake

import (
	"errors"
	"strings"

	sf "github.com/snowflakedb/gosnowflake/v2"
)

// ErrCodeNoActiveWarehouse is Snowflake's numeric error code (000606, SQLSTATE
// 57P03) returned when a query requires compute but no warehouse is active in
// the current session.
const ErrCodeNoActiveWarehouse = 606

// ErrNoActiveWarehouse is returned (directly or wrapped) when Snowflake rejects
// a query with error 000606 (SQLSTATE 57P03) because no active warehouse is
// selected in the current session. Callers should check errors.Is(err,
// ErrNoActiveWarehouse) or IsNoActiveWarehouseError(err) rather than
// string-matching raw driver error text.
var ErrNoActiveWarehouse = errors.New("no active warehouse selected in the current session")

// noActiveWarehouseError pairs ErrNoActiveWarehouse with the underlying driver
// error so both errors.Is(err, ErrNoActiveWarehouse) and errors.As(err, &sfErr)
// succeed while Error() surfaces the clean sentinel text instead of raw driver
// formatting.
type noActiveWarehouseError struct {
	cause error
}

func (e *noActiveWarehouseError) Error() string {
	return ErrNoActiveWarehouse.Error()
}

func (e *noActiveWarehouseError) Unwrap() []error {
	if e.cause == nil {
		return []error{ErrNoActiveWarehouse}
	}
	return []error{ErrNoActiveWarehouse, e.cause}
}

// IsNoActiveWarehouseError reports whether err is (or wraps)
// ErrNoActiveWarehouse or a Snowflake 000606 (SQLSTATE 57P03) "no active
// warehouse" error.
func IsNoActiveWarehouseError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNoActiveWarehouse) {
		return true
	}
	var sfErr *sf.SnowflakeError
	if errors.As(err, &sfErr) {
		return sfErr.Number == ErrCodeNoActiveWarehouse
	}
	// Fallback for plain string errors (e.g. unwrapped text or test stubs).
	lower := strings.ToLower(err.Error())
	return (strings.Contains(lower, "000606") || strings.Contains(lower, "57p03")) &&
		strings.Contains(lower, "no active warehouse")
}

// MapSnowflakeError normalizes recognized Snowflake driver errors to Thaw's
// typed/sentinel errors (currently 000606 → ErrNoActiveWarehouse) while
// preserving the original cause in the unwrap chain. Non-matching errors and
// nil are returned unchanged; already-mapped errors are not double-wrapped.
func MapSnowflakeError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrNoActiveWarehouse) {
		return err
	}
	if IsNoActiveWarehouseError(err) {
		return &noActiveWarehouseError{cause: err}
	}
	return err
}

// IsPrivilegeError reports whether err reads as a Snowflake access-control
// failure (as opposed to a transient/network one). Callers use it to decide
// when an optional supplemental query may silently degrade instead of failing
// the request (e.g. the DESCRIBE USER merge in internal/objects). Keep the
// phrase list here — the single shared matcher — rather than re-deriving it
// at call sites.
func IsPrivilegeError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "insufficient privileges") ||
		strings.Contains(s, "not authorized") ||
		strings.Contains(s, "access control")
}
