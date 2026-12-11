// Package store defines storage backends for reading previous release manifests
// and publishing new umbrella releases (localfs, GitHub Releases).
package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/u-root/prebuilt/manifest"
)

// ErrNotFound is returned by Reader.GetManifest when a release does not exist
// yet (for example, before the first release is published).
var ErrNotFound = errors.New("release not found")

const releaseNotesFilename = "RELEASE_NOTES.md"

// Asset describes a local file to attach to a release.
type Asset struct {
	Name        string
	Path        string
	ContentType string
}

// Reader reads previous release manifests and downloads blobs for promotion.
type Reader interface {
	// GetManifest fetches manifest.json for release (or "latest"). Returns
	// ErrNotFound if no such release exists.
	GetManifest(ctx context.Context, release string) (*manifest.Manifest, error)
	// Download streams the artifact blob at rawURL into dst.
	Download(ctx context.Context, rawURL string, dst io.Writer) error
	// AssetURL returns the canonical public download URL (or store-relative
	// path) for assetName inside release.
	AssetURL(release, assetName string) string
}

// Publisher reads previous releases and publishes new umbrella releases.
type Publisher interface {
	Reader
	// PublishRelease publishes release with manifest m, its generated
	// SHA256SUMS, all provided assets, and Markdown release notes.
	PublishRelease(ctx context.Context, release string, m *manifest.Manifest, assets []Asset, notes string) error
}

// preparePublish validates release, manifest m, and all asset names (rejecting
// duplicates and reserved release-metadata filenames), then encodes
// manifest.json and SHA256SUMS before any remote or local writes occur.
func preparePublish(release string, m *manifest.Manifest, assets []Asset) (manifestBytes, sumsBytes []byte, err error) {
	if err := manifest.ValidateRelease(release); err != nil {
		return nil, nil, err
	}
	if m == nil {
		return nil, nil, fmt.Errorf("manifest must not be nil")
	}
	if m.Release != release {
		return nil, nil, fmt.Errorf("manifest release %q does not match target release %q", m.Release, release)
	}
	seen := make(map[string]bool, len(assets))
	for _, a := range assets {
		if err := manifest.ValidateAssetName(a.Name); err != nil {
			return nil, nil, err
		}
		switch a.Name {
		case manifest.Filename, manifest.ChecksumsFilename, releaseNotesFilename:
			return nil, nil, fmt.Errorf("asset name %q collides with reserved release metadata", a.Name)
		}
		if seen[a.Name] {
			return nil, nil, fmt.Errorf("duplicate asset name %q", a.Name)
		}
		seen[a.Name] = true
	}
	var manifestBuf bytes.Buffer
	if err := manifest.Write(&manifestBuf, m); err != nil {
		return nil, nil, fmt.Errorf("invalid manifest: %w", err)
	}
	var sumsBuf bytes.Buffer
	if err := manifest.WriteSHA256SUMS(&sumsBuf, m); err != nil {
		return nil, nil, err
	}
	return manifestBuf.Bytes(), sumsBuf.Bytes(), nil
}
