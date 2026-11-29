package axernsdk

import (
	"strconv"

	"github.com/cofy-x/axern/sdk/go/resourcequantity"
)

// ResourceQuantity is a user-facing resource quantity. String literals such as
// "500m", "512Mi", and "512MiB" can be assigned directly; constructors below
// make numeric quantities explicit without weakening the public API to any.
type ResourceQuantity string

// CPUCores formats CPU cores as a resource quantity.
func CPUCores(cores int64) ResourceQuantity {
	return ResourceQuantity(strconv.FormatInt(cores, 10))
}

// CPUMilli formats milli CPU as a resource quantity.
func CPUMilli(milli int64) ResourceQuantity {
	return ResourceQuantity(strconv.FormatInt(milli, 10) + "m")
}

// MemoryBytes formats memory bytes as a resource quantity.
func MemoryBytes(bytes int64) ResourceQuantity {
	return ResourceQuantity(strconv.FormatInt(bytes, 10))
}

// EphemeralStorageBytes formats node-local ephemeral storage bytes as a resource quantity.
func EphemeralStorageBytes(bytes int64) ResourceQuantity {
	return ResourceQuantity(strconv.FormatInt(bytes, 10))
}

func parseCPUQuantity(field string, quantity ResourceQuantity) (int64, error) {
	value, err := resourcequantity.ParseCPU(string(quantity))
	return validatedQuantity(field, value, err)
}

func parseMemoryQuantity(field string, quantity ResourceQuantity) (int64, error) {
	value, err := resourcequantity.ParseBytes(string(quantity))
	return validatedQuantity(field, value, err)
}

func validatedQuantity(field string, value int64, err error) (int64, error) {
	if err != nil {
		return 0, &ValidationError{Field: field, Message: err.Error()}
	}
	return value, nil
}
