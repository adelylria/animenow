package updater

import (
	"context"
	"fmt"
	"time"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

// Desktop connects the release feed to Wails' verified staging and restart.
type Desktop struct {
	*Service
	engine *wailsupdater.Updater
}

func NewDesktop(engine *wailsupdater.Updater) (*Desktop, error) {
	service := New()
	status := service.Current()
	if status.Supported {
		err := engine.Init(wailsupdater.Config{
			CurrentVersion: status.CurrentVersion,
			Providers:      []wailsupdater.Provider{service.Provider()},
			Window:         wailsupdater.WindowNone,
		})
		if err != nil {
			return nil, fmt.Errorf("configure desktop updates: %w", err)
		}
	}
	return &Desktop{Service: service, engine: engine}, nil
}

func (d *Desktop) Stage(ctx context.Context, expected string) error {
	if !d.Current().Supported {
		return ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	release, err := d.engine.Check(ctx)
	if err != nil {
		return fmt.Errorf("check release before installation: %w", err)
	}
	if release == nil || release.Version != expected {
		return ErrChanged
	}
	if err := d.engine.DownloadAndInstall(ctx); err != nil {
		return fmt.Errorf("stage release: %w", err)
	}
	return nil
}

func (d *Desktop) Restart(ctx context.Context) error {
	return d.engine.Restart(ctx)
}
