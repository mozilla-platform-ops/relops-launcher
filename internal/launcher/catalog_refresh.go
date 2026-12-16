package launcher

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mozilla-platform-ops/relops-launcher/internal/catalog"
	"github.com/mozilla-platform-ops/relops-launcher/internal/selfupdate"
)

const (
	catalogRefreshWorker   = "--internal-catalog-refresh"
	catalogRefreshInterval = 24 * time.Hour
	catalogRefreshMarker   = "catalog-refresh-attempt"
)

func catalogRefreshDue(cache string, now time.Time) bool {
	info, err := os.Stat(filepath.Join(cache, catalogRefreshMarker))
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	elapsed := now.Sub(info.ModTime())
	return elapsed < 0 || elapsed >= catalogRefreshInterval
}

func startCatalogRefresh() {
	if catalog.PublicKey == "" {
		return
	}
	cache, err := os.UserCacheDir()
	if err != nil || !catalogRefreshDue(filepath.Join(cache, "relops"), time.Now()) {
		return
	}
	executable, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(executable, catalogRefreshWorker)
	// A separate session lets the worker finish after a short CLI invocation
	// exits and keeps it off the caller's terminal.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

func refreshCatalogInBackground() {
	if catalog.PublicKey == "" {
		return
	}
	cache, err := os.UserCacheDir()
	if err == nil {
		_ = refreshCatalogIfDue(context.Background(), selfupdate.Config{Out: io.Discard}, filepath.Join(cache, "relops"), catalog.PublicKey)
	}
}

func refreshCatalogIfDue(ctx context.Context, config selfupdate.Config, cache, key string) error {
	if !catalogRefreshDue(cache, time.Now()) {
		return nil
	}
	if err := os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	unlock, err := lock(ctx, filepath.Join(cache, "catalog-refresh.lock"), 50*time.Millisecond)
	if err != nil {
		return err
	}
	defer unlock()
	if !catalogRefreshDue(cache, time.Now()) {
		return nil
	}
	// Record attempts even on failure so a network outage does not turn each
	// invocation into a retry. The explicit updater can still run immediately.
	if err := os.WriteFile(filepath.Join(cache, catalogRefreshMarker), []byte("\n"), 0600); err != nil {
		return err
	}
	return updateCatalog(ctx, config, cache, key)
}
