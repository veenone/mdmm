// Package nexus provides a client for interacting with Nexus Repository Manager,
// including functionality for uploading, downloading, and listing artifacts.
package nexus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/utils"
)

// Client represents a Nexus repository client.
type Client struct {
	config     *config.Config
	httpClient *http.Client
}

// NewClient creates a new Nexus client.
func NewClient(cfg *config.Config) *Client {
	return &Client{
		config:     cfg,
		httpClient: utils.RetryableHTTPClient(utils.DefaultRetryConfig()),
	}
}

// SearchResponse represents listing from Nexus.
type SearchResponse struct {
	Items []struct {
		Path string `json:"path"`
	} `json:"items"`
	ContinuationToken string `json:"continuationToken"`
}

// ListVersions lists available versions for a tool in the Nexus repository.
func (c *Client) ListVersions(tool string) ([]string, error) {
	url := fmt.Sprintf("https://%s/service/rest/v1/search?repository=%s&group=%s",
		c.config.Nexus.Host, c.config.Nexus.Repo, tool)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.SetBasicAuth(c.config.Nexus.Username, c.config.Nexus.Password)

	var allVersions []string
	continuationToken := ""

	for {
		reqURL := url
		if continuationToken != "" {
			reqURL += "&continuationToken=" + continuationToken
		}
		req.URL.RawQuery = strings.Split(reqURL, "?")[1]

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("failed to make request: %w", err)
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("nexus request failed with status: %d", resp.StatusCode)
		}

		var searchResp SearchResponse
		if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("failed to decode response: %w", err)
		}
		resp.Body.Close()

		for _, item := range searchResp.Items {
			parts := strings.Split(item.Path, "/")
			if len(parts) >= 2 {
				version := parts[1]
				if !contains(allVersions, version) {
					allVersions = append(allVersions, version)
				}
			}
		}

		if searchResp.ContinuationToken == "" {
			break
		}
		continuationToken = searchResp.ContinuationToken
	}

	return allVersions, nil
}

// DownloadArtifact downloads an artifact from the Nexus repository.
func (c *Client) DownloadArtifact(tool, version string) ([]byte, error) {
	url := fmt.Sprintf("https://%s/repository/%s/%s/%s/%s-%s.zip",
		c.config.Nexus.Host, c.config.Nexus.Repo, tool, version, tool, version)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.SetBasicAuth(c.config.Nexus.Username, c.config.Nexus.Password)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with status: %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	return data, nil
}

// UploadArtifact uploads an artifact to the Nexus repository.
func (c *Client) UploadArtifact(tool, version, filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	// Add the file
	part, err := writer.CreateFormFile("raw.asset1", filepath.Base(filePath))
	if err != nil {
		return fmt.Errorf("failed to create form file: %w", err)
	}
	_, err = io.Copy(part, file)
	if err != nil {
		return fmt.Errorf("failed to copy file: %w", err)
	}

	// Add the directory path
	err = writer.WriteField("raw.asset1.directory", fmt.Sprintf("/%s/%s", tool, version))
	if err != nil {
		return fmt.Errorf("failed to write directory field: %w", err)
	}

	err = writer.Close()
	if err != nil {
		return fmt.Errorf("failed to close writer: %w", err)
	}

	// Create the upload request
	url := fmt.Sprintf("https://%s/service/rest/v1/components?repository=%s",
		c.config.Nexus.Host, c.config.Nexus.Repo)

	req, err := http.NewRequest("POST", url, &body)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.SetBasicAuth(c.config.Nexus.Username, c.config.Nexus.Password)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to upload: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upload failed with status: %d", resp.StatusCode)
	}

	return nil
}

// contains checks if a string slice contains a specific string.
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}