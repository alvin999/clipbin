package transform

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

var (
	nonDigitsRe  = regexp.MustCompile(`[^0-9]`)
	ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
	multiSpaceRe = regexp.MustCompile(`\s+`)
)

// NewDefaultRegistry returns a Registry preloaded with all built-in transformers.
func NewDefaultRegistry() *Registry {
	r := NewRegistry()

	r.Register(NewFunc(
		"digits-only",
		"僅保留數字 (Digits Only)",
		"移除所有非 0-9 字元，保留純數字內容",
		func(in string) (string, error) {
			return nonDigitsRe.ReplaceAllString(in, ""), nil
		},
	))

	r.Register(NewFunc(
		"trim-space",
		"修剪空白 (Trim Space)",
		"去除頭尾與每一行前後的多餘空白",
		func(in string) (string, error) {
			lines := strings.Split(strings.ReplaceAll(in, "\r\n", "\n"), "\n")
			for i, line := range lines {
				lines[i] = strings.TrimSpace(line)
			}
			return strings.TrimSpace(strings.Join(lines, "\n")), nil
		},
	))

	r.Register(NewFunc(
		"single-line",
		"合併單行 (Single Line)",
		"將所有換行與連續空白壓縮為單一空白",
		func(in string) (string, error) {
			return strings.TrimSpace(multiSpaceRe.ReplaceAllString(in, " ")), nil
		},
	))

	r.Register(NewFunc(
		"json-pretty",
		"JSON 美化 (JSON Pretty)",
		"將 JSON 字串格式化為易讀的 2 空格縮排",
		func(in string) (string, error) {
			var buf bytes.Buffer
			if err := json.Indent(&buf, []byte(strings.TrimSpace(in)), "", "  "); err != nil {
				return "", err
			}
			return buf.String(), nil
		},
	))

	r.Register(NewFunc(
		"json-minify",
		"JSON 壓縮 (JSON Minify)",
		"移除 JSON 中不必要的空白與換行",
		func(in string) (string, error) {
			var buf bytes.Buffer
			if err := json.Compact(&buf, []byte(strings.TrimSpace(in))); err != nil {
				return "", err
			}
			return buf.String(), nil
		},
	))

	r.Register(NewFunc(
		"url-encode",
		"URL 編碼 (URL Encode)",
		"將文字進行 Query String URL 編碼",
		func(in string) (string, error) {
			return url.QueryEscape(in), nil
		},
	))

	r.Register(NewFunc(
		"url-decode",
		"URL 解碼 (URL Decode)",
		"還原經過 URL 編碼的字串",
		func(in string) (string, error) {
			return url.QueryUnescape(in)
		},
	))

	r.Register(NewFunc(
		"base64-encode",
		"Base64 編碼 (Base64 Encode)",
		"將文字編碼為標準 Base64 字串",
		func(in string) (string, error) {
			return base64.StdEncoding.EncodeToString([]byte(in)), nil
		},
	))

	r.Register(NewFunc(
		"base64-decode",
		"Base64 解碼 (Base64 Decode)",
		"解碼標準 Base64 字串為原始文字",
		func(in string) (string, error) {
			decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(in))
			if err != nil {
				return "", err
			}
			return string(decoded), nil
		},
	))

	r.Register(NewFunc(
		"case-upper",
		"全部大寫 (UPPERCASE)",
		"將所有英文字母轉為大寫",
		func(in string) (string, error) {
			return strings.ToUpper(in), nil
		},
	))

	r.Register(NewFunc(
		"case-lower",
		"全部小寫 (lowercase)",
		"將所有英文字母轉為小寫",
		func(in string) (string, error) {
			return strings.ToLower(in), nil
		},
	))

	r.Register(NewFunc(
		"case-snake",
		"蛇形命名 (snake_case)",
		"將駝峰命名、空白或連字號轉為 snake_case",
		func(in string) (string, error) {
			return toSnakeCase(in), nil
		},
	))

	r.Register(NewFunc(
		"strip-ansi",
		"移除 ANSI 色碼 (Strip ANSI)",
		"清除終端機輸出中的 ANSI 顏色與控制碼",
		func(in string) (string, error) {
			return ansiEscapeRe.ReplaceAllString(in, ""), nil
		},
	))

	return r
}

func toSnakeCase(s string) string {
	var b strings.Builder
	runes := []rune(strings.TrimSpace(s))
	prevUnderscore := true // avoid leading underscore

	for i, r := range runes {
		if r == ' ' || r == '-' || r == '_' || r == '.' {
			if !prevUnderscore {
				b.WriteRune('_')
				prevUnderscore = true
			}
			continue
		}
		if unicode.IsUpper(r) {
			if i > 0 && !prevUnderscore {
				prev := runes[i-1]
				nextIsLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || nextIsLower {
					b.WriteRune('_')
				}
			}
			b.WriteRune(unicode.ToLower(r))
			prevUnderscore = false
			continue
		}
		b.WriteRune(unicode.ToLower(r))
		prevUnderscore = false
	}

	return strings.TrimRight(b.String(), "_")
}
