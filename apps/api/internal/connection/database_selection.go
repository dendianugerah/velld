package connection

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

var errInvalidSelection = errors.New("invalid database selection")

func validateSelectedDatabases(engine string, databases []string) error {
	if len(databases) > 256 {
		return fmt.Errorf("%w: choose at most 256 databases", errInvalidSelection)
	}
	seen := make(map[string]bool, len(databases))
	for _, name := range databases {
		valid := name != "" && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) == -1
		switch engine {
		case "postgresql":
			valid = valid && len(name) <= 63
		case "mysql", "mariadb":
			valid = valid && utf8.RuneCountInString(name) <= 64 && !strings.ContainsAny(name, "/\\.") &&
				!strings.HasSuffix(name, " ") && strings.IndexFunc(name, func(r rune) bool { return r > '\uFFFF' }) == -1
		case "mongodb":
			valid = valid && len(name) < 64 && !strings.ContainsAny(name, "/\\. \"$*<>:|?")
		default:
			return fmt.Errorf("%w: this engine uses a single database", errInvalidSelection)
		}
		if !valid {
			return fmt.Errorf("%w: invalid %s database name", errInvalidSelection, engine)
		}
		if seen[name] {
			return fmt.Errorf("%w: duplicate database name", errInvalidSelection)
		}
		seen[name] = true
	}
	return nil
}
