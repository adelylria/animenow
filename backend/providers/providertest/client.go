package providertest

import (
	"io"
	"net/http"
	"strings"
)

type guideRoundTripper func(*http.Request) (*http.Response, error)

func (fn guideRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func Client(handler func(*http.Request) (int, string)) *http.Client {
	return &http.Client{Transport: guideRoundTripper(func(req *http.Request) (*http.Response, error) {
		status, body := handler(req)
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
}
