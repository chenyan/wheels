package browser

import (
	"fmt"
	"time"

	"github.com/chenyan/wheels/flow"
	"github.com/chenyan/wheels/httpx/reqs"
	"github.com/chenyan/wheels/types"
)

var (
	RejectResources bool = true
)

const (
	EndpointMarkdown = "https://api.cloudflare.com/client/v4/accounts/%s/browser-rendering/markdown"
	EndpointHTML     = "https://api.cloudflare.com/client/v4/accounts/%s/browser-rendering/content"
	EnvVarAPIKey     = "CLOUDFLARE_API_KEY"
	EnvVarAccountID  = "CLOUDFLARE_ACCOUNT_ID"
)

type Client struct {
	APIKey    string
	AccountID string
}

type Response struct {
	Success bool   `json:"success"`
	Result  string `json:"result"`
}

func NewClient(apiKey, accountID string) *Client {
	return &Client{
		APIKey:    apiKey,
		AccountID: accountID,
	}
}

func NewClientWithEnv() *Client {
	return NewClient(flow.GetenvOrPanic(EnvVarAPIKey), flow.GetenvOrPanic(EnvVarAccountID))
}

func makeParams(url string) types.M {
	params := types.M{
		"url": url,
	}
	if RejectResources {
		params["rejectResourceTypes"] = []string{"image"}
		params["rejectRequestPattern"] = []string{"/^.*\\.(css)"}
	}
	return params
}

func (c *Client) GetBrowserMarkdown(url string) (string, error) {
	endpoint := fmt.Sprintf(EndpointMarkdown, c.AccountID)
	opts := &reqs.Opts{
		Timeout: 20 * time.Second,
		Headers: map[string]string{
			"Authorization": fmt.Sprintf("Bearer %s", c.APIKey),
		},
	}
	params := makeParams(url)
	resp := reqs.PostJSON2(
		endpoint,
		params,
		opts)
	if resp.Error != nil {
		return "", resp.Error
	}
	var response Response
	if err := resp.JSON(&response); err != nil {
		return "", err
	}
	if !response.Success {
		return "", fmt.Errorf("failed to get browser markdown: %s", response.Result)
	}
	return response.Result, nil
}

func (c *Client) GetBrowserHTML(url string) (string, error) {
	endpoint := fmt.Sprintf(EndpointHTML, c.AccountID)
	opts := &reqs.Opts{
		Timeout: 20 * time.Second,
		Headers: map[string]string{
			"Authorization": fmt.Sprintf("Bearer %s", c.APIKey),
		},
	}
	params := makeParams(url)
	resp := reqs.PostJSON2(
		endpoint,
		params,
		opts)
	if resp.Error != nil {
		return "", resp.Error
	}
	var response Response
	if err := resp.JSON(&response); err != nil {
		return "", err
	}
	if !response.Success {
		return "", fmt.Errorf("failed to get browser html: %s", response.Result)
	}
	return response.Result, nil
}
