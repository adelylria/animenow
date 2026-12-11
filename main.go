//go:build windows || darwin

package main

import (
	"embed"
	"errors"
	"html"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/updater"
	"github.com/adelylria/animenow/backend/webserver"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var frontend embed.FS

//go:embed frontend/embedded/jkanime-player.js
var jkPlayerScript string

//go:embed packaging/icon.png
var icon []byte

const width = 1220
const height = 810
const minWidth = 720
const minHeight = 510

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	instanceID, browserArgs, err := webviewTestOptions(os.Args[1:], cache)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		// WebView2 can paint its default white canvas before Wails sets a color.
		// Supply the opaque splash color before the native controller is created.
		if err := os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "FF141517"); err != nil {
			log.Print(err)
		}
	}
	app := application.New(application.Options{
		Name: "animenow",
		Icon: icon,
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath:   filepath.Join(cache, "animenow", "WebView2"),
			AdditionalBrowserArgs: browserArgs,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instanceID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if win, ok := application.Get().Window.GetByName("catalog"); ok {
					win.UnMinimise()
					win.Focus()
				}
			},
		},
		// The UI only uses the loopback HTTP server. Do not expose Wails
		// runtime endpoints, built-in calls or bindings to web content.
		Assets: application.AssetOptions{
			Middleware:     func(http.Handler) http.Handler { return http.NotFoundHandler() },
			DisableLogging: true,
		},
	})
	window := application.WebviewWindowOptions{
		Name:  "catalog",
		Width: width, Height: height, MinWidth: minWidth, MinHeight: minHeight,
		BackgroundColour: application.NewRGB(20, 21, 23),
		Windows: application.WindowsWindow{
			Theme:       application.Dark,
			DisableIcon: true,
		},
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionCamera:        application.PermissionDeny,
			application.PermissionMicrophone:    application.PermissionDeny,
			application.PermissionGeolocation:   application.PermissionDeny,
			application.PermissionNotifications: application.PermissionDeny,
			application.PermissionClipboardRead: application.PermissionDeny,
		},
	}
	if runtime.GOOS == "darwin" {
		window.Title = "animenow"
	}
	assets, err := fs.Sub(frontend, "frontend/dist")
	if err != nil {
		return err
	}
	updates, err := updater.NewDesktop(app.Updater)
	if err != nil {
		return err
	}
	server, err := webserver.Start(assets, app.Browser.OpenURL, updates)
	if err != nil {
		window.HTML = "<!doctype html><html lang=es><meta charset=utf-8><title>animenow</title>" +
			"<h1>No se pudo abrir animenow</h1><p>" + html.EscapeString(err.Error()) + "</p></html>"
		app.Window.NewWithOptions(window)
		return errors.Join(err, app.Run())
	}
	// On Windows, closing the last window ends Run without the shutdown
	// tasks, so the server is also closed on return. It closes only once.
	defer closeServer(server)
	app.OnShutdown(func() { closeServer(server) })
	server.PrefetchHome()
	window.URL = server.URL
	if runtime.GOOS == "windows" {
		// Wails registers WebView2 document scripts when starting from HTML.
		// Continue in the same WebView so the script also reaches player frames.
		window.JS = "(" + jkPlayerScript + ")(" + strconv.Quote(server.URL) + ")"
		window.HTML = `<!doctype html><meta charset="utf-8"><style>html{background:#141517}</style>` +
			`<meta http-equiv="refresh" content="0;url=` + html.EscapeString(server.URL) + `">`
	}
	catalog := app.Window.NewWithOptions(window)
	if runtime.GOOS == "windows" {
		bootstrapVideo(app, catalog, server.URL)
	}
	return app.Run()
}

// closeServer stops the server and keeps the counts for the next session. The
// app is closing, so a failure is only logged.
func closeServer(server *webserver.Server) {
	if err := server.Close(); err != nil {
		log.Print(err)
	}
}

func bootstrapVideo(app *application.App, catalog *application.WebviewWindow, origin string) {
	// WebView2 may need a top-level navigation to activate the streaming
	// worker. Use a hidden window with the same profile as the catalog.
	worker := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:   "video-bootstrap",
		URL:    origin + "/video-init.html",
		Hidden: true,
		Windows: application.WindowsWindow{
			HiddenOnTaskbar: true,
		},
	})
	expiry := time.AfterFunc(8*time.Second, worker.Close)
	catalog.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		expiry.Stop()
		worker.Close()
	})
	app.OnShutdown(func() { expiry.Stop() })
}

// The packaged-window harness can inspect a disposable profile on loopback.
// Normal launches don't enable debugging or share the harness's instance lock.
func webviewTestOptions(args []string, cache string) (string, []string, error) {
	const instance = "com.adelylria.animenow"
	for _, arg := range args {
		rawPort, ok := strings.CutPrefix(arg, "--test-webview-port=")
		if !ok {
			continue
		}
		port, err := strconv.ParseUint(rawPort, 10, 16)
		if err != nil || port == 0 {
			return "", nil, errors.New("puerto de pruebas no válido")
		}
		profile := filepath.Dir(cache)
		name := filepath.Base(profile)
		parent, err := filepath.EvalSymlinks(profile)
		if err != nil {
			return "", nil, err
		}
		temp, err := filepath.EvalSymlinks(os.TempDir())
		if err != nil {
			return "", nil, err
		}
		if !(strings.HasPrefix(name, "animenow-test-") || strings.HasPrefix(name, "animenow-public-")) ||
			!strings.EqualFold(filepath.Dir(parent), temp) ||
			!strings.EqualFold(filepath.Base(cache), "cache") ||
			!strings.EqualFold(filepath.Clean(os.Getenv("APPDATA")), filepath.Join(profile, "settings")) {
			return "", nil, errors.New("la inspección requiere un perfil temporal de pruebas independiente")
		}
		return instance + "." + name, []string{
			"--remote-debugging-address=127.0.0.1",
			"--remote-debugging-port=" + strconv.FormatUint(port, 10),
		}, nil
	}
	return instance, nil, nil
}
