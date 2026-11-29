package parse

import (
	"errors"
	"fmt"

	"github.com/cofy-x/axern/sdk/go/resourcequantity"
)

// CPU parses a user-facing CPU quantity into milli CPU units.
func CPU(value string) (int64, error) {
	parsed, err := resourcequantity.ParseCPU(value)
	return labeledQuantity("cpu quantity", parsed, err)
}

// Memory parses a user-facing memory quantity into bytes.
func Memory(value string) (int64, error) {
	parsed, err := resourcequantity.ParseBytes(value)
	return labeledQuantity("memory quantity", parsed, err)
}

func labeledQuantity(label string, value int64, err error) (int64, error) {
	if errors.Is(err, resourcequantity.ErrNegative) {
		return 0, fmt.Errorf("%s must be >= 0", label)
	}
	if err != nil {
		return 0, fmt.Errorf("%s %s", label, err)
	}
	return value, nil
}
