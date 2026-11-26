package internal

import (
	"net/http"

	"kellegous/jqmcp/internal/data"
)

type Client struct {
	dataDir    string
	downloader data.Downloader
	httpClient *http.Client
}

func NewClient(
	dataDir string,
	downloader data.Downloader,
	httpClient *http.Client,
) *Client {
	return &Client{
		dataDir:    dataDir,
		downloader: downloader,
		httpClient: httpClient,
	}
}

func (c *Client) DataDir() string {
	return c.dataDir
}

func (c *Client) Downloader() data.Downloader {
	return c.downloader
}

func (c *Client) HTTPClient() *http.Client {
	return c.httpClient
}
