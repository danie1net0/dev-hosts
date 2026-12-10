package httpclient

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	httpClient *http.Client
}

func New(timeout time.Duration) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: timeout},
	}
}

func (client *Client) Download(url string) ([]byte, error) {
	response, err := client.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("download from %s: %w", url, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download from %s with status %s", url, response.Status)
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("read response from %s: %w", url, err)
	}

	return body, nil
}

func (client *Client) Exists(url string) (bool, error) {
	response, err := client.httpClient.Head(url)
	if err != nil {
		return false, fmt.Errorf("check existence of %s: %w", url, err)
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusOK {
		return true, nil
	}

	if response.StatusCode == http.StatusNotFound {
		return false, nil
	}

	return false, fmt.Errorf("check existence of %s with status %s", url, response.Status)
}
