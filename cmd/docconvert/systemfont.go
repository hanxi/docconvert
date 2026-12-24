package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// fontCandidates lists the files searched for a Chinese fallback font. Tests
// replace it to control the result.
var fontCandidates = systemFontFiles

// systemFont returns the first candidate font that is a TrueType font with
// Chinese glyphs, together with its path.
func systemFont() ([]byte, string, error) {
	seen := make(map[string]bool)
	for _, path := range fontCandidates() {
		if seen[path] {
			continue
		}
		seen[path] = true
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxFontBytes {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		font, err := fontFromFile(data, true)
		if err != nil {
			continue
		}
		return font, path, nil
	}
	return nil, "", errNoFont
}

// systemFontFiles returns well known font locations first and then every
// file reported by fontconfig, which covers other distributions.
func systemFontFiles() []string {
	paths := knownFontFiles()
	if runtime.GOOS != "windows" {
		output, err := exec.Command("fc-list", "-f", "%{file}\n").Output()
		if err == nil {
			for _, line := range strings.Split(string(output), "\n") {
				if line = strings.TrimSpace(line); line != "" {
					paths = append(paths, line)
				}
			}
		}
	}
	return paths
}

func knownFontFiles() []string {
	switch runtime.GOOS {
	case "windows":
		dir := filepath.Join(os.Getenv("SystemRoot"), "Fonts")
		names := []string{"msyh.ttc", "msyh.ttf", "simhei.ttf", "simsun.ttc", "Deng.ttf", "simkai.ttf"}
		return inDirectory(dir, names)
	case "darwin":
		return []string{
			"/System/Library/Fonts/PingFang.ttc",
			"/System/Library/Fonts/STHeiti Light.ttc",
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/Library/Fonts/Arial Unicode.ttf",
		}
	default:
		return []string{
			"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
			"/usr/share/fonts/wqy-zenhei/wqy-zenhei.ttc",
			"/usr/share/fonts/wqy-microhei/wqy-microhei.ttc",
			"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
			"/usr/share/fonts/truetype/arphic/uming.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansSC-Regular.ttf",
			"/usr/share/fonts/google-noto-cjk/NotoSansSC-Regular.ttf",
		}
	}
}

func inDirectory(dir string, names []string) []string {
	paths := make([]string, 0, len(names))
	for _, name := range names {
		paths = append(paths, filepath.Join(dir, name))
	}
	return paths
}
