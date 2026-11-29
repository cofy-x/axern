// Package resourcequantity parses the resource quantities accepted by Axern clients.
package resourcequantity

import (
	"errors"
	"math/big"
	"strings"
)

// ErrNegative indicates a quantity with a negative sign.
var ErrNegative = errors.New("must be non-negative")

// ParseCPU converts cores or milli-CPU to whole milli-CPU. An empty input yields zero.
func ParseCPU(input string) (int64, error) {
	value := strings.TrimSpace(input)
	if value == "" {
		return 0, nil
	}
	if strings.HasPrefix(value, "-") {
		return 0, ErrNegative
	}
	if strings.HasSuffix(value, "m") {
		return scaledDecimal(strings.TrimSuffix(value, "m"), 1)
	}
	return scaledDecimal(value, 1000)
}

// ParseBytes converts a decimal or binary byte quantity to whole bytes. An empty input yields zero.
func ParseBytes(input string) (int64, error) {
	value := strings.TrimSpace(input)
	if value == "" {
		return 0, nil
	}
	if strings.HasPrefix(value, "-") {
		return 0, ErrNegative
	}
	number, factor := splitMemoryQuantity(value)
	return scaledDecimal(number, factor)
}

func splitMemoryQuantity(value string) (string, int64) {
	units := []struct {
		suffix string
		factor int64
	}{
		{suffix: "tib", factor: 1024 * 1024 * 1024 * 1024},
		{suffix: "gib", factor: 1024 * 1024 * 1024},
		{suffix: "mib", factor: 1024 * 1024},
		{suffix: "kib", factor: 1024},
		{suffix: "ti", factor: 1024 * 1024 * 1024 * 1024},
		{suffix: "gi", factor: 1024 * 1024 * 1024},
		{suffix: "mi", factor: 1024 * 1024},
		{suffix: "ki", factor: 1024},
		{suffix: "tb", factor: 1000 * 1000 * 1000 * 1000},
		{suffix: "gb", factor: 1000 * 1000 * 1000},
		{suffix: "mb", factor: 1000 * 1000},
		{suffix: "kb", factor: 1000},
		{suffix: "b", factor: 1},
	}
	lower := strings.ToLower(value)
	for _, unit := range units {
		if strings.HasSuffix(lower, unit.suffix) {
			return strings.TrimSpace(value[:len(value)-len(unit.suffix)]), unit.factor
		}
	}
	return value, 1
}

func scaledDecimal(value string, scale int64) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errors.New("is required")
	}
	value = strings.TrimPrefix(value, "+")
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" && len(parts) == 1 {
		return 0, errors.New("must be a decimal number")
	}
	whole := parts[0]
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
	}
	if whole == "" {
		whole = "0"
	}
	if fraction == "" && strings.HasSuffix(value, ".") {
		return 0, errors.New("must be a decimal number")
	}
	digits := whole + fraction
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, errors.New("must be a decimal number")
		}
	}
	numerator, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return 0, errors.New("must be a decimal number")
	}
	numerator.Mul(numerator, big.NewInt(scale))
	denominator := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(len(fraction))), nil)
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(numerator, denominator, remainder)
	if remainder.Sign() != 0 {
		return 0, errors.New("must resolve to a whole unit")
	}
	if !quotient.IsInt64() {
		return 0, errors.New("is too large")
	}
	return quotient.Int64(), nil
}
