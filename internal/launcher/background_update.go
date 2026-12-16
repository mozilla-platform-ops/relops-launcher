package launcher

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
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
	backgroundUpdateWorker   = "--internal-catalog-refresh"
	backgroundUpdateInterval = 24 * time.Hour
	catalogRefreshMarker     = "catalog-refresh-attempt"
)

// Set by the release build. A developer build can still be updated explicitly.
var automaticBinaryUpdates string

type backgroundUpdate struct {
	marker string
	run    func(context.Context) error
}

func backgroundUpdatesAllowed() bool {
	return os.Getenv("RELOPS_NO_AUTO_UPDATE") != "1" && os.Getenv("CI") == ""
}

func updateDue(marker string, now time.Time) bool {
	info, err := os.Stat(marker)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	elapsed := now.Sub(info.ModTime())
	return elapsed < 0 || elapsed >= backgroundUpdateInterval
}

func startBackgroundUpdates(version string) {
	cache, executable, err := backgroundUpdatePaths()
	if err != nil {
		return
	}
	for _, job := range scheduledUpdates(version, cache, executable) {
		if !updateDue(job.marker, time.Now()) {
			continue
		}
		cmd := exec.Command(executable, backgroundUpdateWorker)
		// A separate session keeps the worker off the caller's terminal and
		// lets it finish after a short invocation exits.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if cmd.Start() == nil {
			go func() { _ = cmd.Wait() }()
		}
		return
	}
}

func runBackgroundUpdates(version string) {
	cache, executable, err := backgroundUpdatePaths()
	if err != nil {
		return
	}
	for _, job := range scheduledUpdates(version, cache, executable) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		_ = job.runIfDue(ctx)
		cancel()
	}
}

func backgroundUpdatePaths() (cache, executable string, err error) {
	if !backgroundUpdatesAllowed() {
		return "", "", errors.New("background updates are disabled")
	}
	cache, err = os.UserCacheDir()
	if err != nil {
		return "", "", err
	}
	executable, err = os.Executable()
	return filepath.Join(cache, "relops"), executable, err
}

func scheduledUpdates(version, cache, executable string) []backgroundUpdate {
	var jobs []backgroundUpdate
	if catalog.PublicKey != "" {
		jobs = append(jobs, backgroundUpdate{
			marker: filepath.Join(cache, catalogRefreshMarker),
			run: func(ctx context.Context) error {
				return updateCatalog(ctx, selfupdate.Config{Out: io.Discard}, cache, catalog.PublicKey)
			},
		})
	}
	if target := automaticUpdateTarget(version, executable); target != "" {
		jobs = append(jobs, backgroundUpdate{
			marker: filepath.Join(cache, fmt.Sprintf("launcher-update-%x", sha256.Sum256([]byte(target)))),
			run: func(ctx context.Context) error {
				// The marker or installation may have changed since startup.
				if autoUpdateDestination(target) != target {
					return nil
				}
				return selfupdate.Run(ctx, selfupdate.Config{
					Current: version, Key: selfupdate.PublicKey, Executable: target, Automatic: true,
				})
			},
		})
	}
	return jobs
}

func automaticUpdateTarget(version, executable string) string {
	if automaticBinaryUpdates != "1" || selfupdate.PublicKey == "" || !selfupdate.SupportedPlatform() {
		return ""
	}
	if _, err := selfupdate.Version(version); err != nil {
		return ""
	}
	return autoUpdateDestination(executable)
}

func autoUpdateDestination(executable string) string {
	target, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return ""
	}
	if _, err := os.Lstat(target + selfupdate.AutomaticOptOutSuffix); !errors.Is(err, os.ErrNotExist) {
		return ""
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return ""
	}
	return target
}

func (job backgroundUpdate) runIfDue(ctx context.Context) error {
	if !updateDue(job.marker, time.Now()) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(job.marker), 0700); err != nil {
		return err
	}
	unlock, err := lock(ctx, job.marker+".lock", 50*time.Millisecond)
	if err != nil {
		return err
	}
	defer unlock()
	if !updateDue(job.marker, time.Now()) {
		return nil
	}
	// Record attempts even on failure so a network outage does not turn each
	// invocation into a retry. The explicit updater can still run immediately.
	if err := os.WriteFile(job.marker, []byte("\n"), 0600); err != nil {
		return err
	}
	return job.run(ctx)
}
