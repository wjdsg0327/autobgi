package GachaLog

import (
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	cnAPI       = "https://public-operation-hk4e.mihoyo.com/gacha_info/api/getGachaLog"
	overseasAPI = "https://public-operation-hk4e-sg.hoyoverse.com/gacha_info/api/getGachaLog"
)

type fetchQuery struct {
	Pool  int
	Page  int
	Size  int
	EndID string
}

type gachaClient interface {
	Fetch(context.Context, fetchQuery) ([]apiRecord, string, error)
	Region() string
}

// fullSyncClient 标记需要完整遍历静态导出内容的客户端。
type fullSyncClient interface {
	IsFullSync() bool
}

type HTTPClient struct {
	baseURL *url.URL
	query   url.Values
	client  *http.Client
	region  string
	sleep   func(context.Context, time.Duration) error
	jitter  func() time.Duration
}

func NewHTTPClient(rawURL string) (*HTTPClient, error) {
	cleaned, err := cleanWishURL(rawURL)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(cleaned)
	if err != nil {
		return nil, ErrInvalidWishURL
	}
	query := u.Query()
	endpoint := cnAPI
	if strings.Contains(strings.ToLower(u.Host), "hoyoverse") || strings.Contains(strings.ToLower(u.Host), "-sg.") {
		endpoint = overseasAPI
	}
	apiURL, _ := url.Parse(endpoint)
	if query.Get("authkey_ver") == "" {
		query.Set("authkey_ver", "1")
	}
	if query.Get("lang") == "" {
		query.Set("lang", "zh-cn")
	}
	return &HTTPClient{
		baseURL: apiURL,
		query:   query,
		client:  &http.Client{Timeout: 20 * time.Second},
		region:  regionFromURL(u),
		sleep:   sleepContext,
		jitter: func() time.Duration {
			return time.Duration(200+rand.IntN(101)) * time.Millisecond
		},
	}, nil
}

func (c *HTTPClient) Region() string { return c.region }

func (c *HTTPClient) Fetch(ctx context.Context, request fetchQuery) ([]apiRecord, string, error) {
	if request.Page < 1 {
		request.Page = 1
	}
	if request.Size < 1 {
		request.Size = 20
	}
	if request.EndID == "" {
		request.EndID = "0"
	}
	if c.jitter != nil {
		if err := c.wait(ctx, c.jitter()); err != nil {
			return nil, "", err
		}
	}

	query := cloneValues(c.query)
	query.Set("gacha_type", strconv.Itoa(request.Pool))
	query.Set("page", strconv.Itoa(request.Page))
	query.Set("size", strconv.Itoa(request.Size))
	query.Set("end_id", request.EndID)
	u := *c.baseURL
	u.RawQuery = query.Encode()

	httpClient := c.client
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, "", &gachaError{Kind: errorResponse, Cause: err}
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			if attempt+1 < maxAttempts {
				if sleepErr := c.wait(ctx, retryDelay(attempt)); sleepErr != nil {
					return nil, "", sleepErr
				}
				continue
			}
			return nil, "", &gachaError{Kind: errorUpstreamNet, Cause: err}
		}

		if resp.StatusCode != http.StatusOK {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
			_ = resp.Body.Close()
			if isTransientHTTPStatus(resp.StatusCode) && attempt+1 < maxAttempts {
				if sleepErr := c.wait(ctx, retryDelay(attempt)); sleepErr != nil {
					return nil, "", sleepErr
				}
				continue
			}
			return nil, "", &gachaError{Kind: errorUpstreamHTTP, HTTPStatus: resp.StatusCode}
		}

		var payload apiResponse
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload)
		_ = resp.Body.Close()
		if decodeErr != nil {
			return nil, "", &gachaError{Kind: errorResponse, Cause: decodeErr}
		}
		if payload.RetCode != 0 {
			if isAuthkeyFailure(payload.RetCode, payload.Message) {
				return nil, "", &gachaError{Kind: errorAuthkeyExpired, RetCode: payload.RetCode}
			}
			return nil, "", &gachaError{Kind: errorRemoteAPI, RetCode: payload.RetCode}
		}
		return payload.Data.List, payload.Data.Region, nil
	}
	return nil, "", &gachaError{Kind: errorUpstreamNet}
}

func (c *HTTPClient) wait(ctx context.Context, duration time.Duration) error {
	if duration <= 0 {
		return nil
	}
	if c.sleep != nil {
		return c.sleep(ctx, duration)
	}
	return sleepContext(ctx, duration)
}

func sleepContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func retryDelay(attempt int) time.Duration {
	if attempt <= 0 {
		return 500 * time.Millisecond
	}
	return time.Second
}

func isTransientHTTPStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func isAuthkeyFailure(code int, message string) bool {
	switch code {
	case -101, -100, -110, -10001:
		return true
	}
	message = strings.ToLower(message)
	return strings.Contains(message, "authkey") || strings.Contains(message, "auth key") || strings.Contains(message, "失效") || strings.Contains(message, "过期")
}

func cloneValues(values url.Values) url.Values {
	cloned := make(url.Values, len(values))
	for key, items := range values {
		cloned[key] = append([]string(nil), items...)
	}
	return cloned
}
