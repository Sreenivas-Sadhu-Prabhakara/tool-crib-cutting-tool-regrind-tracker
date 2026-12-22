// Package crib is the tool crib's logic: an append-only log of what happened,
// and the stock, custody, regrind and cost figures replayed from it.
package crib

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Money is an amount in paise or centavos. Size is a length in micrometres.
// Both travel as decimal text ("1250.50", "9.80"), so no float ever holds one.
type (
	Money int64
	Size  int64
)

const (
	maxMoney = Money(1_000_000_000) // 10,000,000.00 for one piece or one regrind
	maxSize  = Size(2_000_000)      // 2 m
	maxQty   = 100_000
)

// Commas are accepted only where a thousands (or lakh) separator can stand, so
// "1,25" is refused instead of being read as 125.
var (
	plainNumber   = regexp.MustCompile(`^\d{1,12}(\.\d+)?$`)
	groupedNumber = regexp.MustCompile(`^\d{1,3}(,\d{2,3})*,\d{3}(\.\d+)?$`)
)

func parseDecimal(s, what string, places int) (int64, error) {
	s = strings.TrimSpace(s)
	if groupedNumber.MatchString(s) {
		s = strings.ReplaceAll(s, ",", "")
	}
	if !plainNumber.MatchString(s) {
		return 0, fmt.Errorf("%s %q is not a plain number like 1250.50", what, s)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > places {
		return 0, fmt.Errorf("%s %q has more than %d decimal places", what, s, places)
	}
	return strconv.ParseInt(whole+frac+strings.Repeat("0", places-len(frac)), 10, 64)
}

// ParseMoney reads an amount with at most two decimals.
func ParseMoney(s string) (Money, error) {
	n, err := parseDecimal(s, "amount", 2)
	if err == nil && Money(n) > maxMoney {
		err = fmt.Errorf("amount %s is over the limit of %s", s, maxMoney)
	}
	return Money(n), err
}

func (m Money) String() string {
	sign := ""
	if m < 0 {
		sign, m = "-", -m
	}
	return fmt.Sprintf("%s%d.%02d", sign, m/100, m%100)
}

func (m Money) MarshalJSON() ([]byte, error) { return json.Marshal(m.String()) }

func (m *Money) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("an amount must be text like \"1250.50\"")
	}
	v, err := ParseMoney(s)
	*m = v
	return err
}

// ParseSize reads millimetres with at most three decimals.
func ParseSize(s string) (Size, error) {
	n, err := parseDecimal(s, "size", 3)
	if err == nil && (n == 0 || Size(n) > maxSize) {
		err = fmt.Errorf("size %s mm is not between 0.001 and %s mm", s, maxSize)
	}
	return Size(n), err
}

func (z Size) String() string {
	return strings.TrimSuffix(fmt.Sprintf("%d.%03d", z/1000, z%1000), "0")
}

func (z Size) MarshalJSON() ([]byte, error) { return json.Marshal(z.String()) }

func (z *Size) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("a size must be text like \"9.80\"")
	}
	v, err := ParseSize(s)
	*z = v
	return err
}

// per divides an amount by a count, half a paisa or centavo rounding up.
func per(total Money, n int) *Money {
	if n <= 0 {
		return nil
	}
	m := (2*total + Money(n)) / Money(2*n)
	return &m
}

const dateLayout = "2006-01-02"

func checkDate(on, today string) error {
	t, err := time.Parse(dateLayout, on)
	if err != nil {
		return fmt.Errorf("%q is not a date in the form YYYY-MM-DD", on)
	}
	if on > today {
		return fmt.Errorf("%s is in the future; the log only takes what has already happened", on)
	}
	if t.Year() < 2000 {
		return fmt.Errorf("check the year in %s", on)
	}
	return nil
}

// daysSince counts whole days between two stored dates.
func daysSince(from, to string) int {
	a, errA := time.Parse(dateLayout, from)
	b, errB := time.Parse(dateLayout, to)
	if errA != nil || errB != nil {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}
