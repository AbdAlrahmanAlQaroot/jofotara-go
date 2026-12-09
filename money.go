package jofotara

import (
	"fmt"
	"strconv"
	"strings"
)

type Amount int64

const scale = 1000

func ParseAmount(s string) (Amount, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("jofotara: empty amount")
	}
	neg := false
	if s[0] == '-' {
		neg = true
		s = s[1:]
	} else if s[0] == '+' {
		s = s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > 3 {
		return 0, fmt.Errorf("jofotara: amount %q has more than 3 decimal places", s)
	}
	frac += strings.Repeat("0", 3-len(frac))
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("jofotara: invalid amount %q", s)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("jofotara: invalid amount %q", s)
	}
	v := Amount(w*scale + f)
	if neg {
		v = -v
	}
	return v, nil
}

func MustAmount(s string) Amount {
	a, err := ParseAmount(s)
	if err != nil {
		panic(err)
	}
	return a
}

func (a Amount) String() string {
	v := int64(a)
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	return fmt.Sprintf("%s%d.%03d", sign, v/scale, v%scale)
}

func (a Amount) Mul(b Amount) Amount {
	return Amount(divRound(int64(a)*int64(b), scale))
}

func (a Amount) Percent(rate int64) Amount {
	return Amount(divRound(int64(a)*rate, 100))
}

func divRound(n, d int64) int64 {
	if n < 0 {
		return -divRound(-n, d)
	}
	return (n + d/2) / d
}
