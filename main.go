package main

import (
	"context"
	"crypto/rand"
	"embed"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"isley/app"
	"isley/cannadb"
	"isley/config"
	"isley/handlers"
	"isley/logger"
	"isley/model"
	"isley/service"
	"isley/utils"
	"isley/watcher"
)

//go:embed model/migrations/sqlite/*.sql model/migrations/postgres/*.sql web/templates/**/*.html web/static/**/* utils/fonts/* VERSION
var embeddedFiles embed.FS

// trustedProxies trusts loopback, RFC-1918 private ranges, and the IPv6
// unique-local block (fc00::/7) so that c.ClientIP() returns the real
// client IP behind a reverse proxy. Users running without a proxy are
// unaffected.
var trustedProxies = []string{
	"127.0.0.1",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"::1",
	"fc00::/7",
}

func main() {
	logger.InitLogger()

	if len(os.Args) > 1 {
		os.Exit(runCommand(os.Args[1:]))
	}

	version := fmt.Sprintf("Isley %s", getVersion())
	logger.Log.Info("Starting application version:", version)

	// Expose the bare version to handlers for outbound User-Agent strings
	// (e.g. the CannaDB import client).
	cannadb.Version = getVersion()

	port := os.Getenv("ISLEY_PORT")
	if port == "" {
		port = "8080"
	}

	model.MigrateDB()
	model.InitDB()
	model.RunStartupMaintenance()
	dbDriver := model.GetDriver()
	version = fmt.Sprintf("%s-%s", version, dbDriver)

	utils.Init("en")

	db, err := model.GetDB()
	if err != nil {
		logger.Log.WithError(err).Fatal("Failed to open database for credential init")
	}

	// Seed default admin credentials if absent. Pass nil for the store
	// because the engine (and its Store) hasn't been constructed yet —
	// these rows are loaded into the Store by the LoadSettings call below.
	present, err := handlers.ExistsSetting(db, "auth_username")
	if err != nil {
		logger.Log.WithError(err).Error("Error checking if default admin credentials are present")
	} else if !present {
		handlers.UpdateSetting(db, nil, "auth_username", "admin")
		hashedPassword, _ := utils.HashPassword("isley")
		handlers.UpdateSetting(db, nil, "auth_password", hashedPassword)
		handlers.UpdateSetting(db, nil, "force_password_change", "true")
	}

	// Construct the per-process configuration store and load DB-backed
	// settings into it before any background work runs. The same store is
	// threaded into app.NewEngine, the watcher, and the grabber.
	configStore := config.NewStore()
	handlers.LoadSettings(db, configStore)

	if configStore.SensorRetention() <= 0 {
		logger.Log.Warn("Sensor data retention is disabled (sensor_retention_days = 0). " +
			"Sensor data will grow indefinitely. Consider setting a retention period " +
			"(e.g. 90 days) in Settings to prevent unbounded database growth.")
	}

	// Cancellable context for graceful shutdown of background goroutines.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Background services run inside this WaitGroup so shutdown can wait
	// for in-flight iterations to complete before exiting.
	var bgWG sync.WaitGroup

	// Resolve session secret. If unset, generate a random one and warn — sessions
	// will not survive a restart.
	sessionSecret := []byte(os.Getenv("ISLEY_SESSION_SECRET"))
	if len(sessionSecret) == 0 {
		logger.Log.Warn("ISLEY_SESSION_SECRET not set; generating a random session key (sessions will not survive restart)")
		sessionSecret = make([]byte, 32)
		if _, err := rand.Read(sessionSecret); err != nil {
			logger.Log.WithError(err).Fatal("Failed to generate random session key")
		}
	}

	if os.Getenv("GIN_MODE") == "" {
		// Default to release mode in production; override with GIN_MODE=debug.
		gin.SetMode(gin.ReleaseMode)
	}

	// Resolve the engine's path defaults up front so the grabber and the
	// HTTP handlers see exactly the same on-disk directories. NewEngine
	// applies the same rules internally; we apply them here too so we
	// can read the resolved FrameDir before constructing the engine.
	hstsMaxAge := 0
	if v := os.Getenv("ISLEY_HSTS_MAX_AGE"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 0 {
			logger.Log.WithField("ISLEY_HSTS_MAX_AGE", v).Warn("Ignoring invalid ISLEY_HSTS_MAX_AGE; expected non-negative integer (seconds)")
		} else {
			hstsMaxAge = parsed
		}
	}

	// The zone the database stamped times in before sessions were pinned
	// to UTC; the one-time UTC conversion needs it.
	serverZone, err := model.ServerTimeZone(context.Background())
	if err != nil {
		logger.Log.WithError(err).Fatal("Failed to read the database server's time zone")
	}

	engineCfg := app.ResolvePathDefaults(app.Config{
		DB:                    db,
		Assets:                embeddedFiles,
		Version:               version,
		SessionSecret:         sessionSecret,
		SecureCookies:         handlers.SecureCookies,
		HSTSMaxAge:            hstsMaxAge,
		HSTSIncludeSubdomains: strings.EqualFold(os.Getenv("ISLEY_HSTS_INCLUDE_SUBDOMAINS"), "true"),
		HSTSPreload:           strings.EqualFold(os.Getenv("ISLEY_HSTS_PRELOAD"), "true"),
		GuestMode:             configStore.GuestMode() == 1,
		TrustedProxies:        trustedProxies,
		DataDir:               "data",
		ConfigStore:           configStore,
		Dialect:               service.Dialect(model.GetDriver()),
		ReleaseVersion:        getVersion(),
		ServerTimeZone:        serverZone,
	})
	engine, services, err := app.NewEngineAndServices(engineCfg)
	if err != nil {
		logger.Log.WithError(err).Fatal("Failed to construct HTTP engine")
	}

	// The watcher records through the engine's services, so new sensors
	// and readings follow the same clock, zones and caches.
	w := watcher.New(db, configStore, services.Sensors)
	w.DetectWatering = services.Watering.Scan

	// Prune old sensor data once before the watcher loop kicks in.
	if err := w.PruneSensorData(); err != nil {
		logger.Log.WithError(err).Error("Initial sensor data prune failed")
	} else {
		logger.Log.Info("Initial sensor data prune completed")
	}

	bgWG.Add(1)
	go func() {
		defer bgWG.Done()
		w.Run(ctx)
	}()

	grabber := watcher.NewGrabber(configStore, engineCfg.FrameDir)
	bgWG.Add(1)
	go func() {
		defer bgWG.Done()
		grabber.Run(ctx)
	}()

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: engine,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Log.WithError(err).Fatal("HTTP server error")
		}
	}()

	logger.Log.WithField("port", port).Info("Server started")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Log.Info("Shutdown signal received, stopping gracefully...")

	cancel()
	bgWG.Wait()
	logger.Log.Info("Background goroutines stopped")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Log.WithError(err).Error("HTTP server forced to shutdown")
	}

	logger.Log.Info("Server exited cleanly")
}

func getVersion() string {
	data, err := embeddedFiles.ReadFile("VERSION")
	if err != nil {
		return "dev"
	}
	return strings.TrimSpace(string(data))
}
