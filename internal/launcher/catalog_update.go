package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mozilla-platform-ops/relops-launcher/internal/catalog"
	"github.com/mozilla-platform-ops/relops-launcher/internal/selfupdate"
)

const catalogTagPrefix = "catalog-"
const catalogCacheName = "signed-catalog.json"

// Storing the signed bytes and signature together makes a cache update atomic.
type signedCatalog struct {
	Data      []byte
	Signature []byte
}

func localCatalog() (catalog.Catalog, string, error) {
	bundled, err := catalog.Bundled()
	if err != nil {
		return catalog.Catalog{}, "", err
	}
	if catalog.PublicKey != "" {
		if cache, err := os.UserCacheDir(); err == nil {
			return selectCatalog(bundled, filepath.Join(cache, "relops"), catalog.PublicKey)
		}
	}
	return bundled, "Bundled catalog ", nil
}

func selectCatalog(bundled catalog.Catalog, cache, key string) (catalog.Catalog, string, error) {
	cached, err := readCachedCatalog(cache, key)
	if err == nil {
		order, err := catalog.CompareRevisions(cached.Revision, bundled.Revision)
		if err != nil {
			return catalog.Catalog{}, "", err
		}
		if order > 0 {
			return cached, "Cached catalog ", nil
		}
	}
	return bundled, "Bundled catalog ", nil
}

func readCachedCatalog(cache, key string) (catalog.Catalog, error) {
	file, err := os.Open(filepath.Join(cache, catalogCacheName))
	if err != nil {
		return catalog.Catalog{}, err
	}
	defer file.Close()
	const limit = 2 * catalog.MaxReleaseSize
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return catalog.Catalog{}, err
	}
	if len(data) > limit {
		return catalog.Catalog{}, errors.New("cached catalog exceeds size limit")
	}
	var signed signedCatalog
	if err := json.Unmarshal(data, &signed); err != nil {
		return catalog.Catalog{}, err
	}
	return catalog.VerifyRelease(signed.Data, signed.Signature, key)
}

func runUpdates(ctx context.Context, binary selfupdate.Config, cache, key string) error {
	if binary.Out == nil {
		binary.Out = io.Discard
	}
	binaryErr := selfupdate.Run(ctx, binary)
	if key == "" {
		return binaryErr
	}
	if cache == "" {
		userCache, err := os.UserCacheDir()
		if err != nil {
			return errors.Join(binaryErr, fmt.Errorf("locate catalog cache: %w", err))
		}
		cache = filepath.Join(userCache, "relops")
	}
	if err := updateCatalog(ctx, binary, cache, key); err != nil {
		return errors.Join(binaryErr, fmt.Errorf("catalog update: %w", err))
	}
	return binaryErr
}

func updateCatalog(ctx context.Context, config selfupdate.Config, cache, key string) error {
	bundled, err := catalog.Bundled()
	if err != nil {
		return err
	}
	current, _, err := selectCatalog(bundled, cache, key)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	revision, err := latestCatalogRevision(ctx, config, current.Revision)
	if err != nil {
		return err
	}
	if revision == current.Revision {
		fmt.Fprintf(config.Out, "Catalog %s is up to date\n", current.Revision)
		return nil
	}
	base := "https://github.com/" + selfupdate.Repository + "/releases/download/" + catalogTagPrefix + revision + "/"
	data, err := selfupdate.Download(ctx, config.Client, base+"catalog.json", catalog.MaxReleaseSize)
	if err != nil {
		return err
	}
	signature, err := selfupdate.Download(ctx, config.Client, base+"catalog.json.sig", catalog.MaxSignatureSize)
	if err != nil {
		return err
	}
	verified, err := catalog.VerifyRelease(data, signature, key)
	if err != nil {
		return err
	}
	if verified.Revision != revision {
		return errors.New("signed catalog revision does not match release tag")
	}
	if config.Check {
		fmt.Fprintf(config.Out, "Catalog %s available (installed: %s); run relops update\n", revision, current.Revision)
		return nil
	}
	if err := os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	unlock, err := lock(ctx, filepath.Join(cache, "catalog.lock"), 30*time.Second)
	if err != nil {
		return err
	}
	defer unlock()
	// Another update can finish while this one is downloading.
	current, _, err = selectCatalog(bundled, cache, key)
	if err != nil {
		return err
	}
	order, err := catalog.CompareRevisions(revision, current.Revision)
	if err != nil {
		return err
	}
	if order <= 0 {
		fmt.Fprintf(config.Out, "Catalog %s is up to date\n", current.Revision)
		return nil
	}
	if err := writeCachedCatalog(cache, signedCatalog{Data: data, Signature: signature}); err != nil {
		return err
	}
	fmt.Fprintf(config.Out, "Updated catalog to %s\n", revision)
	return nil
}

func latestCatalogRevision(ctx context.Context, config selfupdate.Config, current string) (string, error) {
	const pageSize = 100
	best := current
	for page := 1; page <= 100; page++ {
		url := fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=%d&page=%d", selfupdate.Repository, pageSize, page)
		data, err := selfupdate.Download(ctx, config.Client, url, 8<<20)
		if err != nil {
			return "", err
		}
		var releases []struct {
			Tag        string `json:"tag_name"`
			Draft      bool   `json:"draft"`
			Prerelease bool   `json:"prerelease"`
		}
		if err := json.Unmarshal(data, &releases); err != nil {
			return "", err
		}
		for _, release := range releases {
			revision, ok := strings.CutPrefix(release.Tag, catalogTagPrefix)
			if !ok || release.Draft || !release.Prerelease {
				continue
			}
			if order, err := catalog.CompareRevisions(revision, best); err == nil && order > 0 {
				best = revision
			}
		}
		if len(releases) < pageSize {
			return best, nil
		}
	}
	return "", errors.New("catalog release search exceeded page limit")
}

func writeCachedCatalog(cache string, signed signedCatalog) error {
	file, err := os.CreateTemp(cache, ".catalog-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := json.NewEncoder(file).Encode(signed); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(cache, catalogCacheName))
}
