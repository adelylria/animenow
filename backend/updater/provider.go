package updater

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

type releaseProvider struct {
	service *Service
}

// Provider lets Wails stage and apply releases found by this service.
func (s *Service) Provider() wailsupdater.Provider {
	return releaseProvider{service: s}
}

func (releaseProvider) Name() string { return "github" }

func (p releaseProvider) Check(ctx context.Context, req wailsupdater.CheckRequest) (*wailsupdater.Release, error) {
	s := p.service
	if !s.Current().Supported || req.CurrentVersion != s.version || platformAsset(req.Platform, req.Arch) != s.asset {
		return nil, ErrUnsupported
	}
	result := s.lookup(ctx, false)
	if result.err != nil || result.asset.address == "" {
		return nil, result.err
	}
	return &wailsupdater.Release{
		Version: result.tag,
		Artifact: wailsupdater.Artifact{
			Filename: s.asset,
			Filetype: strings.TrimPrefix(filepath.Ext(s.asset), "."),
			Platform: req.Platform,
			Arch:     req.Arch,
		},
		Verification: &wailsupdater.Verification{
			DigestAlgo: "sha256", Digest: result.asset.digest[:],
		},
	}, nil
}

func (p releaseProvider) Download(
	ctx context.Context,
	release *wailsupdater.Release,
	dst io.Writer,
	onProgress func(written, total int64),
) error {
	s := p.service
	if release == nil || !newerVersion(release.Version, s.version) || release.Artifact.Filename != s.asset {
		return ErrChanged
	}
	// Recheck before writing. A withdrawn release or a changed package should
	// never be installed through a confirmation for the previous release.
	result := s.lookup(ctx, true)
	if result.err != nil {
		return result.err
	}
	if result.tag != release.Version || !matchesPackage(release, result.asset) {
		return ErrChanged
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	return s.streamPackage(ctx, result.asset, dst, onProgress)
}

func matchesPackage(release *wailsupdater.Release, asset verifiedAsset) bool {
	verification := release.Verification
	return asset.address != "" && verification != nil &&
		verification.DigestAlgo == "sha256" && bytes.Equal(verification.Digest, asset.digest[:])
}

func (s *Service) streamPackage(
	ctx context.Context,
	asset verifiedAsset,
	dst io.Writer,
	onProgress func(written, total int64),
) error {
	response, err := s.get(ctx, asset.address)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	size := response.ContentLength
	if size == 0 || size > maxAssetBytes {
		return errors.New("GitHub download has an unexpected size")
	}
	var limit int64 = maxAssetBytes
	if size > 0 {
		limit = size
	}
	onProgress(0, max(0, size))
	written, err := io.Copy(dst, io.LimitReader(response.Body, limit))
	if err != nil {
		return fmt.Errorf("read GitHub package: %w", err)
	}
	if written == 0 || (size > 0 && written != size) {
		return errors.New("GitHub download has an unexpected size")
	}
	if written == limit {
		if _, err := io.CopyN(io.Discard, response.Body, 1); !errors.Is(err, io.EOF) {
			if err != nil {
				return fmt.Errorf("read GitHub package: %w", err)
			}
			return errors.New("GitHub download exceeds its expected size")
		}
	}
	onProgress(written, max(0, size))
	return nil
}
