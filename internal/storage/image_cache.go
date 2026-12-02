package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// DefaultImageCacheDir returns the OS-specific cache directory for clipboard PNG images.
func DefaultImageCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve user cache dir: %w", err)
	}
	return filepath.Join(base, "clipbin", "images"), nil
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

// SaveImageFile writes PNG clipboard image bytes to targetPath, converting to JPEG when extension is .jpg/.jpeg.
func SaveImageFile(targetPath string, pngData []byte) error {
	if len(pngData) == 0 {
		return fmt.Errorf("圖片資料為空")
	}
	targetPath = strings.TrimSpace(targetPath)
	if targetPath == "" {
		return fmt.Errorf("輸出檔案路徑不可為空")
	}
	if dir := filepath.Dir(targetPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("建立目標資料夾失敗: %w", err)
		}
	}

	ext := strings.ToLower(filepath.Ext(targetPath))
	if ext == ".jpg" || ext == ".jpeg" {
		img, err := png.Decode(bytes.NewReader(pngData))
		if err != nil {
			return fmt.Errorf("解析 PNG 圖片失敗: %w", err)
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
			return fmt.Errorf("編碼 JPEG 圖片失敗: %w", err)
		}
		if err := os.WriteFile(targetPath, buf.Bytes(), 0o644); err != nil {
			return fmt.Errorf("寫入圖片檔案失敗: %w", err)
		}
		return nil
	}

	if err := os.WriteFile(targetPath, pngData, 0o644); err != nil {
		return fmt.Errorf("寫入圖片檔案失敗: %w", err)
	}
	return nil
}
