package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf16"
)

const localProperties = "local.properties"

func setupSDK(src, dst string) bool {
	target := filepath.Join(dst, localProperties)
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return false
	}
	// By default check-ignore excludes tracked paths, including absent index entries.
	cmd := exec.Command("git", "--no-optional-locks", "-c", "core.hooksPath=/dev/null", "-C", dst, "check-ignore", "-q", "--", localProperties)
	if cmd.Run() != nil {
		return false
	}
	dir := sdkDirectory(src, sourceSDK(filepath.Join(src, localProperties)))
	if dir == "" {
		dir = sdkDirectory("", os.Getenv("ANDROID_HOME"))
	}
	if dir == "" {
		return false
	}
	var line strings.Builder
	line.WriteString("sdk.dir=")
	for _, u := range utf16.Encode([]rune(dir)) {
		switch {
		case u > 126:
			fmt.Fprintf(&line, "\\u%04x", u)
		case strings.ContainsRune(" \\:=#!", rune(u)):
			line.WriteByte('\\')
			line.WriteByte(byte(u))
		default:
			line.WriteByte(byte(u))
		}
	}
	line.WriteByte('\n')
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return false
	}
	_, err = f.WriteString(line.String())
	return f.Close() == nil && err == nil
}

func sdkDirectory(base, path string) string {
	if path == "" || !printable(path) {
		return ""
	}
	if !filepath.IsAbs(path) {
		if base == "" {
			return ""
		}
		path = base + "/" + path
	}
	// Check each component before cleaning .. so it cannot hide a link.
	dir := "/"
	for component := range strings.SplitSeq(path, "/") {
		dir = filepath.Join(dir, component)
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return ""
		}
	}
	return dir
}

func sourceSDK(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || opened.Sys().(*syscall.Stat_t).Nlink != 1 {
		return ""
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return ""
	}
	return parseSDK(string(data))
}

const whitespace = " \t\f"

// Join Java properties continuations before splitting at unescaped separators.
func parseSDK(data string) string {
	data = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\r", "\n")
	var logical strings.Builder
	var sdk string
	for part := range strings.SplitSeq(data, "\n") {
		part = strings.TrimLeft(part, whitespace)
		if logical.Len() == 0 && (strings.HasPrefix(part, "#") || strings.HasPrefix(part, "!")) {
			continue
		}
		if (len(part)-len(strings.TrimRight(part, "\\")))%2 == 1 {
			logical.WriteString(part[:len(part)-1])
			continue
		}
		logical.WriteString(part)
		line := logical.String()
		logical.Reset()
		i := 0
		for i < len(line) && !strings.ContainsRune(whitespace+"=:", rune(line[i])) {
			if line[i] == '\\' {
				i++
			}
			i++
		}
		value := strings.TrimLeft(line[i:], whitespace)
		if len(value) > 0 && (value[0] == '=' || value[0] == ':') {
			value = strings.TrimLeft(value[1:], whitespace)
		}
		key, ok := unescape(line[:i])
		if !ok {
			return ""
		}
		if key == "sdk.dir" {
			sdk, ok = unescape(value)
			if !ok {
				return ""
			}
		}
	}
	if logical.Len() != 0 {
		return ""
	}
	return sdk
}

// Properties.load(InputStream) reads Latin-1 bytes and UTF-16 escapes.
func unescape(s string) (string, bool) {
	var units []uint16
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			i++
			if i == len(s) {
				return "", false
			}
			c = s[i]
			switch c {
			case 'u':
				if len(s)-i < 5 {
					return "", false
				}
				n, err := strconv.ParseUint(s[i+1:i+5], 16, 16)
				if err != nil {
					return "", false
				}
				units = append(units, uint16(n))
				i += 4
				continue
			case 't':
				c = '\t'
			case 'f':
				c = '\f'
			case 'r':
				c = '\r'
			case 'n':
				c = '\n'
			}
		}
		units = append(units, uint16(c))
	}
	decoded := string(utf16.Decode(units))
	return decoded, !strings.ContainsRune(decoded, '\uFFFD')
}
