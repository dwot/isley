package model

import (
	"database/sql"
	"fmt"
	"strings"

	"isley/logger"

	_ "github.com/lib/pq"
	_ "modernc.org/sqlite"
)

// dbExecutor is the common subset of *sql.DB and *sql.Tx that copyTableData needs.
type dbExecutor interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

var conflictKeys = map[string]string{
	"settings":               "id",
	"api_keys":               "id",
	"zones":                  "id",
	"sensors":                "id",
	"strain":                 "id",
	"plant_status":           "id",
	"plant":                  "id",
	"plant_sensor":           "plant_id, sensor_id",
	"plant_status_log":       "id",
	"metric":                 "id",
	"plant_measurements":     "id",
	"activity":               "id",
	"activity_metric":        "id",
	"plant_activity":         "id",
	"plant_images":           "id",
	"breeder":                "id",
	"sensor_data":            "id",
	"streams":                "id",
	"strain_lineage":         "id",
	"smoke_report_criterion": "id",
	"smoke_report":           "id",
	"smoke_report_score":     "id",

	"two_factor":               "id",
	"two_factor_recovery_code": "code_hash",
}

var boolToIntFields = map[string][]string{
	"strain": {"autoflower", "feminized", "fast_flowering"},
	"plant":  {"detect_watering"},
}

var orderedTables = []string{
	"settings",
	"api_keys",
	"zones",
	"breeder", // Must come before strain
	"strain",
	"strain_lineage", // After strain — references strain(id)
	"sensors",
	"sensor_data",
	// rolling_averages is excluded — it's a trigger-maintained cache (one row per sensor)
	// that rebuilds automatically on the first sensor_data insert after migration.
	"plant_status",
	"plant",
	"plant_sensor", // After plant and sensors
	"plant_status_log",
	"metric",
	"plant_measurements",
	"activity",
	"activity_metric",
	"plant_activity",
	"plant_images",
	"streams",
	"smoke_report_criterion",
	"smoke_report",       // After plant — references plant(id)
	"smoke_report_score", // After both of the above
	"two_factor",
	"two_factor_recovery_code",
}

// newTables may be missing from a SQLite file last used by an older Isley:
// migrations run on the Postgres side only.
var newTables = map[string]bool{
	"two_factor":               true, // migration 033
	"two_factor_recovery_code": true,
}

// MigrateSqliteToPostgres copies all data from the SQLite database at
// sqlitePath into the PostgreSQL database pg.  The entire operation runs
// inside a single transaction so a failure on any table rolls back all
// previously copied tables, leaving the destination untouched.
func MigrateSqliteToPostgres(sqlitePath string, pg *sql.DB) error {
	sqliteDB, err := sql.Open("sqlite", sqlitePath)
	if err != nil {
		return fmt.Errorf("open sqlite: %w", err)
	}
	defer sqliteDB.Close()

	tx, err := pg.Begin()
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback() // no-op after Commit

	for _, table := range orderedTables {
		if newTables[table] {
			var found int
			if err := sqliteDB.QueryRow(
				"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = $1", table).Scan(&found); err != nil {
				return fmt.Errorf("look for table %s: %w", table, err)
			}
			if found == 0 {
				continue
			}
		}
		logger.Log.Infof("Migrating table: %s", table)
		if err := copyTableData(sqliteDB, tx, table); err != nil {
			return fmt.Errorf("copy table %s: %w", table, err)
		}
	}

	// A SQLite database that predates the UTC conversion carries system
	// stamps in UTC (SQLite's CURRENT_TIMESTAMP), whatever this Postgres
	// server's zone is. Leave that note for the conversion, which runs at
	// startup (service.EnsureUTCStorage reads time_storage_system_zone).
	if _, err := tx.Exec(`
		INSERT INTO settings (name, value)
		SELECT 'time_storage_system_zone', 'UTC'
		WHERE NOT EXISTS (SELECT 1 FROM settings WHERE name IN ('time_storage', 'time_storage_system_zone'))`); err != nil {
		return fmt.Errorf("record copied time storage: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration transaction: %w", err)
	}

	logger.Log.Info("SQLite-to-PostgreSQL migration committed successfully")
	return nil
}

func copyTableData(src *sql.DB, dest dbExecutor, table string) error {
	const batchSize = 5000

	// Disable triggers (PostgreSQL only) to avoid firing during bulk insert
	if IsPostgres() {
		_, err := dest.Exec(fmt.Sprintf("ALTER TABLE %s DISABLE TRIGGER ALL", table))
		if err != nil {
			return fmt.Errorf("disabling triggers on %s: %w", table, err)
		}
	}

	// Count total rows (for logging)
	var totalRows int
	err := src.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s", table)).Scan(&totalRows)
	if err != nil {
		return fmt.Errorf("counting rows in %s: %w", table, err)
	}

	offset := 0
	for offset < totalRows {
		query := fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", table, batchSize, offset)
		rows, err := src.Query(query)
		if err != nil {
			return err
		}

		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return err
		}

		colCount := len(cols)
		valuesList := [][]interface{}{}

		for rows.Next() {
			values := make([]interface{}, colCount)
			ptrs := make([]interface{}, colCount)
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return err
			}

			// Normalize booleans that are strings ("true"/"false") to 1/0
			for i, col := range cols {
				for _, bfield := range boolToIntFields[table] {
					if col == bfield {
						if s, ok := values[i].(string); ok {
							if strings.EqualFold(s, "true") {
								values[i] = 1
							} else if strings.EqualFold(s, "false") {
								values[i] = 0
							}
						}
					}
				}
			}

			valuesList = append(valuesList, values)
		}
		rows.Close()

		if len(valuesList) == 0 {
			break
		}

		// Build batch insert
		insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES ", table, strings.Join(cols, ","))
		args := []interface{}{}
		placeholders := []string{}

		argCounter := 1
		for _, vals := range valuesList {
			ph := []string{}
			for range vals {
				ph = append(ph, fmt.Sprintf("$%d", argCounter))
				argCounter++
			}
			placeholders = append(placeholders, fmt.Sprintf("(%s)", strings.Join(ph, ",")))
			args = append(args, vals...)
		}

		insertSQL += strings.Join(placeholders, ",")

		if conflictKey, ok := conflictKeys[table]; ok {
			insertSQL += fmt.Sprintf(" ON CONFLICT (%s) DO NOTHING", conflictKey)
		}

		_, err = dest.Exec(insertSQL, args...)
		if err != nil {
			return fmt.Errorf("executing batch insert into %s: %w", table, err)
		}

		offset += len(valuesList)
		logger.Log.Infof("Migrated %d rows from %s (%d/%d)", len(valuesList), table, offset, totalRows)
	}

	if IsPostgres() && hasSerialID(table) {
		_, err := dest.Exec(fmt.Sprintf(`
        SELECT setval(pg_get_serial_sequence('%s', 'id'), COALESCE(MAX(id), 1), true) FROM %s
    `, table, table))
		if err != nil {
			return fmt.Errorf("reset sequence for table %s: %w", table, err)
		}
	}

	// Re-enable triggers
	if IsPostgres() {
		_, err := dest.Exec(fmt.Sprintf("ALTER TABLE %s ENABLE TRIGGER ALL", table))
		if err != nil {
			return fmt.Errorf("re-enabling triggers on %s: %w", table, err)
		}
	}

	return nil
}

func hasSerialID(table string) bool {
	// List of tables where 'id' is a SERIAL/identity column and needs sequence reset
	serialTables := map[string]bool{
		"api_keys":               true,
		"settings":               true,
		"zones":                  true,
		"sensors":                true,
		"sensor_data":            true,
		"strain":                 true,
		"plant_status":           true,
		"plant":                  true,
		"plant_status_log":       true,
		"metric":                 true,
		"plant_measurements":     true,
		"activity":               true,
		"activity_metric":        true,
		"plant_activity":         true,
		"plant_images":           true,
		"breeder":                true,
		"streams":                true,
		"strain_lineage":         true,
		"smoke_report_criterion": true,
		"smoke_report":           true,
		"smoke_report_score":     true,
	}

	return serialTables[table]
}

func IsPostgresEmpty(db *sql.DB) (bool, error) {
	var tablesToCheck = []string{"sensors", "sensor_data", "plant"}

	for _, table := range tablesToCheck {
		var count int
		query := fmt.Sprintf("SELECT COUNT(*) FROM %s", table)
		err := db.QueryRow(query).Scan(&count)
		if err != nil {
			return false, fmt.Errorf("error checking table %s: %w", table, err)
		}
		if count > 0 {
			return false, nil // Data exists
		}
	}
	return true, nil // No rows found in any key table
}
