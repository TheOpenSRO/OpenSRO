// Package oldenv lets a server started with the environment variables of the
// project's old name keep its settings (round 1320): importing it gives every
// OPENSRO_X the name TRUESRO_X as well, unless that one is set. It runs before
// the importing program's own variables are initialised, where flags take
// their defaults from the environment.
package oldenv

import (
	"os"
	"strings"
)

const (
	oldPrefix = "OPENSRO_"
	newPrefix = "TRUESRO_"
)

// Taken is how many variables were set by their old name only.
var Taken = adopt(os.Environ(), os.LookupEnv, os.Setenv)

func adopt(environ []string, lookup func(string) (string, bool), set func(string, string) error) int {
	n := 0
	for _, kv := range environ {
		name, value, _ := strings.Cut(kv, "=")
		rest, old := strings.CutPrefix(name, oldPrefix)
		if !old {
			continue
		}
		if _, ok := lookup(newPrefix + rest); ok {
			continue
		}
		if set(newPrefix+rest, value) == nil {
			n++
		}
	}
	return n
}
