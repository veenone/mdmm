package download

import (
	"context"
	"fmt"
	"io"

	"msbuild-manager/internal/config"
	"msbuild-manager/internal/nexus"
	"msbuild-manager/internal/utils"
)

// NexusStrategy implements download strategy using Nexus repository.
type NexusStrategy struct {
	client *nexus.Client
	config *config.Config
}

// NewNexusStrategy creates a new Nexus download strategy.
func NewNexusStrategy(cfg *config.Config) *NexusStrategy {
	return &NexusStrategy{
		client: nexus.NewClient(cfg),
		config: cfg,
	}
}

// Download downloads the specified tool and version from Nexus.
func (ns *NexusStrategy) Download(ctx context.Context, req *DownloadRequest) (*DownloadResponse, error) {
	data, err := ns.client.DownloadArtifact(req.Tool, req.Version)
	if err != nil {
		return nil, fmt.Errorf("nexus download failed: %w", err)
	}

	filename := fmt.Sprintf("%s-%s.zip", req.Tool, req.Version)
	
	return &DownloadResponse{
		Data:        data,
		ContentType: "application/zip",
		Filename:    filename,
		Size:        int64(len(data)),
		Metadata: map[string]string{
			"source": "nexus",
			"url":    ns.buildDownloadURL(req.Tool, req.Version),
		},
	}, nil
}

// DownloadWithProgress downloads with progress reporting.
func (ns *NexusStrategy) DownloadWithProgress(ctx context.Context, req *DownloadRequest, callback ProgressCallback) (*DownloadResponse, error) {
	// For simplicity, Nexus downloads are typically small enough that we don't need streaming
	// In a production implementation, you might want to modify the nexus client to support streaming
	response, err := ns.Download(ctx, req)
	if err != nil {
		return nil, err
	}

	// Report completion
	callback(response.Size, response.Size)
	return response, nil
}

// DownloadStream returns a reader for streaming download.
func (ns *NexusStrategy) DownloadStream(ctx context.Context, req *DownloadRequest) (io.ReadCloser, int64, error) {
	// This would require modifying the nexus client to support streaming
	// For now, we'll use a simple implementation
	resp, err := ns.Download(ctx, req)
	if err != nil {
		return nil, 0, err
	}

	reader := &streamReader{data: resp.Data}
	return reader, resp.Size, nil
}

// IsAvailable checks if the tool and version are available from Nexus.
func (ns *NexusStrategy) IsAvailable(ctx context.Context, tool, version string) (bool, error) {
	versions, err := ns.client.ListVersions(tool)
	if err != nil {
		return false, fmt.Errorf("failed to list versions: %w", err)
	}

	for _, v := range versions {
		if v == version {
			return true, nil
		}
	}
	
	return false, nil
}

// ListVersions lists available versions for a tool from Nexus.
func (ns *NexusStrategy) ListVersions(ctx context.Context, tool string) ([]string, error) {
	versions, err := ns.client.ListVersions(tool)
	if err != nil {
		return nil, fmt.Errorf("failed to list nexus versions: %w", err)
	}
	
	return utils.RemoveDuplicateVersions(versions), nil
}

// GetInfo returns information about this download source.
func (ns *NexusStrategy) GetInfo() StrategyInfo {
	return StrategyInfo{
		Name:        "nexus",
		Description: "Nexus Repository Manager",
		Priority:    100, // Lower priority than direct downloads for auto mode
		SupportedTools: []string{"msbuild", "dotnet", "netframework", "net"},
	}
}

// buildDownloadURL constructs the Nexus download URL.
func (ns *NexusStrategy) buildDownloadURL(tool, version string) string {
	return fmt.Sprintf("https://%s/repository/%s/%s/%s/%s-%s.zip",
		ns.config.Nexus.Host, ns.config.Nexus.Repo, tool, version, tool, version)
}

// streamReader implements io.ReadCloser for byte slices.
type streamReader struct {
	data   []byte
	offset int
}

func (sr *streamReader) Read(p []byte) (n int, err error) {
	if sr.offset >= len(sr.data) {
		return 0, io.EOF
	}
	
	n = copy(p, sr.data[sr.offset:])
	sr.offset += n
	return n, nil
}

func (sr *streamReader) Close() error {
	return nil
}