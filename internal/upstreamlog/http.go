package upstreamlog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	masked       = "***"
	maxBodyBytes = 256 << 10
	maxDepth     = 12
)

type requestIDKey struct{}
type jobIDKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func WithJobID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, jobIDKey{}, id)
}

// Do logs each HTTP attempt, including redirects, using a copy of the client
// so its transport, timeout and redirect policy are still shared or preserved.
func Do(client *http.Client, req *http.Request, service string) (*http.Response, error) {
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	loggedClient := *client
	loggedClient.Transport = loggingTransport{base: base, service: service, originalURL: *req.URL}
	return loggedClient.Do(req)
}

type loggingTransport struct {
	base        http.RoundTripper
	service     string
	originalURL url.URL
}

func (t loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := t.base.RoundTrip(req)
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	level := slog.LevelInfo
	if err != nil || status >= 400 {
		level = slog.LevelWarn
	}
	ctx := req.Context()
	logger := slog.Default()
	if !logger.Enabled(ctx, level) {
		return resp, err
	}

	path := req.URL.EscapedPath()
	redirectPath := path != t.originalURL.EscapedPath()
	if redirectPath {
		// A redirect target can contain a login challenge in its path.
		path = masked
	}
	attrs := []slog.Attr{
		slog.String("service", t.service),
		slog.String("method", req.Method),
		slog.String("host", req.URL.Host),
		slog.String("path", path),
		slog.Int("status", status),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	}
	if id := RequestID(ctx); id != "" {
		attrs = append(attrs, slog.String("request_id", id))
	}
	if id, _ := ctx.Value(jobIDKey{}).(string); id != "" {
		attrs = append(attrs, slog.String("job_id", id))
	}
	if !redirectPath && req.URL.Host == t.originalURL.Host && req.URL.RawQuery == t.originalURL.RawQuery {
		if query := req.URL.Query(); len(query) > 0 {
			attrs = append(attrs, slog.Any("query", formFields(query)))
		}
	}
	if req.Body != nil && req.Body != http.NoBody {
		attrs = append(attrs, slog.Any("request_body", bodyFields(req)))
	}
	if err != nil {
		kind := "transport_error"
		switch {
		case errors.Is(err, context.Canceled):
			kind = "canceled"
		case errors.Is(err, context.DeadlineExceeded):
			kind = "timeout"
		}
		attrs = append(attrs, slog.String("error_kind", kind))
	}
	logger.LogAttrs(ctx, level, "upstream_http", attrs...)
	return resp, err
}

func bodyFields(req *http.Request) any {
	if req.GetBody == nil || req.ContentLength > maxBodyBytes {
		return masked
	}
	body, err := req.GetBody()
	if err != nil {
		return masked
	}
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, maxBodyBytes+1))
	if err != nil || len(raw) > maxBodyBytes {
		return masked
	}
	mediaType, _, _ := mime.ParseMediaType(req.Header.Get("Content-Type"))
	switch mediaType {
	case "application/json":
		var value any
		if json.Unmarshal(raw, &value) == nil {
			return redact("", value, 0)
		}
	case "application/x-www-form-urlencoded":
		if fields, err := url.ParseQuery(string(raw)); err == nil {
			return formFields(fields)
		}
	}
	return masked
}

func formFields(values url.Values) map[string]any {
	fields := make(map[string]any, len(values))
	for key, value := range values {
		if len(value) == 1 {
			fields[key] = redact(key, value[0], 0)
		} else {
			fields[key] = map[string]int{"count": len(value)}
		}
	}
	return fields
}

// Mask scalar values by default. Only known non-secret values are allowed.
// Credential JSON strings are expanded to display their field names.
func redact(key string, value any, depth int) any {
	if depth >= maxDepth {
		return masked
	}
	switch v := value.(type) {
	case map[string]any:
		fields := make(map[string]any, len(v))
		for name, entry := range v {
			fields[name] = redact(name, entry, depth+1)
		}
		return fields
	case []any:
		elements := make([]any, len(v))
		for i, entry := range v {
			elements[i] = redact(key, entry, depth+1)
		}
		return elements
	case nil:
		return nil
	case bool:
		if key == "unified" {
			return v
		}
	case string:
		if v == "" {
			return v
		}
		switch key {
		case "auth_json", "cpa_auth_json":
			var fields map[string]any
			if json.Unmarshal([]byte(v), &fields) == nil && fields != nil {
				return redact(key, fields, depth+1)
			}
		case "auth_method":
			if v == "consumer" {
				return v
			}
		case "token_type":
			if strings.EqualFold(v, "Bearer") {
				return v
			}
		case "type":
			if v == "github_oauth" || v == "claude" {
				return v
			}
		case "provider", "vendor":
			if v == "agy" || v == "claude" || v == "copilot" {
				return v
			}
		case "expiry", "expired":
			if at, err := time.Parse(time.RFC3339Nano, v); err == nil {
				return at.Format(time.RFC3339Nano)
			}
		}
	}
	return masked
}
