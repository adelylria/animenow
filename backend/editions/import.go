package editions

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

var (
	jkPath  = regexp.MustCompile(`^/([a-z0-9]+(?:-[a-z0-9]+)*)/((?:0|[1-9][0-9]{0,5})(?:\.[0-9]{1,3})?)/?$`)
	errPage = errors.New("pega la ficha de un episodio de jkanime.net o de Yohoho Scanlation en anime.fansubs.cat")
)

func validatePage(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 1024 || u.Scheme != "https" || u.User != nil ||
		strings.ContainsAny(raw, "%#\\") || u.ForceQuery {
		return nil, errPage
	}
	switch u.Host {
	case "jkanime.net":
		if u.RawQuery == "" && jkPath.MatchString(u.Path) {
			return u, nil
		}
	case "anime.fansubs.cat":
		if strings.TrimSuffix(u.Path, "/") == fansubsPath &&
			(u.RawQuery == "" || strings.HasPrefix(u.RawQuery, "f=") && fileID.MatchString(u.RawQuery[2:])) {
			return u, nil
		}
	}
	return nil, errPage
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	next, err := validatePage(req.URL.String())
	if err != nil || len(via) == 0 || len(via) > 3 {
		return errors.New("la fuente redirigió fuera de la ficha admitida")
	}
	first := via[0].URL
	if next.Host != first.Host || next.RawQuery != first.RawQuery ||
		strings.TrimSuffix(first.Path, "/") != strings.TrimSuffix(next.Path, "/") {
		return errors.New("la fuente redirigió a una ficha distinta")
	}
	return nil
}

// Import resolves only the public copies explicitly offered on the supplied catalog page.
func Import(ctx context.Context, rawURL string) ([]Edition, error) {
	return importPage(ctx, rawURL, http.DefaultTransport)
}

func importPage(ctx context.Context, rawURL string, transport http.RoundTripper) ([]Edition, error) {
	page, err := validatePage(rawURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("preparar consulta: %w", err)
	}
	req.Header.Set("Accept", "text/html")
	req.Header.Set("User-Agent", "animenow/1.0")
	client := &http.Client{Timeout: 15 * time.Second, Transport: transport, CheckRedirect: checkRedirect}
	resp, err := client.Do(req)
	if err != nil {
		// Avoid echoing raw redirect targets, including possible URL secrets.
		return nil, errors.New("no se pudo consultar la ficha: conexión interrumpida o redirección no admitida")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return nil, errors.New("la fuente rechazó la consulta (HTTP 403). Puedes añadir un enlace público de MEGA manualmente")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("la ficha no está disponible (HTTP %d)", resp.StatusCode)
	}
	const maxSize = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, errors.New("la descarga de la ficha quedó incompleta")
	}
	if len(body) > maxSize {
		return nil, errors.New("la ficha supera el tamaño admitido")
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("la fuente devolvió una ficha ilegible")
	}
	if page.Host == "jkanime.net" {
		return parseJK(page, doc)
	}
	return parseFansubs(page.Query().Get("f"), doc)
}
