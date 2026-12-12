// Package abgiRepos contains the local side of the ABGI repository bridge.
package abgiRepos

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Repository categories are deliberately kept in sync with the remote
// repository's four top-level directories.  The values are also used by the
// download endpoint, so callers cannot select an arbitrary User subdirectory.
const (
	CategoryJS      = "js"
	CategoryPathing = "pathing"
	CategoryCombat  = "combat"
	CategoryConfig  = "config"
)

var categoryUserDirectories = map[string]string{
	CategoryJS:      "JsScript",
	CategoryPathing: "AutoPathing",
	CategoryCombat:  "AutoFight",
	CategoryConfig:  "ScriptGroup",
}

var (
	errUnsupportedCategory  = errors.New("unsupported repository category")
	errInvalidBetterGIPath  = errors.New("BetterGIAddress is empty")
	errUnsafeRepositoryPath = errors.New("repository path escapes BetterGI User directory")
)

// SupportedCategories returns the stable set of categories accepted by the
// repository bridge.  A new slice is returned for each call so callers cannot
// mutate package state.
func SupportedCategories() []string {
	return []string{CategoryJS, CategoryPathing, CategoryCombat, CategoryConfig}
}

// ResolveCategoryRoot maps a repository category to its BetterGI User
// directory.  The returned path is local to betterGIAddress and does not
// expose any remote repository information.
func ResolveCategoryRoot(category, betterGIAddress string) (string, error) {
	directory, ok := categoryUserDirectories[strings.ToLower(strings.TrimSpace(category))]
	if !ok {
		return "", fmt.Errorf("%w: %q", errUnsupportedCategory, category)
	}

	base, err := normalizeBetterGIAddress(betterGIAddress)
	if err != nil {
		return "", err
	}

	userRoot := filepath.Join(base, "User")
	root := filepath.Join(userRoot, directory)
	// Keep this lexical check even when the directory does not exist yet.  It
	// protects against unexpected filepath behavior on a different volume.
	if !isWithinPath(userRoot, root) {
		return "", errUnsafeRepositoryPath
	}
	// A pre-existing junction/symlink in User must not redirect repository
	// downloads outside the configured BetterGI tree.
	resolvedBase, err := resolvePathAllowMissing(base)
	if err != nil {
		return "", fmt.Errorf("resolve BetterGI directory: %w", err)
	}
	resolvedUserRoot, err := resolvePathAllowMissing(userRoot)
	if err != nil {
		return "", fmt.Errorf("resolve BetterGI User directory: %w", err)
	}
	if !isWithinPath(resolvedBase, resolvedUserRoot) {
		return "", errUnsafeRepositoryPath
	}
	resolvedRoot, err := resolvePathAllowMissing(root)
	if err != nil {
		return "", fmt.Errorf("resolve repository category directory: %w", err)
	}
	if !isWithinPath(resolvedUserRoot, resolvedRoot) {
		return "", errUnsafeRepositoryPath
	}
	return root, nil
}

// ResolveTargetPath resolves a repository-relative path inside one category.
// Empty and "." paths are rejected here; callers that need a tree root should
// use ResolveCategoryRoot.  Absolute paths, drive-qualified paths, traversal
// components, Windows alternate data stream syntax, and symlink/junction
// escapes are rejected.
func ResolveTargetPath(category, relativePath, betterGIAddress string) (string, error) {
	root, err := ResolveCategoryRoot(category, betterGIAddress)
	if err != nil {
		return "", err
	}

	cleanRelative, err := validateRelativePath(relativePath)
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, cleanRelative)
	target, err = filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("resolve repository target: %w", err)
	}
	if !isWithinPath(root, target) {
		return "", errUnsafeRepositoryPath
	}

	// Resolve existing symlinks in the target and its nearest existing parent;
	// this also handles a not-yet-created file below a symlinked directory.
	resolvedRoot, err := resolvePathAllowMissing(root)
	if err != nil {
		return "", fmt.Errorf("resolve repository category directory: %w", err)
	}
	resolvedTarget, err := resolvePathAllowMissing(target)
	if err != nil {
		return "", fmt.Errorf("resolve repository target: %w", err)
	}
	if !isWithinPath(resolvedRoot, resolvedTarget) {
		return "", errUnsafeRepositoryPath
	}
	return target, nil
}

func normalizeBetterGIAddress(raw string) (string, error) {
	base := strings.TrimSpace(raw)
	if base == "" {
		return "", errInvalidBetterGIPath
	}
	// BetterGIAddress is normally absolute.  Abs also gives deterministic
	// behavior for tests and portable deployments that use a relative config.
	base, err := filepath.Abs(base)
	if err != nil {
		return "", fmt.Errorf("resolve BetterGIAddress: %w", err)
	}
	return filepath.Clean(base), nil
}

func validateRelativePath(raw string) (string, error) {
	if strings.IndexByte(raw, 0) >= 0 {
		return "", errors.New("repository path contains NUL")
	}
	if strings.ContainsAny(raw, "\r\n\t") {
		return "", errors.New("repository path contains control characters")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "." {
		return "", errors.New("repository file path cannot be empty")
	}

	// Normalize both separators before checking.  On Unix, filepath.IsAbs does
	// not recognize a Windows path, while this application can receive paths
	// produced on either platform.
	portable := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(portable, "/") || filepath.IsAbs(raw) || filepath.VolumeName(raw) != "" || windowsDrivePrefix(portable) {
		return "", errors.New("repository path must be relative")
	}
	parts := strings.Split(portable, "/")
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		trimmed := strings.TrimSpace(part)
		if trimmed == ".." || part == ".." {
			return "", errors.New("repository path contains traversal component")
		}
		// A colon is not valid in BetterGI filenames on Windows and can be used
		// to address an NTFS alternate data stream.
		if strings.Contains(part, ":") {
			return "", errors.New("repository path contains a volume or stream separator")
		}
		for _, r := range part {
			if unicode.IsControl(r) {
				return "", errors.New("repository path contains control characters")
			}
		}
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return "", errors.New("repository path contains a Windows-normalized name")
		}
	}

	clean := filepath.Clean(filepath.FromSlash(portable))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.IsAbs(clean) {
		return "", errUnsafeRepositoryPath
	}
	return clean, nil
}

func windowsDrivePrefix(value string) bool {
	return len(value) >= 2 && ((value[0] >= 'a' && value[0] <= 'z') || (value[0] >= 'A' && value[0] <= 'Z')) && value[1] == ':'
}

func isWithinPath(root, target string) bool {
	root = filepath.Clean(root)
	target = filepath.Clean(target)
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// resolvePathAllowMissing resolves all existing components of path and then
// appends missing components.  EvalSymlinks alone cannot validate a new file
// below a symlinked directory because it returns ENOENT for the final path.
func resolvePathAllowMissing(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	current := abs
	missing := make([]string, 0, 4)
	for {
		_, statErr := os.Lstat(current)
		if statErr == nil {
			resolved, evalErr := filepath.EvalSymlinks(current)
			if evalErr != nil {
				return "", evalErr
			}
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !errors.Is(statErr, os.ErrNotExist) {
			return "", statErr
		}
		parent := filepath.Dir(current)
		if parent == current {
			return abs, nil
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}
