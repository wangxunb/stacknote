package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"stacknote/internal/api"
	"stacknote/internal/config"
	"stacknote/internal/database"
	"stacknote/internal/media"
	"stacknote/internal/store"
)

var version = "dev"

// viewRetentionDays 是 tutorial_views 明细的保留天数；后台图表只看最近 7 天，
// 保留 30 天给人工排查留余量，更早的记录由每小时清理任务删除。
const viewRetentionDays = 30

func main() {
	configPath := flag.String("config", "", "path to config.env")
	initOnly := flag.Bool("init-db", false, "create the database, apply migrations and exit")
	resetAdmin := flag.Bool("reset-admin", false, "reset the configured administrator password and exit")
	username := flag.String("username", "", "administrator username for -reset-admin")
	showVersion := flag.Bool("version", false, "print version")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.LoadFile(*configPath)
	if err != nil {
		logger.Error("configuration failed", "error", err.Error())
		os.Exit(1)
	}
	if cfg.ConfigPath != "" {
		logger.Info("configuration loaded", "path", cfg.ConfigPath)
	} else {
		logger.Warn("config.env was not found; using environment variables and defaults")
	}
	if cfg.SecretGenerated {
		logger.Warn("SESSION_SECRET is auto-generated; admin sessions will expire after restart")
	}

	initCtx, initCancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer initCancel()
	if err := database.Initialize(initCtx, cfg); err != nil {
		logger.Error("database initialization failed", "error", err.Error())
		os.Exit(1)
	}

	st, err := store.Open(cfg.DBDSN)
	if err != nil {
		logger.Error("database connection failed", "error", err.Error())
		os.Exit(1)
	}
	defer st.Close()

	if err := ensureInitialAdmin(initCtx, cfg, st, logger); err != nil {
		logger.Error("initial administrator setup failed", "error", err.Error())
		os.Exit(1)
	}

	if *resetAdmin {
		name := strings.TrimSpace(*username)
		if name == "" {
			name = cfg.AdminInitUser
		}
		if name == "" {
			logger.Error("administrator username is required; use -username or ADMIN_USERNAME")
			os.Exit(1)
		}
		password, err := readPassword()
		if err != nil {
			logger.Error("read password failed", "error", err.Error())
			os.Exit(1)
		}
		if len(password) < 12 || len(password) > 72 {
			logger.Error("password must contain 12-72 characters")
			os.Exit(1)
		}
		if err := st.ResetAdminPassword(initCtx, name, password); errors.Is(err, store.ErrNotFound) {
			logger.Error("administrator does not exist", "username", name)
			os.Exit(1)
		} else if err != nil {
			logger.Error("reset administrator password failed", "error", err.Error())
			os.Exit(1)
		}
		fmt.Println("administrator password reset:", name)
		return
	}

	if *initOnly {
		fmt.Println("database initialized:", cfg.DBName)
		return
	}

	mediaManager, err := media.New(cfg.StorageDir)
	if err != nil {
		logger.Error("storage initialization failed", "error", err.Error())
		os.Exit(1)
	}

	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	defer stopCleanup()
	go func() {
		st.DeleteExpiredSessions(cleanupCtx, time.Now())
		if pruned := st.PruneOldViews(cleanupCtx, time.Now(), viewRetentionDays); pruned > 0 {
			logger.Info("pruned old view records", "deleted", pruned, "retain_days", viewRetentionDays)
		}
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-cleanupCtx.Done():
				return
			case <-ticker.C:
				st.DeleteExpiredSessions(cleanupCtx, time.Now())
				if pruned := st.PruneOldViews(cleanupCtx, time.Now(), viewRetentionDays); pruned > 0 {
					logger.Info("pruned old view records", "deleted", pruned, "retain_days", viewRetentionDays)
				}
			}
		}
	}()

	app := api.New(cfg, st, mediaManager, logger)
	httpServer := newHTTPServer(cfg.Addr, app, logger)
	go func() {
		logger.Info("server started", "addr", cfg.Addr, "environment", cfg.Environment, "version", version)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err.Error())
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err.Error())
		_ = httpServer.Close()
	}
	logger.Info("server stopped")
}

func newHTTPServer(addr string, app *api.Server, logger *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
}

func ensureInitialAdmin(ctx context.Context, cfg config.Config, st *store.Store, logger *slog.Logger) error {
	count, err := st.CountAdmins(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if cfg.AdminInitUser == "" || cfg.AdminInitPass == "" {
		logger.Warn("no administrator exists; set ADMIN_USERNAME and ADMIN_PASSWORD in config.env")
		return nil
	}
	if err := st.CreateAdmin(ctx, cfg.AdminInitUser, cfg.AdminInitPass); err != nil {
		return err
	}
	logger.Info("initial administrator created", "username", cfg.AdminInitUser)
	return nil
}

func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Print("New password: ")
		first, err := term.ReadPassword(fd)
		fmt.Println()
		if err != nil {
			return "", err
		}
		fmt.Print("Confirm password: ")
		second, err := term.ReadPassword(fd)
		fmt.Println()
		if err != nil {
			return "", err
		}
		if string(first) != string(second) {
			return "", errors.New("passwords do not match")
		}
		return string(first), nil
	}
	return "", errors.New("password reset requires an interactive terminal")
}
