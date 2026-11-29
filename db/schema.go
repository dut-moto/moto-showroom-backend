package db

import (
	_ "embed"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

//go:embed init/003_features.sql
var featuresSQL string

// Upgrade adds v0.3 tables to databases created before this release.
func Upgrade(db *gorm.DB) error {
	for index, statement := range strings.Split(featuresSQL, ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("apply v0.3 schema (statement %d): %w", index+1, err)
		}
	}
	return nil
}
