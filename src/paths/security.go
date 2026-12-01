package paths

import (
	"errors"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// absFunc is a variable that can be overridden in tests for filepath.Abs
var absFunc = filepath.Abs

// Path security errors per AI.md PART 5
var (
	ErrInvalidPath   = errors.New("invalid path")
	ErrPathTooLong   = errors.New("path too long")
	ErrPathTraversal = errors.New("path traversal attempt")
)

// validPathSegment allows only lowercase alphanumeric characters, hyphens,
// and underscores in configured identifiers and URL prefixes.
var validPathSegment = regexp.MustCompile(`^[a-z0-9_-]+$`)

// validFileSegment preserves case and dots in resource names while excluding
// hidden files and path separators.
var validFileSegment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// normalizePath handles multiple slashes, leading/trailing slashes, etc.
// Per AI.md PART 5 PATH SECURITY (NON-NEGOTIABLE)
func normalizePath(input string) string {
	// Handle empty
	if input == "" {
		return ""
	}

	// Use path.Clean to handle .., ., and //
	cleaned := path.Clean(input)

	// Strip leading/trailing slashes
	cleaned = strings.Trim(cleaned, "/")

	// Reject if still contains .. after cleaning (shouldn't happen, but be safe)
	if strings.Contains(cleaned, "..") {
		return ""
	}

	return cleaned
}

// validatePathSegment checks a single path segment (e.g., "admin" in "/admin/dashboard")
// Per AI.md PART 5 PATH SECURITY (NON-NEGOTIABLE)
func validatePathSegment(segment string) error {
	if segment == "" {
		return ErrInvalidPath
	}
	// Check for traversal before other validation
	if segment == "." || segment == ".." {
		return ErrPathTraversal
	}
	if len(segment) > 64 {
		return ErrPathTooLong
	}
	if !validPathSegment.MatchString(segment) {
		return ErrInvalidPath
	}
	return nil
}

// validatePath checks an entire path
// Per AI.md PART 5 PATH SECURITY (NON-NEGOTIABLE)
func validatePath(p string) error {
	if len(p) > 2048 {
		return ErrPathTooLong
	}

	// Check for traversal attempts before normalization
	if strings.Contains(p, "..") {
		return ErrPathTraversal
	}

	// Check each segment
	segments := strings.Split(strings.Trim(p, "/"), "/")
	for _, seg := range segments {
		if seg == "" {
			// Skip empty (from //)
			continue
		}
		if err := validatePathSegment(seg); err != nil {
			return err
		}
	}

	return nil
}

// SafePath normalizes and validates - returns error if invalid
// Per AI.md PART 5 PATH SECURITY (NON-NEGOTIABLE)
func SafePath(input string) (string, error) {
	if err := validatePath(input); err != nil {
		return "", err
	}
	return normalizePath(input), nil
}

// SafeResourcePath validates a relative file or resource path without
// rewriting its case or filename. Dots inside filenames are allowed, but
// hidden files, traversal segments, backslashes, and oversized paths are not.
func SafeResourcePath(input string) (string, error) {
	if len(input) > 2048 || strings.Contains(input, `\`) {
		return "", ErrPathTraversal
	}
	var kept []string
	for _, segment := range strings.Split(strings.Trim(input, "/"), "/") {
		if segment == "" {
			continue
		}
		if len(segment) > 255 || !validFileSegment.MatchString(segment) {
			return "", ErrInvalidPath
		}
		kept = append(kept, segment)
	}
	if len(kept) == 0 {
		return "", ErrInvalidPath
	}
	return strings.Join(kept, "/"), nil
}

// SafeFilePath ensures path stays within base directory
// Per AI.md PART 5 FILE PATH SECURITY (NON-NEGOTIABLE)
func SafeFilePath(baseDir, userPath string) (string, error) {
	// Validate user input with the file/resource contract, which permits
	// filename extensions, uppercase letters, and internal dots.
	safe, err := SafeResourcePath(userPath)
	if err != nil {
		return "", err
	}

	// Construct full path
	fullPath := filepath.Join(baseDir, safe)

	// Resolve to absolute
	absPath, err := absFunc(fullPath)
	if err != nil {
		return "", err
	}

	absBase, err := absFunc(baseDir)
	if err != nil {
		return "", err
	}

	// Verify path is still within base
	if !strings.HasPrefix(absPath, absBase+string(filepath.Separator)) && absPath != absBase {
		return "", ErrPathTraversal
	}

	return absPath, nil
}

// NormalizePath is a simple path normalizer (no validation)
// Use SafePath() for user input that needs validation
func NormalizePath(input string) string {
	return normalizePath(input)
}
