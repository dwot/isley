package handlers

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"isley/chrono"
	"isley/config"
	"isley/logger"
	"isley/model"
	"isley/service"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// BackupManifest contains metadata about the backup archive.
type BackupManifest struct {
	Version       string `json:"version"`
	Driver        string `json:"driver"`
	CreatedAt     string `json:"created_at"`
	Tables        int    `json:"tables"`
	Files         int    `json:"files"`
	IncludeImages bool   `json:"include_images"`
	SensorDays    int    `json:"sensor_days"` // 0 = all history
}

// BackupPayload is the top-level JSON structure written to backup.json
// inside the archive. Each key is a table name mapped to a slice of
// row-maps so the format is driver-agnostic.
type BackupPayload struct {
	Manifest   BackupManifest           `json:"manifest"`
	Settings   []map[string]interface{} `json:"settings"`
	APIKeys    []map[string]interface{} `json:"api_keys"`
	Zones      []map[string]interface{} `json:"zones"`
	Breeders   []map[string]interface{} `json:"breeder"`
	Sensors    []map[string]interface{} `json:"sensors"`
	SensorData []map[string]interface{} `json:"sensor_data"`
	// SensorDataHourly is the hourly rollup. It outlives raw readings
	// (retention prunes those), so it is the only record of older history.
	// Archives before 2.6 don't have it; the rollup is then rebuilt from the
	// raw readings.
	SensorDataHourly []map[string]interface{} `json:"sensor_data_hourly"`
	RollingAvgs      []map[string]interface{} `json:"rolling_averages"`
	Strains          []map[string]interface{} `json:"strain"`
	StrainLineage    []map[string]interface{} `json:"strain_lineage"`
	PlantStatuses    []map[string]interface{} `json:"plant_status"`
	Plants           []map[string]interface{} `json:"plant"`
	PlantSensors     []map[string]interface{} `json:"plant_sensor"`
	PlantStatusLog   []map[string]interface{} `json:"plant_status_log"`
	Metrics          []map[string]interface{} `json:"metric"`
	ActivityMetric   []map[string]interface{} `json:"activity_metric"`
	PlantMeasure     []map[string]interface{} `json:"plant_measurements"`
	Activities       []map[string]interface{} `json:"activity"`
	PlantActivity    []map[string]interface{} `json:"plant_activity"`
	PlantImages      []map[string]interface{} `json:"plant_images"`
	Streams          []map[string]interface{} `json:"streams"`
	SmokeCriteria    []map[string]interface{} `json:"smoke_report_criterion"`
	SmokeReports     []map[string]interface{} `json:"smoke_report"`
	SmokeScores      []map[string]interface{} `json:"smoke_report_score"`
}

// BackupFileInfo is returned by the list endpoint.
type BackupFileInfo struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	SizeMB    string `json:"size_mb"`
	CreatedAt string `json:"created_at"`
}

// BackupStatus tracks the state of an in-progress async backup.
type BackupStatus struct {
	InProgress bool   `json:"in_progress"`
	Filename   string `json:"filename,omitempty"`
	Error      string `json:"error,omitempty"`
}

// RestoreStatus tracks the state of an in-progress async restore.
type RestoreStatus struct {
	InProgress   bool   `json:"in_progress"`
	Phase        string `json:"phase,omitempty"`         // "uploading", "truncating", "restoring", "sequences", "extracting", "complete"
	CurrentTable string `json:"current_table,omitempty"` // table being restored
	BatchNum     int    `json:"batch_num,omitempty"`     // current batch within large table
	TotalBatches int    `json:"total_batches,omitempty"` // total batches for current table
	TablesLeft   int    `json:"tables_left,omitempty"`   // remaining tables to restore
	TotalTables  int    `json:"total_tables,omitempty"`  // total tables with data
	Error        string `json:"error,omitempty"`
	// ErrorKey is the translation key for Error, when there is one; the
	// page shows the translation and falls back to Error.
	ErrorKey string `json:"error_key,omitempty"`
	// ErrorDetail is what the error is about, e.g. the table being restored.
	ErrorDetail string `json:"error_detail,omitempty"`
	Tables      int    `json:"tables,omitempty"` // final count on completion
	Files       int    `json:"files,omitempty"`  // final count on completion
}

// restoreFailure is a restore error the user sees: a translation key, the
// English message, and what it was about (a table name, or "").
type restoreFailure struct {
	key, message, detail string
}

func (e *restoreFailure) Error() string {
	if e.detail != "" {
		return e.message + ": " + e.detail
	}
	return e.message
}

// restoreMessages are the English messages for restoreFailure keys; the
// translations live in utils/locales under the same keys.
var restoreMessages = map[string]string{
	"backup_err_close_db":      "Failed to close current database",
	"backup_err_write_db":      "Failed to write database file",
	"backup_err_convert_times": "Failed to convert restored times",
	"backup_err_db_handle":     "Failed to get database handle",
	"backup_err_pin_conn":      "Failed to pin database connection",
	"backup_err_begin_tx":      "Failed to begin transaction",
	"backup_err_truncate":      "Failed to empty a table",
	"backup_err_insert":        "Failed to restore a table",
	"backup_err_commit":        "Failed to commit reference data",
	"backup_err_bulk_insert":   "Failed to restore a table's rows",
}

func restoreFailed(key, detail string) error {
	return &restoreFailure{key: key, message: restoreMessages[key], detail: detail}
}

// insertBatchSize controls how many rows are packed into each multi-row
// INSERT during chunked restore of large tables (sensor_data).
const insertBatchSize = 5000

// ---------------------------------------------------------------------------
// Export (async — saves to <DataDir>/backups/)
// ---------------------------------------------------------------------------

// CreateBackup kicks off an async backup job and returns immediately.
// Query params:
//
//	?images=true|false  — include uploaded images (default false)
//	?sensor_days=N      — include only last N days of sensor_data (0 = all, -1 = none)
func CreateBackup(c *gin.Context) {
	fieldLogger := logger.Log.WithField("handler", "CreateBackup")

	svc := BackupServiceFromContext(c)
	if !svc.BeginBackup() {
		c.JSON(http.StatusConflict, gin.H{"error": T(c, "api_backup_in_progress")})
		return
	}

	includeImages := c.DefaultQuery("images", "false") == "true"
	sensorDays := 0 // default: all
	if sd := c.Query("sensor_days"); sd != "" {
		fmt.Sscanf(sd, "%d", &sensorDays)
	}

	fieldLogger.Infof("Starting async backup: images=%v sensor_days=%d", includeImages, sensorDays)

	go func() {
		filename, err := runBackup(svc, includeImages, sensorDays)
		svc.CompleteBackup(filename, err)
		if err != nil {
			fieldLogger.WithError(err).Error("Async backup failed")
		}
	}()

	c.JSON(http.StatusAccepted, gin.H{"message": T(c, "api_backup_started")})
}

// GetBackupStatus returns the state of any in-progress backup.
func GetBackupStatus(c *gin.Context) {
	c.JSON(http.StatusOK, BackupServiceFromContext(c).BackupSnapshot())
}

// GetRestoreStatus returns the state of any in-progress restore.
func GetRestoreStatus(c *gin.Context) {
	c.JSON(http.StatusOK, BackupServiceFromContext(c).RestoreSnapshot())
}

// runBackup does the actual work of dumping the DB and writing the zip.
// The archive contents are produced by BuildBackupArchive (which is
// unit-tested directly); runBackup adds the production-only concerns:
// the release version, naming the output, and writing it under
// <DataDir>/backups/. Returns the produced filename (empty on error).
func runBackup(svc *BackupService, includeImages bool, sensorDays int) (string, error) {
	fieldLogger := logger.Log.WithField("handler", "runBackup")

	archive, manifest, err := BuildBackupArchive(svc.DB(), BuildArchiveOptions{
		IncludeImages: includeImages,
		SensorDays:    sensorDays,
		Version:       svc.Version(),
		UploadsDir:    "uploads",
	})
	if err != nil {
		return "", err
	}

	backupsDir := svc.BackupDir()
	if err := os.MkdirAll(backupsDir, os.ModePerm); err != nil {
		return "", fmt.Errorf("create backups dir: %w", err)
	}

	ts := time.Now().Format("20060102-150405")
	tag := "db"
	if includeImages {
		tag = "full"
	}
	if sensorDays == -1 {
		tag += "-nosensor"
	} else if sensorDays > 0 {
		tag += fmt.Sprintf("-%dd", sensorDays)
	}
	filename := fmt.Sprintf("isley-backup-%s-%s.zip", tag, ts)
	destPath := filepath.Join(backupsDir, filename)

	if err := os.WriteFile(destPath, archive, 0644); err != nil {
		return "", fmt.Errorf("write %s: %w", destPath, err)
	}

	fieldLogger.Infof("Backup saved: %s (%d bytes, %d tables, %d files)",
		filename, len(archive), manifest.Tables, manifest.Files)
	return filename, nil
}

// dumpTableFiltered dumps the rows of a sensor table stamped at or after
// since. The bound is written in the zone the database stamps rows in.
func dumpTableFiltered(db *sql.DB, table string, since time.Time) ([]map[string]interface{}, error) {
	loc, err := chrono.SystemZone(context.Background(), db, model.IsPostgres())
	if err != nil {
		return nil, err
	}
	query := fmt.Sprintf("SELECT * FROM %s WHERE create_dt >= $1", table)
	bound := chrono.NewZones(nil, loc).ToSystem(since)

	rows, err := db.Query(query, bound) //nolint:gosec
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	var result []map[string]interface{}
	for rows.Next() {
		vals := make([]interface{}, len(cols))
		ptrs := make([]interface{}, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]interface{}, len(cols))
		for i, col := range cols {
			row[col] = normaliseValue(vals[i])
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// ---------------------------------------------------------------------------
// Backup management (list, download, delete)
// ---------------------------------------------------------------------------

// ListBackups returns a JSON array of available backup files.
func ListBackups(c *gin.Context) {
	backupsDir := BackupServiceFromContext(c).BackupDir()
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		if os.IsNotExist(err) {
			c.JSON(http.StatusOK, []BackupFileInfo{})
			return
		}
		apiInternalError(c, "api_database_error")
		return
	}

	backups := make([]BackupFileInfo, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		backups = append(backups, BackupFileInfo{
			Name:      e.Name(),
			Size:      info.Size(),
			SizeMB:    fmt.Sprintf("%.1f", float64(info.Size())/1024/1024),
			CreatedAt: info.ModTime().Format(time.RFC3339),
		})
	}

	// Most recent first
	sort.Slice(backups, func(i, j int) bool {
		return backups[i].CreatedAt > backups[j].CreatedAt
	})

	c.JSON(http.StatusOK, backups)
}

// DownloadBackup serves a specific backup file for download.
func DownloadBackup(c *gin.Context) {
	name := c.Param("name")
	// Sanitize: no path traversal
	name = filepath.Base(name)
	if !strings.HasSuffix(name, ".zip") {
		apiBadRequest(c, "api_invalid_backup_file")
		return
	}

	path := filepath.Join(BackupServiceFromContext(c).BackupDir(), name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		apiNotFound(c, "api_invalid_backup_file")
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	c.File(path)
}

// DeleteBackup removes a specific backup file.
func DeleteBackup(c *gin.Context) {
	name := c.Param("name")
	name = filepath.Base(name)
	if !strings.HasSuffix(name, ".zip") {
		apiBadRequest(c, "api_invalid_backup_file")
		return
	}

	path := filepath.Join(BackupServiceFromContext(c).BackupDir(), name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		apiNotFound(c, "api_invalid_backup_file")
		return
	}

	if err := os.Remove(path); err != nil {
		logger.Log.WithError(err).Errorf("Failed to delete backup %s", name)
		apiInternalError(c, "api_database_error")
		return
	}

	apiOK(c, "api_backup_deleted")
}

// ---------------------------------------------------------------------------
// SQLite file download / upload
// ---------------------------------------------------------------------------

// DownloadSQLiteDB serves the raw SQLite database file for download.
// Only available when the active driver is SQLite.
func DownloadSQLiteDB(c *gin.Context) {
	if !model.IsSQLite() {
		c.JSON(http.StatusBadRequest, gin.H{"error": T(c, "api_sqlite_download_only")})
		return
	}

	dbFile := os.Getenv("ISLEY_DB_FILE")
	if dbFile == "" {
		dbFile = "data/isley.db"
	}

	if _, err := os.Stat(dbFile); os.IsNotExist(err) {
		apiNotFound(c, "api_invalid_backup_file")
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="isley-%s.db"`, time.Now().Format("20060102-150405")))
	c.File(dbFile)
}

// UploadSQLiteDB accepts a raw .db file upload, pauses watchers, replaces
// the current SQLite database file, and triggers a reload. This is the
// fastest way to clone a SQLite instance since it avoids row-by-row import.
func UploadSQLiteDB(c *gin.Context) {
	fieldLogger := logger.Log.WithField("handler", "UploadSQLiteDB")

	if !model.IsSQLite() {
		c.JSON(http.StatusBadRequest, gin.H{"error": T(c, "api_sqlite_upload_only")})
		return
	}

	svc := BackupServiceFromContext(c)
	if !svc.BeginRestore("uploading") {
		c.JSON(http.StatusConflict, gin.H{"error": T(c, "api_restore_in_progress")})
		return
	}

	file, header, err := c.Request.FormFile("database")
	if err != nil {
		fieldLogger.WithError(err).Error("No database file in request")
		svc.AbortRestore()
		apiBadRequest(c, "api_invalid_backup_file")
		return
	}
	defer file.Close()
	fieldLogger.Infof("Received SQLite file: %s (%d bytes)", header.Filename, header.Size)

	maxBackupSize := ConfigStoreFromContext(c).MaxBackupSize()
	if header.Size > maxBackupSize {
		fieldLogger.Errorf("SQLite file too large: %d bytes (max %d)", header.Size, maxBackupSize)
		svc.AbortRestore()
		apiBadRequest(c, "api_backup_file_too_large")
		return
	}

	body, err := io.ReadAll(file)
	if err != nil {
		fieldLogger.WithError(err).Error("Failed to read uploaded file")
		svc.AbortRestore()
		apiInternalError(c, "api_database_error")
		return
	}

	// Basic SQLite file validation — check the magic header bytes
	if len(body) < 16 || string(body[:16]) != "SQLite format 3\x00" {
		fieldLogger.Error("Uploaded file is not a valid SQLite database")
		svc.AbortRestore()
		apiBadRequest(c, "api_invalid_backup_file")
		return
	}

	go runSQLiteFileRestore(svc, body, ConfigStoreFromContext(c))

	c.JSON(http.StatusAccepted, gin.H{"message": T(c, "api_restore_started")})
}

// runSQLiteFileRestore replaces the current SQLite file with the uploaded one.
func runSQLiteFileRestore(svc *BackupService, data []byte, store *config.Store) {
	fieldLogger := logger.Log.WithField("handler", "runSQLiteFileRestore")

	var runErr error
	defer func() {
		svc.CompleteRestore(0, 0, runErr)
	}()

	config.RestoreInProgress.Store(true)
	defer config.RestoreInProgress.Store(false)
	fieldLogger.Info("Paused background watchers for SQLite file restore")

	svc.UpdateRestoreProgress("restoring", "database file", 0, 0, 0, 0)

	dbFile := os.Getenv("ISLEY_DB_FILE")
	if dbFile == "" {
		dbFile = "data/isley.db"
	}

	// Close the current database connection so we can replace the file.
	// Cached key checks belong to the old database.
	if oldDB, err := model.GetDB(); err == nil {
		ForgetVerifiedKeys(oldDB)
	}
	if err := model.CloseDB(); err != nil {
		fieldLogger.WithError(err).Error("Failed to close current database")
		runErr = restoreFailed("backup_err_close_db", "")
		return
	}

	// Remove WAL and SHM files if they exist (stale after file swap)
	os.Remove(dbFile + "-wal")
	os.Remove(dbFile + "-shm")

	// Write the new database file
	if err := os.WriteFile(dbFile, data, 0644); err != nil {
		fieldLogger.WithError(err).Error("Failed to write new database file")
		runErr = restoreFailed("backup_err_write_db", "")
		// Try to reopen the old DB (may fail if we partially wrote)
		model.InitDB()
		return
	}

	// Reopen the database
	model.InitDB()
	fieldLogger.Info("SQLite file replaced and database reopened")

	// Reload in-memory config from the newly reopened DB.
	if reopenedDB, dbErr := model.GetDB(); dbErr == nil {
		LoadSettings(reopenedDB, store)
		if err := convertRestoredTimes(reopenedDB, store); err != nil {
			fieldLogger.WithError(err).Error("Failed to convert restored times to UTC")
			runErr = restoreFailed("backup_err_convert_times", "")
			return
		}
	} else {
		fieldLogger.WithError(dbErr).Error("Failed to obtain DB after reopen for LoadSettings")
	}

	fieldLogger.Info("SQLite file restore complete")
}

// ---------------------------------------------------------------------------
// Import
// ---------------------------------------------------------------------------

// largeTables lists tables that may contain hundreds of thousands of rows.
// These are inserted in batches (separate transactions) rather than in one
// giant transaction, so the SQLite write lock is released periodically.
var largeTables = map[string]bool{
	"sensor_data":        true,
	"sensor_data_hourly": true,
}

// ImportBackup accepts a .zip archive (produced by CreateBackup), kicks off
// an async restore goroutine, and returns 202 immediately. The UI polls
// /settings/backup/restore/status for progress updates.
func ImportBackup(c *gin.Context) {
	fieldLogger := logger.Log.WithField("handler", "ImportBackup")

	svc := BackupServiceFromContext(c)
	if !svc.BeginRestore("uploading") {
		c.JSON(http.StatusConflict, gin.H{"error": T(c, "api_restore_in_progress")})
		return
	}

	// ---- read the uploaded zip into memory --------------------------------
	file, header, err := c.Request.FormFile("backup")
	if err != nil {
		fieldLogger.WithError(err).Error("No backup file in request")
		svc.AbortRestore()
		apiBadRequest(c, "api_invalid_backup_file")
		return
	}
	defer file.Close()
	fieldLogger.Infof("Received backup file: %s (%d bytes)", header.Filename, header.Size)

	maxBackupSize := ConfigStoreFromContext(c).MaxBackupSize()
	if header.Size > maxBackupSize {
		fieldLogger.Errorf("Backup file too large: %d bytes (max %d)", header.Size, maxBackupSize)
		svc.AbortRestore()
		apiBadRequest(c, "api_backup_file_too_large")
		return
	}

	body, err := io.ReadAll(file)
	if err != nil {
		fieldLogger.WithError(err).Error("Failed to read uploaded file")
		svc.AbortRestore()
		apiInternalError(c, "api_database_error")
		return
	}

	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		fieldLogger.WithError(err).Error("Uploaded file is not a valid zip")
		svc.AbortRestore()
		apiBadRequest(c, "api_invalid_backup_file")
		return
	}

	// ---- locate and parse backup.json ------------------------------------
	var payload BackupPayload
	foundJSON := false
	for _, zf := range zr.File {
		if zf.Name == "backup.json" {
			rc, err := zf.Open()
			if err != nil {
				fieldLogger.WithError(err).Error("Failed to open backup.json in zip")
				svc.AbortRestore()
				apiInternalError(c, "api_database_error")
				return
			}
			dec := json.NewDecoder(rc)
			dec.UseNumber() // preserve int vs float fidelity
			if err := dec.Decode(&payload); err != nil {
				rc.Close()
				fieldLogger.WithError(err).Error("Failed to decode backup.json")
				svc.AbortRestore()
				apiBadRequest(c, "api_invalid_backup_file")
				return
			}
			rc.Close()
			foundJSON = true
			break
		}
	}
	if !foundJSON {
		fieldLogger.Error("backup.json not found in archive")
		svc.AbortRestore()
		apiBadRequest(c, "api_invalid_backup_file")
		return
	}

	fieldLogger.Infof("Backup manifest: version=%s driver=%s created=%s tables=%d files=%d images=%v sensor_days=%d",
		payload.Manifest.Version, payload.Manifest.Driver,
		payload.Manifest.CreatedAt, payload.Manifest.Tables, payload.Manifest.Files,
		payload.Manifest.IncludeImages, payload.Manifest.SensorDays)

	// Check if the user wants to skip sensor data (useful for SQLite where
	// large sensor_data imports are extremely slow).
	skipSensor := c.DefaultPostForm("skip_sensor_data", "false") == "true"
	if skipSensor {
		fieldLogger.Info("User opted to skip sensor_data import")
		payload.SensorData = nil
		payload.SensorDataHourly = nil
	}

	// Launch the restore in a background goroutine and return 202.
	// Capture maxBackupSize at the request site so the goroutine does not
	// reach into the per-engine Store after the request returns. The Store
	// itself is still passed so the post-restore reload populates the live
	// engine's view of settings.
	go runRestore(svc, payload, body, maxBackupSize, ConfigStoreFromContext(c))

	c.JSON(http.StatusAccepted, gin.H{"message": T(c, "api_restore_started")})
}

// runRestore performs the actual database restore work in a background goroutine.
func runRestore(svc *BackupService, payload BackupPayload, zipBody []byte, maxBackupSize int64, store *config.Store) {
	fieldLogger := logger.Log.WithField("handler", "runRestore")
	upgradeLegacyPayload(&payload)

	var (
		filesRestored int
		runErr        error
	)
	defer func() {
		svc.CompleteRestore(payload.Manifest.Tables, filesRestored, runErr)
	}()

	// ---- pause background watchers ---------------------------------------
	config.RestoreInProgress.Store(true)
	defer config.RestoreInProgress.Store(false)
	fieldLogger.Info("Paused background watchers for restore")

	// ---- restore database -------------------------------------------------
	db := svc.DB()
	if db == nil {
		fieldLogger.Error("BackupService has no DB handle")
		runErr = restoreFailed("backup_err_db_handle", "")
		return
	}

	// Tables in deletion order (children first) to satisfy FK constraints.
	truncateOrder := []string{
		// Derived from sensor data; the detector finds them again.
		"activity_suggestion",
		"smoke_report_score",
		"smoke_report",
		"smoke_report_criterion",
		"plant_activity",
		"plant_measurements",
		"plant_status_log",
		"plant_images",
		"streams",
		"strain_lineage",
		"plant_sensor",
		"plant",
		"sensor_data_hourly",
		"sensor_data",
		"rolling_averages",
		"sensors",
		"strain",
		"activity_metric",
		"activity",
		"metric",
		"plant_status",
		"breeder",
		"zones",
		"api_keys",
		"settings",
	}

	zones, zoneLinks := splitZoneVPDLinks(payload.Zones)

	// Tables in insertion order (parents first).
	insertOrder := []struct {
		name string
		rows []map[string]interface{}
	}{
		{"settings", payload.Settings},
		{"api_keys", payload.APIKeys},
		{"zones", zones},
		{"breeder", payload.Breeders},
		{"plant_status", payload.PlantStatuses},
		{"metric", payload.Metrics},
		{"activity", payload.Activities},
		{"activity_metric", payload.ActivityMetric},
		{"sensors", payload.Sensors},
		{"sensor_data", payload.SensorData},
		{"sensor_data_hourly", payload.SensorDataHourly},
		{"rolling_averages", payload.RollingAvgs},
		{"strain", payload.Strains},
		{"strain_lineage", payload.StrainLineage},
		{"plant", payload.Plants},
		{"plant_sensor", payload.PlantSensors},
		{"plant_status_log", payload.PlantStatusLog},
		{"plant_measurements", payload.PlantMeasure},
		{"plant_activity", payload.PlantActivity},
		{"plant_images", payload.PlantImages},
		{"streams", payload.Streams},
		{"smoke_report_criterion", payload.SmokeCriteria},
		{"smoke_report", payload.SmokeReports},
		{"smoke_report_score", payload.SmokeScores},
	}

	// Count tables with data for progress tracking
	totalTablesWithData := 0
	for _, tbl := range insertOrder {
		if len(tbl.rows) > 0 {
			totalTablesWithData++
		}
	}

	// For SQLite we pin a single database connection so that PRAGMA
	// settings (synchronous, journal_mode, foreign_keys) are guaranteed
	// to apply to the same connection that performs every INSERT.
	// Go's database/sql connection pool can otherwise hand out different
	// connections for db.Exec vs db.Begin, silently discarding PRAGMAs.
	ctx := context.Background()

	// execer wraps either a pinned *sql.Conn (SQLite) or the pool *sql.DB
	// so the rest of the function doesn't branch on every call.
	type execer interface {
		ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
		BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
	}

	var exec execer
	if model.IsSQLite() {
		conn, err := db.Conn(ctx)
		if err != nil {
			fieldLogger.WithError(err).Error("Failed to pin SQLite connection")
			runErr = restoreFailed("backup_err_pin_conn", "")
			return
		}
		defer conn.Close()
		exec = conn

		// PRAGMAs on the pinned connection — guaranteed to affect every
		// subsequent operation on this same conn.
		fieldLogger.Info("Applying SQLite PRAGMA optimizations for bulk import (pinned connection)")
		if _, err := conn.ExecContext(ctx, "PRAGMA synchronous = OFF"); err != nil {
			fieldLogger.WithError(err).Warn("Could not set PRAGMA synchronous=OFF")
		}
		if _, err := conn.ExecContext(ctx, "PRAGMA journal_mode = MEMORY"); err != nil {
			fieldLogger.WithError(err).Warn("Could not set PRAGMA journal_mode=MEMORY")
		}
		defer func() {
			fieldLogger.Info("Restoring SQLite PRAGMAs to safe defaults")
			conn.ExecContext(ctx, "PRAGMA synchronous = FULL")
			conn.ExecContext(ctx, "PRAGMA journal_mode = WAL")
		}()
		restoreFKs, err := sqliteForeignKeysOff(ctx, conn)
		if err != nil {
			fieldLogger.WithError(err).Warn("Could not disable FK checks")
		} else {
			defer restoreFKs()
		}
	} else {
		exec = db
	}

	// Phase 1: truncate all tables + insert reference data in one txn.
	svc.UpdateRestoreProgress("truncating", "", 0, 0, totalTablesWithData, totalTablesWithData)

	tx, err := exec.BeginTx(ctx, nil)
	if err != nil {
		fieldLogger.WithError(err).Error("Failed to begin transaction")
		runErr = restoreFailed("backup_err_begin_tx", "")
		return
	}

	if model.IsPostgres() {
		if _, err := tx.Exec("SET CONSTRAINTS ALL DEFERRED"); err != nil {
			fieldLogger.WithError(err).Warn("Could not defer constraints (non-fatal)")
		}
	}

	for _, tbl := range tablesToTruncate(truncateOrder, insertOrder) {
		var stmt string
		if model.IsPostgres() {
			stmt = fmt.Sprintf("TRUNCATE TABLE %s CASCADE", tbl)
		} else {
			stmt = fmt.Sprintf("DELETE FROM %s", tbl)
		}
		if _, err := tx.Exec(stmt); err != nil {
			tx.Rollback()
			fieldLogger.WithError(err).Errorf("Failed to truncate %s", tbl)
			runErr = restoreFailed("backup_err_truncate", tbl)
			return
		}
	}

	// Insert small/reference tables in the same transaction
	tablesRestored := 0
	for _, tbl := range insertOrder {
		if len(tbl.rows) == 0 || largeTables[tbl.name] {
			continue
		}
		tablesRestored++
		remaining := totalTablesWithData - tablesRestored
		svc.UpdateRestoreProgress("restoring", tbl.name, 0, 0, remaining, totalTablesWithData)

		if err := insertRows(tx, tbl.name, tbl.rows); err != nil {
			tx.Rollback()
			fieldLogger.WithError(err).Errorf("Failed to insert into %s", tbl.name)
			runErr = restoreFailed("backup_err_insert", tbl.name)
			return
		}
		fieldLogger.Infof("Restored %d rows into %s", len(tbl.rows), tbl.name)
	}
	if err := restoreZoneVPDLinks(tx, zoneLinks); err != nil {
		tx.Rollback()
		fieldLogger.WithError(err).Error("Failed to link zones to their VPD sensors")
		runErr = restoreFailed("backup_err_insert", "zones")
		return
	}

	if err := tx.Commit(); err != nil {
		fieldLogger.WithError(err).Error("Failed to commit reference data transaction")
		runErr = restoreFailed("backup_err_commit", "")
		return
	}
	fieldLogger.Info("Reference data restored, starting bulk data import")

	// Phase 2: insert large tables in batched multi-row INSERTs.
	// For SQLite, drop indexes first to avoid O(n log n) index maintenance
	// on every insert — they'll be recreated after the bulk load.
	sensorDataIndexes := []struct {
		name       string
		createStmt string
	}{
		{"idx_sensor_data_sensor_id_create_dt", "CREATE INDEX IF NOT EXISTS idx_sensor_data_sensor_id_create_dt ON sensor_data(sensor_id, create_dt)"},
		{"idx_sensor_data_create_dt", "CREATE INDEX IF NOT EXISTS idx_sensor_data_create_dt ON sensor_data(create_dt)"},
	}

	if model.IsSQLite() {
		for _, idx := range sensorDataIndexes {
			if _, err := exec.ExecContext(ctx, fmt.Sprintf("DROP INDEX IF EXISTS %s", idx.name)); err != nil {
				fieldLogger.WithError(err).Warnf("Could not drop index %s", idx.name)
			} else {
				fieldLogger.Infof("Dropped index %s for bulk import", idx.name)
			}
		}
	}

	for _, tbl := range insertOrder {
		if len(tbl.rows) == 0 || !largeTables[tbl.name] {
			continue
		}
		tablesRestored++
		remaining := totalTablesWithData - tablesRestored

		totalBatches := (len(tbl.rows) + insertBatchSize - 1) / insertBatchSize
		svc.UpdateRestoreProgress("restoring", tbl.name, 0, totalBatches, remaining, totalTablesWithData)

		if err := insertRowsBatchedWithProgress(ctx, svc, exec, tbl.name, tbl.rows, insertBatchSize, remaining, totalTablesWithData); err != nil {
			fieldLogger.WithError(err).Errorf("Failed to bulk insert into %s", tbl.name)
			runErr = restoreFailed("backup_err_bulk_insert", tbl.name)
			return
		}
		fieldLogger.Infof("Restored %d rows into %s (batched)", len(tbl.rows), tbl.name)
	}

	// Recreate indexes after bulk load (SQLite only — Postgres TRUNCATE
	// doesn't drop indexes so they're still there).
	if model.IsSQLite() {
		fieldLogger.Info("Recreating sensor_data indexes after bulk import")
		for _, idx := range sensorDataIndexes {
			if _, err := exec.ExecContext(ctx, idx.createStmt); err != nil {
				fieldLogger.WithError(err).Warnf("Could not recreate index %s", idx.name)
			} else {
				fieldLogger.Infof("Recreated index %s", idx.name)
			}
		}
	}

	// Phase 3: reset Postgres sequences.
	if model.IsPostgres() {
		svc.UpdateRestoreProgress("sequences", "", 0, 0, 0, totalTablesWithData)
		seqTables := []string{
			"settings", "api_keys", "zones", "breeder", "sensors", "sensor_data",
			"strain", "strain_lineage", "plant_status", "plant",
			"plant_status_log", "metric", "plant_measurements",
			"activity", "activity_metric", "plant_activity", "plant_images", "streams",
			"smoke_report_criterion", "smoke_report", "smoke_report_score",
		}
		for _, tbl := range seqTables {
			q := fmt.Sprintf(
				"SELECT setval(pg_get_serial_sequence('%s', 'id'), COALESCE(MAX(id), 1)) FROM %s",
				tbl, tbl,
			)
			if _, err := db.Exec(q); err != nil {
				fieldLogger.WithError(err).Debugf("Could not reset sequence for %s", tbl)
			}
		}
	}

	// ---- extract upload files ---------------------------------------------
	svc.UpdateRestoreProgress("extracting", "", 0, 0, 0, totalTablesWithData)

	uploadsDir := "uploads"

	// Re-open the zip from the in-memory body (the original zr may be stale
	// since we're in a different goroutine context, but we kept zipBody).
	zr2, err := zip.NewReader(bytes.NewReader(zipBody), int64(len(zipBody)))
	if err != nil {
		fieldLogger.WithError(err).Warn("Could not re-open zip for file extraction")
	} else {
		hasUploads := false
		for _, zf := range zr2.File {
			if strings.HasPrefix(zf.Name, "uploads/") && !strings.HasSuffix(zf.Name, "/") {
				hasUploads = true
				break
			}
		}

		if hasUploads {
			if err := os.RemoveAll(uploadsDir); err != nil {
				fieldLogger.WithError(err).Warn("Could not clean existing uploads dir")
			}

			var extractedBytes int64
			extractLimit := maxBackupSize
			extractAborted := false

			for _, zf := range zr2.File {
				if !strings.HasPrefix(zf.Name, "uploads/") || strings.HasSuffix(zf.Name, "/") {
					continue
				}
				dest := filepath.Join(".", zf.Name)
				if !strings.HasPrefix(filepath.Clean(dest), "uploads") {
					fieldLogger.Warnf("Skipping suspicious zip entry: %s", zf.Name)
					continue
				}

				// Check the declared uncompressed size before extraction
				if extractedBytes+int64(zf.UncompressedSize64) > extractLimit {
					fieldLogger.Errorf("Extraction limit exceeded: %d + %d > %d bytes",
						extractedBytes, zf.UncompressedSize64, extractLimit)
					extractAborted = true
					break
				}

				if err := os.MkdirAll(filepath.Dir(dest), os.ModePerm); err != nil {
					fieldLogger.WithError(err).Errorf("Failed to create dir for %s", dest)
					continue
				}

				rc, err := zf.Open()
				if err != nil {
					fieldLogger.WithError(err).Errorf("Failed to open zip entry %s", zf.Name)
					continue
				}

				out, err := os.Create(dest)
				if err != nil {
					rc.Close()
					fieldLogger.WithError(err).Errorf("Failed to create file %s", dest)
					continue
				}

				// Use a limited reader to enforce the cap even if the declared
				// size in the zip header is spoofed (decompression bomb defense).
				remaining := extractLimit - extractedBytes
				written, copyErr := io.Copy(out, io.LimitReader(rc, remaining+1))
				out.Close()
				rc.Close()

				if written > remaining {
					fieldLogger.Errorf("Extraction limit exceeded during write of %s", zf.Name)
					os.Remove(dest)
					extractAborted = true
					break
				}

				extractedBytes += written
				if copyErr != nil {
					fieldLogger.WithError(copyErr).Errorf("Failed to write file %s", dest)
				}
				filesRestored++
			}

			if extractAborted {
				runErr = fmt.Errorf("api_backup_extract_too_large")
				fieldLogger.Error("Restore aborted: extraction size limit exceeded")
				return
			}
		}
	}

	fieldLogger.Infof("Restore complete: %d files extracted", filesRestored)
	if svc.afterRestore != nil {
		svc.afterRestore()
	}

	// Reload in-memory config from the newly restored DB. The restore
	// replaced api_keys, so cached key checks no longer hold.
	ForgetVerifiedKeys(db)
	LoadSettings(db, store)
	if err := convertRestoredTimes(db, store); err != nil {
		fieldLogger.WithError(err).Error("Failed to convert restored times to UTC")
		runErr = restoreFailed("backup_err_convert_times", "")
	}
}

// convertRestoredTimes brings restored data to UTC storage. An archive made
// after the conversion carries the time_storage setting, and this does
// nothing; an older one is converted: wall times from its instance zone
// (just restored with its settings), system stamps from UTC, which is what
// SQLite and a default Postgres stamp in.
func convertRestoredTimes(db *sql.DB, store *config.Store) error {
	dialect := service.SQLite
	if model.IsPostgres() {
		dialect = service.Postgres
	}
	wall := chrono.NewZones(store.Timezone, nil).Instance()
	_, err := service.EnsureUTCStorage(context.Background(), db, dialect, wall, time.UTC)
	return err
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// seededTablesSafeToSkip is the explicit allow-list of tables that
// tablesToTruncate may leave untouched when the payload carries no rows for
// them. A table belongs here only if BOTH: (a) it is migration-seeded — a
// fresh database already has default rows in it that a restore should not
// destroy with nothing to put back — AND (b) it is newer than archives that
// exist in the wild, i.e. an old backup's JSON can genuinely omit it rather
// than legitimately describing it as emptied by the user.
//
// smoke_report_criterion is the only current member: it is the table whose
// truncate-with-nothing-to-restore bug this map exists to fix (see below).
// settings, plant_status, metric, activity, and api_keys are also
// migration-seeded, but every archive ever written already contains them —
// they don't need the allow-list and must not be added to it, because
// putting them here would make "the user emptied this on purpose" and "this
// archive predates the table" indistinguishable, which is exactly the
// problem this map avoids.
//
// When you add a new migration-seeded table: if it is old enough that every
// archive in the wild already contains it, leave it off this list — the
// normal truncate-then-insert behaviour is correct and desired for it. Add
// it here only if it is new enough that pre-existing archives can lack the
// key entirely.
var seededTablesSafeToSkip = map[string]bool{
	"smoke_report_criterion": true,
}

// tablesToTruncate filters truncateOrder down to the tables that must
// actually be truncated for this payload: every table EXCEPT one that is
// both empty in the payload AND on the seededTablesSafeToSkip allow-list.
// Shared by runRestore (this file) and ApplyBackupToDB (backup_archive.go)
// — both build their own truncateOrder/insertOrder pair, and routing the
// truncate loop in each through this one function is what keeps the two
// from silently diverging.
//
// This used to skip truncation for ANY table with zero payload rows, which
// is wrong: for a non-seeded table (plant, sensor_data, api_keys, ...), zero
// rows in the payload is a legitimate statement — "the archive's owner had
// none of this" — and a restore is supposed to replace the destination with
// exactly what the archive describes, including emptying it out. The broad
// version left the destination's old rows in place instead, which (a)
// resurrected data the archive said was gone, cross-linked against
// truncated-and-reinserted parent tables with different ids (a surviving
// plant ending up pointed at the wrong, freshly-restored strain), (b) turned
// the "skip sensor data import" option (payload.SensorData forced to nil at
// call time) into "keep the old install's sensor data" instead of "restore
// with none", and (c) cannot be made to hold on Postgres anyway:
// truncateOrder's ordering exists to satisfy FK constraints
// (children-before-parents), and TRUNCATE ... CASCADE on a parent removed
// from the list still cascades into children that were meant to be skipped.
// Narrowing the skip to an explicit, tiny allow-list keeps the one case it
// was built for fixed without reintroducing any of that.
//
// The semantically ideal fix would distinguish "this table's JSON key is
// absent" (old archive, predates the table) from "the key is present but
// empty" (archive's owner truly had zero rows) and skip only the former.
// That is not implemented: dumpTable (below) returns a nil slice for an
// empty table, and both a nil slice and an "absent key" serialise to JSON
// `null` — recovering the distinction would require dumpTable to always
// return a non-nil (possibly empty) slice plus a schema/manifest change to
// record which tables the archive's Isley version knew about. Left as a
// follow-up; the allow-list is the pragmatic fix for the one table that
// currently needs it.
func tablesToTruncate(truncateOrder []string, insertOrder []struct {
	name string
	rows []map[string]interface{}
}) []string {
	hasRows := make(map[string]bool, len(insertOrder))
	for _, t := range insertOrder {
		hasRows[t.name] = len(t.rows) > 0
	}
	kept := make([]string, 0, len(truncateOrder))
	for _, tbl := range truncateOrder {
		if hasRows[tbl] || !seededTablesSafeToSkip[tbl] {
			kept = append(kept, tbl)
		}
	}
	return kept
}

// dumpTable runs SELECT * on the given table and returns every row as a
// map[string]interface{}. Values are coerced to JSON-friendly types.
func dumpTable(db *sql.DB, table string) ([]map[string]interface{}, error) {
	rows, err := db.Query(fmt.Sprintf("SELECT * FROM %s", table)) //nolint:gosec
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	var result []map[string]interface{}
	for rows.Next() {
		vals := make([]interface{}, len(cols))
		ptrs := make([]interface{}, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]interface{}, len(cols))
		for i, col := range cols {
			row[col] = normaliseValue(vals[i])
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// normaliseValue converts sql-driver types to JSON-safe primitives.
func normaliseValue(v interface{}) interface{} {
	switch val := v.(type) {
	case []byte:
		return string(val)
	case time.Time:
		return val.Format(time.RFC3339)
	default:
		return val
	}
}

// insertRows inserts a slice of row-maps into the named table within the
// provided transaction. Column order is taken from the first row.
func insertRows(tx *sql.Tx, table string, rows []map[string]interface{}) error {
	if len(rows) == 0 {
		return nil
	}

	cols := columnsFromRow(rows[0])
	stmt := buildInsertStmt(table, cols)

	prepared, err := tx.Prepare(stmt)
	if err != nil {
		return fmt.Errorf("prepare %s: %w", table, err)
	}
	defer prepared.Close()

	for _, row := range rows {
		vals := rowValues(cols, row)
		if _, err := prepared.Exec(vals...); err != nil {
			return fmt.Errorf("insert into %s: %w", table, err)
		}
	}
	return nil
}

// bulkInserter is the minimal interface needed for batched inserts — satisfied
// by both *sql.DB and *sql.Conn so we can pin a connection for SQLite.
type bulkInserter interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// insertRowsBatchedWithProgress inserts rows into a large table with
// progress updates. For Postgres it uses multi-row INSERTs in chunks.
// For SQLite it uses a single prepared statement executed per-row inside
// one transaction — this avoids the overhead of parsing a massive SQL
// string with 20K+ parameters per batch, which the pure-Go modernc
// SQLite driver handles poorly at scale.
func insertRowsBatchedWithProgress(ctx context.Context, svc *BackupService, exec bulkInserter, table string, rows []map[string]interface{}, batchSize, tablesLeft, totalTables int) error {
	if len(rows) == 0 {
		return nil
	}

	cols := columnsFromRow(rows[0])
	totalRows := len(rows)
	totalBatches := (totalRows + batchSize - 1) / batchSize

	if model.IsSQLite() {
		return insertRowsPreparedWithProgress(ctx, svc, exec, table, cols, rows, batchSize, totalBatches, tablesLeft, totalTables)
	}

	// Postgres path: multi-row INSERT in batches (fast with lib/pq)
	tx, err := exec.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin bulk insert: %w", err)
	}
	resumeRollingAvg := func() error { return nil }
	if table == "sensor_data" {
		if resumeRollingAvg, err = pauseRollingAvgTrigger(tx); err != nil {
			tx.Rollback()
			return err
		}
	}

	for i := 0; i < totalRows; i += batchSize {
		end := i + batchSize
		if end > totalRows {
			end = totalRows
		}
		batch := rows[i:end]
		batchNum := i/batchSize + 1

		svc.UpdateRestoreProgress("restoring", table, batchNum, totalBatches, tablesLeft, totalTables)

		stmt, allVals := buildMultiRowInsert(table, cols, batch)
		if _, err := tx.Exec(stmt, allVals...); err != nil {
			tx.Rollback()
			return fmt.Errorf("insert into %s batch %d: %w", table, batchNum, err)
		}

		logger.Log.Infof("  %s: batch %d/%d (%d rows)", table, batchNum, totalBatches, len(batch))
	}
	if err := resumeRollingAvg(); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit bulk insert: %w", err)
	}
	return nil
}

// insertRowsPreparedWithProgress uses a single prepared INSERT statement
// executed once per row inside one transaction. This is dramatically faster
// on SQLite because: (1) the SQL is parsed/compiled once (tiny statement),
// (2) each Exec binds only N_cols values instead of thousands, and (3) the
// VDBE bytecode is cached across all executions.
func insertRowsPreparedWithProgress(ctx context.Context, svc *BackupService, exec bulkInserter, table string, cols []string, rows []map[string]interface{}, batchSize, totalBatches, tablesLeft, totalTables int) error {
	tx, err := exec.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin prepared insert: %w", err)
	}
	resumeRollingAvg := func() error { return nil }
	if table == "sensor_data" {
		if resumeRollingAvg, err = pauseRollingAvgTrigger(tx); err != nil {
			tx.Rollback()
			return err
		}
	}

	stmt := buildInsertStmt(table, cols)
	prepared, err := tx.Prepare(stmt)
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("prepare %s: %w", table, err)
	}
	defer prepared.Close()

	totalRows := len(rows)
	for i, row := range rows {
		vals := make([]interface{}, len(cols))
		for j, col := range cols {
			vals[j] = coerceJSONValue(row[col])
		}
		if _, err := prepared.Exec(vals...); err != nil {
			tx.Rollback()
			return fmt.Errorf("insert into %s row %d: %w", table, i, err)
		}

		// Update progress every batchSize rows
		if (i+1)%batchSize == 0 || i == totalRows-1 {
			batchNum := i/batchSize + 1
			svc.UpdateRestoreProgress("restoring", table, batchNum, totalBatches, tablesLeft, totalTables)
			logger.Log.Infof("  %s: batch %d/%d (%d rows)", table, batchNum, totalBatches, batchSize)
		}
	}

	if err := resumeRollingAvg(); err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit prepared insert: %w", err)
	}
	return nil
}

func columnsFromRow(row map[string]interface{}) []string {
	cols := make([]string, 0, len(row))
	for k := range row {
		cols = append(cols, k)
	}
	return cols
}

func buildInsertStmt(table string, cols []string) string {
	placeholders := make([]string, len(cols))
	for i := range cols {
		if model.IsPostgres() {
			placeholders[i] = fmt.Sprintf("$%d", i+1)
		} else {
			placeholders[i] = "?"
		}
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		table,
		strings.Join(cols, ", "),
		strings.Join(placeholders, ", "),
	)
}

func buildMultiRowInsert(table string, cols []string, rows []map[string]interface{}) (string, []interface{}) {
	colCount := len(cols)
	allVals := make([]interface{}, 0, colCount*len(rows))
	rowPlaceholders := make([]string, 0, len(rows))

	paramIdx := 1
	for _, row := range rows {
		ph := make([]string, colCount)
		for i, col := range cols {
			if model.IsPostgres() {
				ph[i] = fmt.Sprintf("$%d", paramIdx)
				paramIdx++
			} else {
				ph[i] = "?"
			}
			allVals = append(allVals, coerceJSONValue(row[col]))
		}
		rowPlaceholders = append(rowPlaceholders, "("+strings.Join(ph, ", ")+")")
	}

	stmt := fmt.Sprintf("INSERT INTO %s (%s) VALUES %s",
		table,
		strings.Join(cols, ", "),
		strings.Join(rowPlaceholders, ", "),
	)
	return stmt, allVals
}

func rowValues(cols []string, row map[string]interface{}) []interface{} {
	vals := make([]interface{}, len(cols))
	for i, col := range cols {
		vals[i] = coerceJSONValue(row[col])
	}
	return vals
}

func coerceJSONValue(v interface{}) interface{} {
	if n, ok := v.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return i
		}
		if f, err := n.Float64(); err == nil {
			return f
		}
		return n.String()
	}
	return v
}
