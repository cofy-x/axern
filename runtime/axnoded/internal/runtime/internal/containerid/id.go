// Package containerid checks IDs used as runtime directory and file names.
package containerid

import "regexp"

var name = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)

func Valid(id string) bool {
	return id != "." && id != ".." && name.MatchString(id)
}
