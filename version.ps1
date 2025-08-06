#!/usr/bin/env pwsh
# Version Management Script for MS Dev Manager & Migrator (MDMM)

param(
    [string]$Action = "show",
    [string]$Version = ""
)

$versionFile = "version.txt"
$mainFile = "main.go"

function Show-Current-Version {
    if (Test-Path $versionFile) {
        $currentVersion = Get-Content $versionFile -Raw | ForEach-Object { $_.Trim() }
        Write-Host "Current version: $currentVersion" -ForegroundColor Green
    } else {
        Write-Host "version.txt not found" -ForegroundColor Red
    }
}

function Set-Version {
    param([string]$newVersion)
    
    if ([string]::IsNullOrEmpty($newVersion)) {
        Write-Host "Error: Version cannot be empty" -ForegroundColor Red
        return
    }
    
    # Validate version format (semantic versioning)
    if ($newVersion -notmatch '^\d+\.\d+\.\d+(-[\w\d]+)?$') {
        Write-Host "Error: Version must follow semantic versioning format (e.g., 1.0.0 or 1.0.0-beta)" -ForegroundColor Red
        return
    }
    
    # Update version.txt (for development reference)
    $newVersion | Out-File -FilePath $versionFile -Encoding UTF8 -NoNewline
    Write-Host "Updated version.txt to: $newVersion" -ForegroundColor Green
    
    # Update embedded AppVersion in main.go
    $content = Get-Content $mainFile -Raw
    $content = $content -replace 'AppVersion\s*=\s*"[^"]*"', "AppVersion = `"$newVersion`""
    
    # Update BuildDate in main.go
    $buildDate = Get-Date -Format "yyyy-MM-dd"
    $content = $content -replace 'BuildDate\s*=\s*"[^"]*"', "BuildDate  = `"$buildDate`""
    
    $content | Out-File -FilePath $mainFile -Encoding UTF8 -NoNewline
    Write-Host "Updated AppVersion in main.go to: $newVersion" -ForegroundColor Green
    Write-Host "Updated BuildDate in main.go to: $buildDate" -ForegroundColor Green
    
    # Rebuild the application
    Write-Host "Rebuilding application..." -ForegroundColor Yellow
    go build -o mdmm.exe main.go
    
    if ($LASTEXITCODE -eq 0) {
        Write-Host "Build successful!" -ForegroundColor Green
        Write-Host "Testing version..." -ForegroundColor Yellow
        .\mdmm.exe version
    } else {
        Write-Host "Build failed!" -ForegroundColor Red
    }
}

function Increment-Version {
    param([string]$type)
    
    if (-not (Test-Path $versionFile)) {
        Write-Host "version.txt not found, creating with version 1.0.0" -ForegroundColor Yellow
        Set-Version "1.0.0"
        return
    }
    
    $currentVersion = Get-Content $versionFile -Raw | ForEach-Object { $_.Trim() }
    
    if ($currentVersion -match '^(\d+)\.(\d+)\.(\d+)') {
        $major = [int]$matches[1]
        $minor = [int]$matches[2]
        $patch = [int]$matches[3]
        
        switch ($type) {
            "major" { $major++; $minor = 0; $patch = 0 }
            "minor" { $minor++; $patch = 0 }
            "patch" { $patch++ }
            default { Write-Host "Invalid increment type. Use: major, minor, or patch" -ForegroundColor Red; return }
        }
        
        $newVersion = "$major.$minor.$patch"
        Write-Host "Incrementing $type version: $currentVersion -> $newVersion" -ForegroundColor Cyan
        Set-Version $newVersion
    } else {
        Write-Host "Error: Invalid version format in version.txt" -ForegroundColor Red
    }
}

function Show-Help {
    Write-Host @"
Version Management Script for MDMM

Usage:
  .\version.ps1 show                    # Show current version
  .\version.ps1 set <version>           # Set specific version (e.g., 1.2.3)
  .\version.ps1 major                   # Increment major version (1.0.0 -> 2.0.0)
  .\version.ps1 minor                   # Increment minor version (1.0.0 -> 1.1.0)
  .\version.ps1 patch                   # Increment patch version (1.0.0 -> 1.0.1)
  .\version.ps1 help                    # Show this help

Examples:
  .\version.ps1 set 1.2.3               # Set version to 1.2.3
  .\version.ps1 patch                   # Increment patch version
  .\version.ps1 minor                   # Increment minor version

The script will automatically:
- Update version.txt with the new version
- Update BuildDate in main.go
- Rebuild the application
- Test the new version
"@ -ForegroundColor White
}

# Main execution
switch ($Action.ToLower()) {
    "show" { Show-Current-Version }
    "set" { Set-Version $Version }
    "major" { Increment-Version "major" }
    "minor" { Increment-Version "minor" }
    "patch" { Increment-Version "patch" }
    "help" { Show-Help }
    default { 
        Write-Host "Unknown action: $Action" -ForegroundColor Red
        Show-Help
    }
}
