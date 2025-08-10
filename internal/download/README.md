# Download Strategy Architecture

This package implements a flexible download strategy pattern that supports multiple download sources for development tools. The architecture allows for easy extension and provides robust fallback mechanisms.

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────┐
│                    Download Manager                         │
│  ┌─────────────────────────────────────────────────────┐   │
│  │            Strategy Factory                         │   │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────┐  │   │
│  │  │   Microsoft  │  │     Nexus    │  │   Auto   │  │   │
│  │  │   Strategy   │  │   Strategy   │  │ Strategy │  │   │
│  │  └──────────────┘  └──────────────┘  └──────────┘  │   │
│  └─────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
```

## Key Components

### 1. DownloadStrategy Interface
Defines the contract for all download implementations:
- `Download()` - Downloads a tool/version
- `IsAvailable()` - Checks if a tool/version is available
- `ListVersions()` - Lists available versions for a tool
- `GetInfo()` - Returns strategy metadata

### 2. Strategy Implementations

#### Microsoft Strategy
- Downloads directly from Microsoft sources
- Uses the existing detector logic for URL resolution
- Supports progress reporting and streaming downloads
- Higher priority in auto mode

#### Nexus Strategy
- Downloads from Nexus repository
- Integrates with existing Nexus client
- Supports enterprise artifact repositories
- Lower priority in auto mode (fallback)

#### Auto Strategy
- Automatically selects between available strategies
- Supports configurable priority ordering
- Provides fallback mechanisms
- Aggregates version lists from all sources

### 3. DownloadStrategyFactory
- Creates and manages strategy instances
- Handles strategy selection based on configuration
- Provides discovery of available strategies

### 4. Download Manager
- Central coordination point for all downloads
- Handles extraction and file management
- Provides progress reporting integration
- Supports testing and status reporting

## Configuration

The download system is configured through the main config.yaml file:

```yaml
download:
  mode: "auto"           # "nexus", "direct", or "auto"
  prefer_direct: true    # Prefer direct downloads in auto mode
  retry_count: 3         # Number of retry attempts
  timeout: 300           # Timeout in seconds

microsoft:
  user_agent: "MSBuild-Manager/1.2.0"
  api_timeout: 30
  max_file_size: 2147483648  # 2GB limit
  headers: {}
```

## Usage Examples

### Basic Download
```go
manager := download.NewManager(config)
ctx := context.Background()

err := manager.DownloadAndExtract(ctx, "dotnet", "8.0.0", progressReporter)
```

### Strategy-Specific Download
```go
err := manager.DownloadWithStrategy(ctx, "microsoft", "dotnet", "8.0.0", progressReporter)
```

### List Available Versions
```go
versions, err := manager.ListVersions(ctx, "dotnet")
```

### Test Connectivity
```go
results := manager.TestConnection(ctx)
for strategy, err := range results {
    if err != nil {
        log.Printf("Strategy %s failed: %v", strategy, err)
    }
}
```

## Extending the Architecture

### Adding New Download Sources

1. **Implement the DownloadStrategy interface**:
```go
type MyCustomStrategy struct {
    // implementation fields
}

func (s *MyCustomStrategy) Download(ctx context.Context, req *DownloadRequest) (*DownloadResponse, error) {
    // implementation
}
// ... implement other interface methods
```

2. **Register in the factory**:
```go
// In factory.go initializeStrategies()
f.strategies["mycustom"] = NewMyCustomStrategy(f.config)
```

3. **Update configuration structures** (if needed):
```go
// In config/config.go
type Config struct {
    // ... existing fields
    MyCustom struct {
        Setting1 string `yaml:"setting1"`
        Setting2 int    `yaml:"setting2"`
    } `yaml:"mycustom"`
}
```

### Adding New Interface Extensions

The architecture supports interface composition for additional capabilities:

```go
type StreamDownloadStrategy interface {
    DownloadStrategy
    DownloadStream(ctx context.Context, req *DownloadRequest) (io.ReadCloser, int64, error)
}

type ProgressDownloadStrategy interface {
    DownloadStrategy
    DownloadWithProgress(ctx context.Context, req *DownloadRequest, callback ProgressCallback) (*DownloadResponse, error)
}
```

## Error Handling

The system implements comprehensive error handling with context:
- Network errors with retry logic
- Timeout handling with configurable limits
- File size limits to prevent resource exhaustion
- Graceful fallback between strategies

## Testing

The architecture supports comprehensive testing through:
- Connection testing for all configured sources
- Availability checks for specific tools/versions
- Integration with the UI system for status reporting

## Integration Points

### UI Integration
- Progress reporting during downloads
- Status and error reporting
- Interactive strategy selection

### Command Integration
- Transparent integration with existing commands
- Backward compatibility with current CLI
- New commands for strategy management

### Configuration Integration
- Validation of strategy-specific settings
- Default value management
- Runtime configuration updates