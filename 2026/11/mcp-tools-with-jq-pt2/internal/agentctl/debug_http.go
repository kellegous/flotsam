package agentctl

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
)

type debugTransport struct {
	next http.RoundTripper
}

func (t *debugTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body)), nil
		}
		fmt.Fprintf(os.Stderr, ">>> %s %s\n%s\n", req.Method, req.URL, body)
	}

	res, err := t.next.RoundTrip(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "<<< transport error: %v\n", err)
		return nil, err
	}

	fmt.Fprintf(os.Stderr, "<<< %s\n", res.Status)
	res.Body = &teeBody{ReadCloser: res.Body, w: os.Stderr}
	return res, nil
}

// teeBody copies everything read from the response body to w so that
// streamed events are visible as they arrive.
type teeBody struct {
	io.ReadCloser
	w io.Writer
}

func (b *teeBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		_, _ = b.w.Write(p[:n])
	}
	return n, err
}
