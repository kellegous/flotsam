package noaa

import (
	"net/http"

	"kellegous/jqmcp/internal/data"
	"kellegous/jqmcp/internal/noaa/ghcnd"
	"kellegous/jqmcp/internal/noaa/internal"
	"kellegous/jqmcp/internal/noaa/ssodv2"
)

type ClientOptions struct {
	downloader data.Downloader
	httpClient *http.Client
}

type ClientOption func(*ClientOptions)

func WithDownloader(downloader data.Downloader) ClientOption {
	return func(c *ClientOptions) {
		c.downloader = downloader
	}
}

func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *ClientOptions) {
		c.httpClient = httpClient
	}
}

type Client interface {
	SSODV2() *ssodv2.Client
	GHCNd() *ghcnd.Client
}

type clientImpl struct {
	ssod *ssodv2.Client
	ghcn *ghcnd.Client
}

func NewClient(dataDir string, opts ...ClientOption) Client {
	o := &ClientOptions{
		downloader: data.NewDownloader(http.DefaultClient),
		httpClient: http.DefaultClient,
	}
	for _, opt := range opts {
		opt(o)
	}

	c := internal.NewClient(dataDir, o.downloader, o.httpClient)

	return &clientImpl{
		ssod: ssodv2.NewClient(c),
		ghcn: ghcnd.NewClient(c),
	}
}

func (c *clientImpl) SSODV2() *ssodv2.Client {
	return c.ssod
}

func (c *clientImpl) GHCNd() *ghcnd.Client {
	return c.ghcn
}
