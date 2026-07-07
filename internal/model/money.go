package model

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// FormatMXN renders centavos as a Mexican peso string, e.g. 1234567 -> "$12,345.67".
func FormatMXN(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	pesos := cents / 100
	centavos := cents % 100

	sign := ""
	if neg {
		sign = "-"
	}
	return fmt.Sprintf("%s$%s.%02d", sign, groupThousands(strconv.FormatInt(pesos, 10)), centavos)
}

// groupThousands inserts "," every three digits from the right of a non-negative digit string.
func groupThousands(digits string) string {
	n := len(digits)
	if n <= 3 {
		return digits
	}
	var b strings.Builder
	lead := n % 3
	if lead > 0 {
		b.WriteString(digits[:lead])
	}
	for i := lead; i < n; i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

// ParseMXN parses a peso amount such as "$12,345.67", "12345.67" or "12345" into centavos.
func ParseMXN(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("model: empty amount")
	}

	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	s = strings.TrimPrefix(s, "$")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("model: empty amount")
	}

	intPart, fracPart, hasFrac := strings.Cut(s, ".")
	if intPart == "" {
		intPart = "0"
	}
	pesos, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, errors.New("model: invalid amount: " + s)
	}

	centavos := int64(0)
	if hasFrac {
		if strings.Contains(fracPart, ".") {
			return 0, errors.New("model: invalid amount: " + s)
		}
		switch len(fracPart) {
		case 0:
			centavos = 0
		case 1:
			d, err := strconv.ParseInt(fracPart, 10, 64)
			if err != nil {
				return 0, errors.New("model: invalid amount: " + s)
			}
			centavos = d * 10
		default:
			d, err := strconv.ParseInt(fracPart[:2], 10, 64)
			if err != nil {
				return 0, errors.New("model: invalid amount: " + s)
			}
			centavos = d
		}
	}

	total := pesos*100 + centavos
	if neg {
		total = -total
	}
	return total, nil
}
