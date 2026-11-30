package db

import (
	_ "embed"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

//go:embed init/003_features.sql
var featuresSQL string

// Upgrade creates feature tables and updates existing signup records in place.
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
	for _, column := range []struct{ name, definition string }{
		{"status", "status ENUM('confirmed','cancelled') NOT NULL DEFAULT 'confirmed'"},
		{"cancelled_at", "cancelled_at DATETIME(3) NULL"},
	} {
		if db.Migrator().HasColumn("signup", column.name) {
			continue
		}
		// Another process can add the column between HasColumn and ALTER TABLE.
		if err := db.Exec("ALTER TABLE signup ADD COLUMN " + column.definition).Error; err != nil &&
			!db.Migrator().HasColumn("signup", column.name) {
			return fmt.Errorf("add signup.%s: %w", column.name, err)
		}
	}
	return nil
}
