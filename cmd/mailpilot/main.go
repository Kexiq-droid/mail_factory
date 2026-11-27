package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/gofrs/flock"
	"github.com/mailpilot-app/mailpilot/internal/ai"
	"github.com/mailpilot-app/mailpilot/internal/api"
	"github.com/mailpilot-app/mailpilot/internal/backup"
	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/demo"
	"github.com/mailpilot-app/mailpilot/internal/engine"
	"github.com/mailpilot-app/mailpilot/internal/logging"
	"github.com/mailpilot-app/mailpilot/internal/mailservice"
	"github.com/mailpilot-app/mailpilot/internal/notify"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

func main() {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "MailPilot:", err)
		os.Exit(2)
	}
	if cfg.ShowVersion {
		fmt.Printf("MailPilot %s (%s, %s)\n", config.Version, config.Commit, config.BuildTime)
		return
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "MailPilot:", err)
		os.Exit(1)
	}
}

func run(cfg config.Config) error {
	dirs, err := config.EnsureDirs(cfg.DataDir)
	if err != nil {
		return err
	}
	logger, closeLog, err := logging.Open(dirs.Logs, cfg.Verbose)
	if err != nil {
		return err
	}
	defer closeLog()
	slog.SetDefault(logger)
	logger.Info("starting MailPilot", "version", config.Version, "data_dir", dirs.Root, "demo", cfg.Demo)

	lock := flock.New(filepath.Join(dirs.Root, "mailpilot.lock"))
	locked, err := lock.TryLock()
	if err != nil {
		return fmt.Errorf("acquire single-instance lock: %w", err)
	}
	if !locked {
		return alreadyRunning(dirs)
	}
	defer func() { _ = lock.Unlock() }()

	vault, err := security.NewVault(dirs.Root)
	if err != nil {
		return fmt.Errorf("initialize secret vault: %w", err)
	}
	if err := backup.ApplyPending(dirs); err != nil {
		return fmt.Errorf("apply pending restore: %w", err)
	}
	db, err := database.Open(context.Background(), dirs.Database)
	if err != nil {
		return err
	}
	defer db.Close()
	st := store.New(db, vault, dirs.Root)
	if cfg.Demo {
		if err := demo.SeedIfEmpty(context.Background(), st); err != nil {
			logger.Warn("demo seed failed", "error", err)
		} else {
			logger.Info("demo data ready")
		}
	}
	if paths, err := st.CleanupComposeAttachments(context.Background(), time.Now().Add(-24*time.Hour).UTC().Format(time.RFC3339Nano)); err != nil {
		logger.Warn("compose attachment cleanup failed", "error", err)
	} else {
		for _, path := range paths {
			if abs, err := dirs.SafeJoin(dirs.Root, path); err == nil {
				_ = os.Remove(abs)
			}
		}
	}
	auth, err := security.NewAuth()
	if err != nil {
		return err
	}
	presence := security.NewPresence(45 * time.Second)
	hub := api.NewHub()
	sendEngine := engine.New(st, hub)
	mailSvc := mailservice.New(st, dirs, hub)
	aiService := ai.New(st)
	sendEngine.AI = aiService
	backupSvc := backup.New(db, dirs, st)
	notifySvc := notify.New(st)

	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", cfg.ExplicitPort))
	if err != nil {
		return fmt.Errorf("listen on loopback: %w", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	publicHost := fmt.Sprintf("127.0.0.1:%d", port)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	shutdownCh := make(chan struct{}, 1)
	shutdown := func() {
		select {
		case shutdownCh <- struct{}{}:
		default:
		}
	}
	presence.OnEmpty = func() {
		_ = st.SetSetting(ctx, "sending.paused_by_presence", "true")
		_ = st.SetSetting(ctx, "sending.resume_required", "true")
		sendEngine.Pause("Нет активных вкладок")
		hub.Publish("presence", map[string]any{"tabs": 0, "sending_paused": true})
		st.Audit(ctx, "sending.paused.presence", "system", 0, `{"reason":"no_browser_clients"}`)
		logger.Warn("all browser clients disconnected; outbound sending paused")
	}
	presence.OnActive = func() {
		hub.Publish("presence", map[string]any{"tabs": presence.Count(), "sending_paused": true})
	}

	apiServer, err := api.New(api.Dependencies{
		Store: st, Auth: auth, Presence: presence, Hub: hub, DataDir: dirs.Root, Dirs: dirs,
		Host: publicHost, Version: config.Version, Commit: config.Commit, Demo: cfg.Demo,
		Queue: sendEngine, Mail: mailSvc, AI: aiService, Backups: backupSvc, Notify: notifySvc, OnShutdown: shutdown,
	})
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	errCh := make(chan error, 1)
	go func() {
		logger.Info("local server listening", "url", "http://"+publicHost)
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	launchURL := "http://" + publicHost + "/launch?token=" + auth.LaunchToken()
	sendEngine.Start(ctx)
	mailSvc.Start(ctx)
	go notifySvc.Run(ctx)
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				backupSvc.Auto(ctx)
			}
		}
	}()
	if err := writeRuntimeInfo(dirs.Root, publicHost, port); err != nil {
		logger.Warn("cannot write runtime information", "error", err)
	}
	if !cfg.NoBrowser {
		go func() {
			time.Sleep(350 * time.Millisecond)
			if err := openBrowser(launchURL); err != nil {
				logger.Error("cannot open browser", "error", err, "url", launchURL)
				fmt.Fprintln(os.Stderr, "Откройте вручную:", launchURL)
			}
		}()
	} else {
		fmt.Println("MailPilot:", launchURL)
	}

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	var serveErr error
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-shutdownCh:
			logger.Info("shutdown requested by user")
			break loop
		case sig := <-sigCh:
			logger.Info("shutdown requested by signal", "signal", sig.String())
			break loop
		case err := <-errCh:
			serveErr = err
			break loop
		case <-ticker.C:
			presence.Check(time.Now())
			auth.Cleanup()
		}
	}

	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer shutdownCancel()
	sendEngine.Stop()
	mailSvc.Stop()
	_ = httpServer.Shutdown(shutdownCtx)
	_ = db.Close()
	_ = os.Remove(filepath.Join(dirs.Root, "runtime.json"))
	logger.Info("MailPilot stopped")
	if serveErr != nil {
		return serveErr
	}
	return nil
}

func writeRuntimeInfo(root, host string, port int) error {
	info := map[string]any{
		"pid": os.Getpid(), "url": "http://" + host, "port": port,
		"version": config.Version, "started_at": time.Now().UTC().Format(time.RFC3339),
	}
	data, _ := json.Marshal(info)
	return os.WriteFile(filepath.Join(root, "runtime.json"), data, 0o600)
}

func alreadyRunning(dirs config.Dirs) error {
	data, err := os.ReadFile(filepath.Join(dirs.Root, "runtime.json"))
	if err == nil {
		var info struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(data, &info) == nil && info.URL != "" {
			_ = openBrowser(info.URL)
		}
	}
	return errors.New("MailPilot уже запущен")
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
