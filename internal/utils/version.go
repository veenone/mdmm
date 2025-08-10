// Package utils provides utility functions for version parsing, file operations,
// and other common tasks used throughout the MSBuild Manager tool.
package utils

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Version represents a parsed version number for comparison.
type Version struct {
	Major    int
	Minor    int
	Patch    int
	Build    int
	Prerelease string
	Original   string
}

// ParseVersion parses a version string into a Version struct.
func ParseVersion(versionStr string) Version {
	v := Version{Original: versionStr}
	
	// Remove 'v' prefix if present
	cleanVersion := strings.TrimPrefix(versionStr, "v")
	
	// Handle prerelease versions (e.g., "8.0.0-rc.1")
	parts := strings.Split(cleanVersion, "-")
	if len(parts) > 1 {
		v.Prerelease = strings.Join(parts[1:], "-")
		cleanVersion = parts[0]
	}
	
	// Split by dots
	segments := strings.Split(cleanVersion, ".")
	
	// Parse each segment
	for i, segment := range segments {
		if num, err := strconv.Atoi(segment); err == nil {
			switch i {
			case 0:
				v.Major = num
			case 1:
				v.Minor = num
			case 2:
				v.Patch = num
			case 3:
				v.Build = num
			}
		}
	}
	
	return v
}

// Compare compares two versions. Returns -1 if v < other, 0 if equal, 1 if v > other.
func (v Version) Compare(other Version) int {
	// Compare major
	if v.Major != other.Major {
		if v.Major < other.Major {
			return -1
		}
		return 1
	}
	
	// Compare minor
	if v.Minor != other.Minor {
		if v.Minor < other.Minor {
			return -1
		}
		return 1
	}
	
	// Compare patch
	if v.Patch != other.Patch {
		if v.Patch < other.Patch {
			return -1
		}
		return 1
	}
	
	// Compare build
	if v.Build != other.Build {
		if v.Build < other.Build {
			return -1
		}
		return 1
	}
	
	// Handle prerelease: release versions are greater than prerelease
	if v.Prerelease == "" && other.Prerelease != "" {
		return 1
	}
	if v.Prerelease != "" && other.Prerelease == "" {
		return -1
	}
	
	// Both have prerelease or neither do
	return strings.Compare(v.Prerelease, other.Prerelease)
}

// String returns the string representation of the version.
func (v Version) String() string {
	return v.Original
}

// SortVersions sorts a slice of version strings in ascending order.
func SortVersions(versions []string) []string {
	if len(versions) == 0 {
		return versions
	}
	
	// Create a slice of parsed versions
	type versionPair struct {
		original string
		parsed   Version
	}
	
	pairs := make([]versionPair, len(versions))
	for i, v := range versions {
		pairs[i] = versionPair{
			original: v,
			parsed:   ParseVersion(v),
		}
	}
	
	// Sort by parsed version
	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].parsed.Compare(pairs[j].parsed) > 0 // Descending order (newest first)
	})
	
	// Extract original strings
	result := make([]string, len(pairs))
	for i, pair := range pairs {
		result[i] = pair.original
	}
	
	return result
}

// RemoveDuplicateVersions removes duplicate version strings from a slice.
func RemoveDuplicateVersions(versions []string) []string {
	if len(versions) == 0 {
		return versions
	}
	
	seen := make(map[string]bool)
	result := make([]string, 0, len(versions))
	
	for _, version := range versions {
		if !seen[version] {
			seen[version] = true
			result = append(result, version)
		}
	}
	
	return result
}

// GetLatestVersion returns the latest version from a slice of version strings.
func GetLatestVersion(versions []string) string {
	if len(versions) == 0 {
		return ""
	}
	
	sorted := SortVersions(versions)
	return sorted[0] // First element is the newest after descending sort
}

// IsNewerVersion checks if version1 is newer than version2.
func IsNewerVersion(version1, version2 string) bool {
	v1 := ParseVersion(version1)
	v2 := ParseVersion(version2)
	return v1.Compare(v2) > 0
}

// FilterVersions filters versions based on a regex pattern.
func FilterVersions(versions []string, pattern string) ([]string, error) {
	if pattern == "" {
		return versions, nil
	}
	
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex pattern: %w", err)
	}
	
	var filtered []string
	for _, version := range versions {
		if re.MatchString(version) {
			filtered = append(filtered, version)
		}
	}
	
	return filtered, nil
}