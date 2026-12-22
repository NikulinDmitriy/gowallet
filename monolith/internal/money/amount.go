package money

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Amount stores non-negative DECIMAL(15,2) values as cents.
type Amount int64

const MaxAmount Amount = 999_999_999_999_999

var errInvalidAmount = errors.New("expected a non-negative decimal with at most two fractional digits")

func parse(s string) (Amount, error) {
	whole, fraction, hasPoint := strings.Cut(s, ".")
	if len(whole) > 13 || len(fraction) > 2 || (hasPoint && fraction == "") {
		return 0, errInvalidAmount
	}
	units, err := strconv.ParseUint(whole, 10, 64)
	if err != nil {
		return 0, errInvalidAmount
	}
	cents, err := strconv.ParseUint((fraction + "00")[:2], 10, 8)
	if err != nil {
		return 0, errInvalidAmount
	}
	return Amount(units*100 + cents), nil
}

func (a *Amount) UnmarshalJSON(data []byte) error {
	value, err := parse(string(data))
	if err != nil {
		return err
	}
	*a = value
	return nil
}

func (a Amount) String() string {
	return fmt.Sprintf("%d.%02d", a/100, a%100)
}

func (a Amount) MarshalJSON() ([]byte, error) {
	return []byte(a.String()), nil
}

func (a Amount) Value() (driver.Value, error) {
	if a < 0 || a > MaxAmount {
		return nil, errInvalidAmount
	}
	return a.String(), nil
}

func (a *Amount) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("cannot scan %T into Amount", src)
	}
	value, err := parse(s)
	if err != nil {
		return err
	}
	*a = value
	return nil
}
