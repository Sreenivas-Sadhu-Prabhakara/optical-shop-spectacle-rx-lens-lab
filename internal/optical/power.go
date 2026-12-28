// Package optical holds the pure logic of the spectacle Rx and lens-lab order
// manager: reading a prescription off a slip without losing a sign, checking a
// lab order is complete for the lens it asks for, replaying a job's status log,
// and working out a warranty. Nothing here touches a file or the network.
package optical

import (
	"fmt"
	"strconv"
	"strings"
)

// Power is a lens power in hundredths of a dioptre: -225 is -2.25 D. Integers,
// so +2.00 plus -0.75 is exactly +1.25 and never 1.2499999.
type Power int

// Step is the smallest power step this tool accepts: a quarter dioptre.
const Step Power = 25

// ParsePower reads a power the way it is written on a slip: "-2.25", "+0.50",
// "plano", "pl", "0". It returns present=false for an empty field.
//
// A non-zero power with no sign is refused. An unsigned "2.25" is how a minus
// lens gets made plus, so the tool makes the person say which one they mean.
func ParsePower(raw string) (p Power, present bool, err error) {
	s := strings.TrimSpace(raw)
	s = strings.NewReplacer("−", "-", "–", "-", " ", "").Replace(s) // unicode minus and en dash, as pasted
	s = strings.TrimSuffix(strings.TrimSuffix(s, "D"), "d")
	if s == "" {
		return 0, false, nil
	}
	switch strings.ToLower(s) {
	case "pl", "plano", "pln", "0", "0.0", "0.00", "+0.00", "-0.00", "+0", "-0":
		return 0, true, nil
	}
	sign := 0
	switch s[0] {
	case '+':
		sign = 1
		s = s[1:]
	case '-':
		sign = -1
		s = s[1:]
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if !digits(whole) || (hasDot && (frac == "" || !digits(frac))) || len(frac) > 2 {
		return 0, true, fmt.Errorf("%q is not a power: write it like -2.25 or +0.50", strings.TrimSpace(raw))
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, err1 := strconv.Atoi(whole)
	f, err2 := strconv.Atoi(frac)
	if err1 != nil || err2 != nil || w > 99 {
		return 0, true, fmt.Errorf("%q is not a power this tool can read", strings.TrimSpace(raw))
	}
	value := Power(w*100 + f)
	if value == 0 {
		return 0, true, nil
	}
	if sign == 0 {
		return 0, true, fmt.Errorf("%q has no sign: write +%s or -%s, an unsigned power is how a minus lens gets made plus", strings.TrimSpace(raw), strings.TrimSpace(raw), strings.TrimSpace(raw))
	}
	if value%Step != 0 {
		return 0, true, fmt.Errorf("%q is not in quarter-dioptre steps (0.25, 0.50, 0.75 …)", strings.TrimSpace(raw))
	}
	return Power(sign) * value, true, nil
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// String writes a power with its sign and two decimals: +1.25, -0.50, +0.00.
func (p Power) String() string {
	sign := "+"
	v := int(p)
	if v < 0 {
		sign = "-"
		v = -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// Sphere writes a sphere power, using "plano" for zero as slips do.
func (p Power) Sphere() string {
	if p == 0 {
		return "plano"
	}
	return p.String()
}

// ParseAxis reads a cylinder axis in whole degrees, 1 to 180. A leading "x"
// and a trailing degree sign are accepted. Zero is refused rather than turned
// into 180 silently: they are the same meridian, but the person should write it.
func ParseAxis(raw string) (axis int, present bool, err error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "x"), "X")
	s = strings.TrimSuffix(strings.TrimSpace(s), "°")
	if s == "" {
		return 0, false, nil
	}
	if !digits(s) {
		return 0, true, fmt.Errorf("axis %q is not a whole number of degrees", strings.TrimSpace(raw))
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, true, fmt.Errorf("axis %q is not a whole number of degrees", strings.TrimSpace(raw))
	}
	if n == 0 {
		return 0, true, fmt.Errorf("axis 0: write 180, it is the same meridian and labs read 180")
	}
	if n < 1 || n > 180 {
		return 0, true, fmt.Errorf("axis %d is outside 1 to 180", n)
	}
	return n, true, nil
}

// ParseMM reads a length in millimetres to the nearest half millimetre and
// returns it in tenths of a millimetre: "64" is 640, "31.5" is 315.
func ParseMM(raw string) (tenths int, present bool, err error) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "mm"))
	if s == "" {
		return 0, false, nil
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if !digits(whole) || (hasDot && (len(frac) != 1 || !digits(frac))) {
		return 0, true, fmt.Errorf("%q is not a length in millimetres: write it like 64 or 31.5", strings.TrimSpace(raw))
	}
	w, _ := strconv.Atoi(whole)
	f := 0
	if hasDot {
		f, _ = strconv.Atoi(frac)
	}
	if w > 999 {
		return 0, true, fmt.Errorf("%q is far too long for a spectacle measurement", strings.TrimSpace(raw))
	}
	v := w*10 + f
	if v%5 != 0 {
		return 0, true, fmt.Errorf("%q: measure to the nearest half millimetre", strings.TrimSpace(raw))
	}
	return v, true, nil
}

// MM writes tenths of a millimetre as millimetres: 640 is "64.0".
func MM(tenths int) string { return fmt.Sprintf("%d.%d", tenths/10, tenths%10) }
