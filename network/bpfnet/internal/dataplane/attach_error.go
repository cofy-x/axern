package dataplane

import "errors"

// TCProbeError identifies failures probing an uplink or attaching its TC programs.
type TCProbeError struct {
	Cause error
}

func (e *TCProbeError) Error() string { return e.Cause.Error() }
func (e *TCProbeError) Unwrap() error { return e.Cause }

func SplitAttachError(err error) (tcProbeErr string, reconcileErr string) {
	if err == nil {
		return "", ""
	}
	var probe *TCProbeError
	if errors.As(err, &probe) {
		return probe.Error(), ""
	}
	return "", err.Error()
}
