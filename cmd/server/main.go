package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/youmean-z/umean-server/internal/asset"
	"github.com/youmean-z/umean-server/internal/auth"
	"github.com/youmean-z/umean-server/internal/config"
	"github.com/youmean-z/umean-server/internal/daemon"
	httpapi "github.com/youmean-z/umean-server/internal/http"
	"github.com/youmean-z/umean-server/internal/post"
	"github.com/youmean-z/umean-server/internal/store"
	"github.com/youmean-z/umean-server/internal/tlsutil"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fatalRun(parseRunFlags(nil))
		return
	}

	switch args[0] {
	case "run":
		fatalRun(parseRunFlags(args[1:]))
	case "start":
		cfg, _, _ := parseFlags(args[1:])
		cfg.ApplyDefaults()
		if err := daemon.Start(daemon.NewPaths(cfg.DataDir), cfg.Port, cfg.HTTPS, nil); err != nil {
			log.Fatal(err)
		}
	case "stop":
		cfg := config.Load()
		if err := daemon.Stop(daemon.NewPaths(cfg.DataDir)); err != nil {
			log.Fatal(err)
		}
	case "restart":
		cfg, portSet, httpsSet := parseFlags(args[1:])
		if err := daemon.Restart(daemon.NewPaths(cfg.DataDir), cfg.Port, cfg.HTTPS, portSet, httpsSet, nil); err != nil {
			log.Fatal(err)
		}
	case "status":
		cfg := config.Load()
		daemon.Status(daemon.NewPaths(cfg.DataDir))
	case "help", "-h", "--help":
		printUsage()
	default:
		fatalRun(parseRunFlags(args))
	}
}

func fatalRun(cfg config.Config) {
	if err := runServer(cfg); err != nil {
		log.Fatal(err)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `umean-server — personal note sync server

Usage:
  umean-server                         foreground (HTTP :8080)
  umean-server run [--port N] [--https]
  umean-server start [--port N] [--https]
  umean-server stop
  umean-server restart [--port N] [--https]
  umean-server status

Env (all optional): UMEAN_PORT, UMEAN_HTTPS=1, UMEAN_DATA_DIR, …
Default login: admin / change-me
`)
}

func parseRunFlags(args []string) config.Config {
	cfg, _, _ := parseFlags(args)
	cfg.ApplyDefaults()
	return cfg
}

func parseFlags(args []string) (cfg config.Config, portSet, httpsSet bool) {
	cfg = config.Load()
	fs := flag.NewFlagSet("umean-server", flag.ExitOnError)
	port := fs.Int("port", 0, "listen port")
	https := fs.Bool("https", false, "enable HTTPS")
	_ = fs.Parse(args)

	for _, a := range args {
		if a == "--port" || strings.HasPrefix(a, "--port=") {
			portSet = true
		}
		if a == "--https" {
			httpsSet = true
		}
	}
	if portSet && *port > 0 {
		cfg.Port = *port
	}
	if httpsSet {
		cfg.HTTPS = true
	}
	_ = https // flag requires presence; value always true when set
	return cfg, portSet, httpsSet
}

func runServer(cfg config.Config) error {
	cfg.ApplyDefaults()

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	if err := os.MkdirAll(cfg.AssetsDir, 0o755); err != nil {
		return fmt.Errorf("create assets dir: %w", err)
	}
	if err := os.MkdirAll(cfg.PublicDir, 0o755); err != nil {
		return fmt.Errorf("create public dir: %w", err)
	}

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer db.Close()

	if err := store.Migrate(db); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := post.NewStore(db, asset.NewStore(db, cfg.AssetsDir), cfg.PublicDir).BackfillArticleOrder(); err != nil {
		return fmt.Errorf("backfill article order: %w", err)
	}

	if err := auth.NewAccount(db).EnsureDefaults(cfg.AdminUsername, cfg.AdminPass); err != nil {
		return fmt.Errorf("seed admin account: %w", err)
	}

	secret, err := auth.EnsureSessionSecret(db, cfg.SessionHMAC)
	if err != nil {
		return fmt.Errorf("session secret: %w", err)
	}
	cfg.SessionHMAC = secret

	r := httpapi.NewRouter(db, cfg)
	addr := cfg.ListenAddr()
	srv := &http.Server{Addr: addr, Handler: r}

	errCh := make(chan error, 1)
	go func() {
		var serveErr error
		if cfg.HTTPS {
			if err := tlsutil.EnsureCert(cfg.CertFile(), cfg.KeyFile(), cfg.ManagesOwnCerts()); err != nil {
				errCh <- fmt.Errorf("tls: %w", err)
				return
			}
			log.Printf("umean-server listening on https://0.0.0.0%s", addr)
			serveErr = srv.ListenAndServeTLS(cfg.CertFile(), cfg.KeyFile())
		} else {
			log.Printf("umean-server listening on http://0.0.0.0%s", addr)
			serveErr = srv.ListenAndServe()
		}
		if serveErr != nil && serveErr != http.ErrServerClosed {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return err
	case sig := <-quit:
		log.Printf("received %s, shutting down…", sig)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	// Wait for ListenAndServe goroutine to exit (or timeout already applied).
	select {
	case err := <-errCh:
		return err
	case <-time.After(time.Second):
		return nil
	}
}
