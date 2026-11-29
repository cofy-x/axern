package natbench

import "slices"

func percentDelta(base, current float64) *float64 {
	if base == 0 {
		return nil
	}
	value := ((current - base) / base) * 100
	return &value
}

func sampleValues[S, V any](samples []S, field func(S) V) []V {
	values := make([]V, len(samples))
	for i, sample := range samples {
		values[i] = field(sample)
	}
	return values
}

func medianField[S any, V int64 | uint64 | float64](samples []S, field func(S) V) V {
	if len(samples) == 0 {
		return 0
	}
	values := sampleValues(samples, field)
	slices.Sort(values)
	return values[len(values)/2]
}

func mostCommonString(values []string) string {
	if len(values) == 0 {
		return ""
	}
	counts := make(map[string]int, len(values))
	best := values[0]
	for _, value := range values {
		counts[value]++
		if counts[value] > counts[best] {
			best = value
		}
	}
	return best
}

func firstNonEmpty(values []string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func allTrue(values []bool) bool {
	if len(values) == 0 {
		return false
	}
	for _, value := range values {
		if !value {
			return false
		}
	}
	return true
}

func appendUniqueStrings(base []string, values ...string) []string {
	seen := make(map[string]struct{}, len(base)+len(values))
	out := make([]string, 0, len(base)+len(values))
	for _, value := range append(append([]string(nil), base...), values...) {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	slices.Sort(out)
	return out
}
