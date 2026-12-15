package catalog

import (
	"cmp"
	"crypto/mldsa"
	"encoding/base64"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// PublicKey is the dedicated catalog verification key set by release builds.
var PublicKey string

const MaxReleaseSize = 1 << 20

// MaxSignatureSize includes base64 padding and the publisher's trailing newline.
const MaxSignatureSize = (mldsa.MLDSA65SignatureSize+2)/3*4 + 1

var releaseRevision = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}\.[1-9][0-9]*$`)

// CompareRevisions compares date-and-counter catalog release revisions.
func CompareRevisions(a, b string) (int, error) {
	ad, ac, err := parseReleaseRevision(a)
	if err != nil {
		return 0, err
	}
	bd, bc, err := parseReleaseRevision(b)
	if err != nil {
		return 0, err
	}
	if ad != bd {
		return cmp.Compare(ad, bd), nil
	}
	return cmp.Compare(ac, bc), nil
}

func parseReleaseRevision(revision string) (string, uint64, error) {
	if releaseRevision.MatchString(revision) {
		date, counter, _ := strings.Cut(revision, ".")
		if _, err := time.Parse(time.DateOnly, date); err == nil {
			if value, err := strconv.ParseUint(counter, 10, 64); err == nil {
				return date, value, nil
			}
		}
	}
	return "", 0, fmt.Errorf("invalid catalog revision %q; expected YYYY-MM-DD.N", revision)
}

// DecodeRelease checks the schema and the revision used in release tags.
func DecodeRelease(data []byte) (Catalog, error) {
	if len(data) > MaxReleaseSize {
		return Catalog{}, fmt.Errorf("catalog exceeds size limit")
	}
	c, err := Decode(data)
	if err != nil {
		return Catalog{}, fmt.Errorf("invalid or incompatible catalog; this catalog may require a newer launcher: %w", err)
	}
	if _, _, err := parseReleaseRevision(c.Revision); err != nil {
		return Catalog{}, err
	}
	return c, nil
}

func VerifyRelease(data, signature []byte, key string) (Catalog, error) {
	rawKey, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil {
		return Catalog{}, fmt.Errorf("invalid catalog verification key; install an official release")
	}
	public, err := mldsa.NewPublicKey(mldsa.MLDSA65(), rawKey)
	if err != nil {
		return Catalog{}, fmt.Errorf("invalid catalog verification key; install an official release: %w", err)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil || mldsa.Verify(public, data, sig, nil) != nil {
		return Catalog{}, fmt.Errorf("catalog signature is invalid")
	}
	return DecodeRelease(data)
}
