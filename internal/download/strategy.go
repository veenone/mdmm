// Package download provides flexible download strategies for development tools
// supporting both Nexus repository and direct Microsoft downloads.
package download

import (
	"context"
	"io"
)

// DownloadRequest represents a download request with all necessary parameters.
type DownloadRequest struct {
	Tool    string            // Tool type: "msbuild", "dotnet", "netframework", "net"
	Version string            // Version to download
	Headers map[string]string // Optional HTTP headers
	Context context.Context   // Request context for cancellation
}

// DownloadResponse represents the response from a download operation.
type DownloadResponse struct {
	Data        []byte            // Downloaded content
	ContentType string            // Content type from response
	Filename    string            // Suggested filename
	Size        int64             // Content size in bytes
	Metadata    map[string]string // Additional metadata
}

// DownloadStrategy defines the interface for download implementations.
type DownloadStrategy interface {
	// Download downloads the specified tool and version
	Download(ctx context.Context, req *DownloadRequest) (*DownloadResponse, error)
	
	// IsAvailable checks if the tool and version are available from this source
	IsAvailable(ctx context.Context, tool, version string) (bool, error)
	
	// ListVersions lists available versions for a tool from this source
	ListVersions(ctx context.Context, tool string) ([]string, error)
	
	// GetInfo returns information about this download source
	GetInfo() StrategyInfo
}

// StrategyInfo provides metadata about a download strategy.
type StrategyInfo struct {
	Name        string   // Strategy name (e.g., "nexus", "microsoft")
	Description string   // Human-readable description
	Priority    int      // Priority for fallback ordering (higher = more priority)
	SupportedTools []string // List of supported tool types
}

// ProgressCallback is called during download progress reporting.
type ProgressCallback func(downloaded, total int64)

// ProgressDownloadStrategy extends DownloadStrategy with progress reporting.
type ProgressDownloadStrategy interface {
	DownloadStrategy
	
	// DownloadWithProgress downloads with progress reporting
	DownloadWithProgress(ctx context.Context, req *DownloadRequest, callback ProgressCallback) (*DownloadResponse, error)
}

// StreamDownloadStrategy provides streaming download capabilities.
type StreamDownloadStrategy interface {
	DownloadStrategy
	
	// DownloadStream returns a reader for streaming download
	DownloadStream(ctx context.Context, req *DownloadRequest) (io.ReadCloser, int64, error)
}