package providerhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var megaHandle = regexp.MustCompile(`^[a-zA-Z0-9_-]{8}$`)
var megaNode = regexp.MustCompile(`^[a-z0-9-]+\.userstorage\.mega\.co\.nz$`)

func isMEGANode(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && megaNode.MatchString(u.Host) && u.RawQuery == "" && u.Fragment == ""
}

type MEGAFile struct {
	Size       int64  `json:"s"`
	Attributes string `json:"at"`
	Transfer   string `json:"g"`
	Error      int    `json:"e"`
}

// MEGAFileInfo obtains public file metadata and a short-lived transfer URL using
// only its handle. The decryption key never leaves the application.
func (s *Client) MEGAFileInfo(ctx context.Context, id string) (MEGAFile, error) {
	if !megaHandle.MatchString(id) {
		return MEGAFile{}, ErrInvalidInput
	}
	format := requestFormat{payload: `[{"a":"g","g":1,"ssl":2,"p":"` + id + `"}]`}
	body, err := s.fetch(ctx, "https://g.api.mega.co.nz/cs", 5*time.Minute, format)
	if err != nil {
		return MEGAFile{}, err
	}
	var result []json.RawMessage
	if err := json.Unmarshal(body, &result); err != nil || len(result) != 1 {
		return MEGAFile{}, ErrUnavailable
	}
	var info MEGAFile
	if err := json.Unmarshal(result[0], &info); err != nil {
		// MEGA returns a numeric code for an individual failed operation.
		if string(result[0]) == "-9" || string(result[0]) == "-16" {
			return MEGAFile{}, ErrNotFound
		}
		if string(result[0]) == "-17" {
			return MEGAFile{}, ErrRateLimited
		}
		return MEGAFile{}, ErrUnavailable
	}
	if info.Error == -17 {
		return MEGAFile{}, ErrRateLimited
	}
	if info.Error != 0 || info.Size < 16 || info.Attributes == "" || info.Transfer == "" {
		return MEGAFile{}, ErrUnavailable
	}
	return info, nil
}

// MEGAPrefix checks a provider-issued HTTPS endpoint using the SDK's range
// convention. Return a private copy so callers can decrypt it in place.
func (s *Client) MEGAPrefix(ctx context.Context, transfer string) ([]byte, error) {
	u, err := url.Parse(transfer)
	if err != nil || !isMEGANode(u) || u.Path == "" {
		return nil, ErrUnavailable
	}
	body, err := s.fetch(ctx, strings.TrimSuffix(transfer, "/")+"/0-15", 5*time.Minute, requestFormat{prefix: true})
	return bytes.Clone(body), err
}
