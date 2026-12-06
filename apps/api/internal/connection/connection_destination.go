package connection

import (
	"fmt"

	"github.com/dendianugerah/velld/internal/settings"
)

func validateConnectionDestination(config ConnectionConfig) error {
	switch config.Type {
	case "postgresql", "mysql", "mariadb", "mongodb":
	default:
		return fmt.Errorf("unsupported database type")
	}
	if err := settings.ValidateDataHost(config.Host, config.Port); err != nil {
		return fmt.Errorf("invalid database destination: %w", err)
	}
	return nil
}
