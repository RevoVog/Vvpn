package singbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Stats holds traffic totals and active connection count from the Clash API.
type Stats struct {
	UploadTotal   int64
	DownloadTotal int64
	Connections   int
}

// ClashClient queries sing-box's local Clash API for traffic statistics.
type ClashClient struct {
	baseURL string
	secret  string
	http    *http.Client
}

// NewClashClient creates a client targeting http://127.0.0.1:<port>.
func NewClashClient(port int, secret string) *ClashClient {
	return &ClashClient{
		baseURL: fmt.Sprintf("http://127.0.0.1:%d", port),
		secret:  secret,
		http: &http.Client{
			Timeout: 2 * time.Second,
			Transport: &http.Transport{
				Proxy: nil,
			},
		},
	}
}

type clashConnectionsResp struct {
	DownloadTotal int64             `json:"downloadTotal"`
	UploadTotal   int64             `json:"uploadTotal"`
	Connections   []json.RawMessage `json:"connections"`
}

// Connections fetches current totals and active connection count.
func (c *ClashClient) Connections(ctx context.Context) (Stats, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/connections", nil)
	if err != nil {
		return Stats{}, err
	}
	if c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Stats{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Stats{}, fmt.Errorf("clash api /connections returned HTTP %d", resp.StatusCode)
	}

	var body clashConnectionsResp
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Stats{}, err
	}
	return Stats{
		UploadTotal:   body.UploadTotal,
		DownloadTotal: body.DownloadTotal,
		Connections:   len(body.Connections),
	}, nil
}
