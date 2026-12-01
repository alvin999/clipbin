package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
)

// DefaultImageCacheDir returns the OS-specific cache directory for clipboard PNG images.
func DefaultImageCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve user cache dir: %w", err)
	}
	return filepath.Join(base, "cliptonum", "images"), nil
}

// SaveImageCache writes PNG bytes to cacheDir named by SHA-256 hash and extracts image dimensions.
func SaveImageCache(cacheDir string, pngData []byte) (hash, filePath string, width, height int, err error) {
	if len(pngData) == 0 {
		return "", "", 0, 0, fmt.Errorf("empty image data")
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", "", 0, 0, fmt.Errorf("create image cache dir: %w", err)
	}

	sum := sha256.Sum256(pngData)
	hash = hex.EncodeToString(sum[:])
	filePath = filepath.Join(cacheDir, hash+".png")

	if _, statErr := os.Stat(filePath); os.IsNotExist(statErr) {
		if writeErr := os.WriteFile(filePath, pngData, 0o600); writeErr != nil {
			return "", "", 0, 0, fmt.Errorf("write cached image: %w", writeErr)
		}
	}

	if cfg, decErr := png.DecodeConfig(bytes.NewReader(pngData)); decErr == nil {
		width = cfg.Width
		height = cfg.Height
	}
	return hash, filePath, width, height, nil
}
