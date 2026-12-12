package main

import (
	"context"
	"crypto/sha1"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"agentload/internal/snapshot"
)

func (a *trayApp) handleToolIconAPI(w http.ResponseWriter, r *http.Request) {
	rawTool := strings.TrimPrefix(r.URL.Path, "/api/tool-icon/")
	tool := normalizeToolIconName(rawTool)
	if tool == "" || strings.Contains(rawTool, "/") {
		http.NotFound(w, r)
		return
	}
	assetPath, ctype, ok := resolveEmbeddedToolIconFile(tool)
	if ok {
		serveEmbeddedFile(w, r, assetPath, ctype, true)
		return
	}
	filePath, ctype, ok := resolveToolIconFile(tool)
	if ok {
		serveLocalToolIcon(w, r, filePath, ctype)
		return
	}
	http.NotFound(w, r)
}

func (a *trayApp) handleHostAppIconAPI(w http.ResponseWriter, r *http.Request) {
	app, ok := a.observedHostAppFromRequest(r, "/api/host-app-icon/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	filePath, ctype, ok := resolveHostAppIconFile(app)
	if !ok {
		http.NotFound(w, r)
		return
	}
	serveLocalToolIcon(w, r, filePath, ctype)
}

func (a *trayApp) handleOpenHostAppAPI(w http.ResponseWriter, r *http.Request) {
	app, ok := a.observedHostAppFromRequest(r, "/api/open-host-app/")
	if !ok || strings.TrimSpace(app.BundlePath) == "" {
		http.NotFound(w, r)
		return
	}
	openHostApp := a.openHostAppFunc
	if openHostApp == nil {
		openHostApp = func(ctx context.Context, bundlePath string) ([]byte, error) {
			return exec.CommandContext(ctx, "/usr/bin/open", bundlePath).CombinedOutput()
		}
	}
	if _, err := openHostApp(r.Context(), app.BundlePath); err != nil {
		// `open` may include the full bundle path or other local diagnostics in
		// stderr. The endpoint is client-facing, so expose only a stable error.
		http.Error(w, "failed to open observed host app", http.StatusBadGateway)
		return
	}
	jsonResponse(w, http.StatusAccepted, map[string]any{
		"ok":   true,
		"name": app.Name,
		"pid":  app.PID,
	})
}

func (a *trayApp) observedHostAppFromRequest(r *http.Request, prefix string) (snapshot.HostApp, bool) {
	pid, ok := requestPID(r, prefix)
	if !ok {
		return snapshot.HostApp{}, false
	}
	snap, ok := a.snapshotForInternalUse(r.Context())
	if !ok {
		return snapshot.HostApp{}, false
	}
	for _, process := range snap.LiveProcesses {
		if app := process.HostApp; app != nil && app.PID == pid && validObservedHostApp(*app) {
			return *app, true
		}
	}
	for _, session := range snap.LiveSessions {
		for _, app := range session.HostApps {
			if app.PID == pid && validObservedHostApp(app) {
				return app, true
			}
		}
	}
	return snapshot.HostApp{}, false
}

func validObservedHostApp(app snapshot.HostApp) bool {
	if app.PID <= 0 || strings.TrimSpace(app.Name) == "" {
		return false
	}
	bundlePath := strings.TrimSpace(app.BundlePath)
	if bundlePath == "" {
		return true
	}
	cleaned := filepath.Clean(bundlePath)
	if !filepath.IsAbs(cleaned) || !strings.HasSuffix(cleaned, ".app") || strings.Contains(cleaned, "..") {
		return false
	}
	info, err := os.Stat(cleaned)
	return err == nil && info.IsDir()
}

func normalizeToolIconName(raw string) string {
	key := strings.TrimSpace(strings.ToLower(raw))
	key = strings.TrimSuffix(key, ".app")
	key = strings.ReplaceAll(key, "_", "-")
	switch key {
	case "codex", "codexl", "com.openai.codex":
		return "codex"
	case "trae", "traex", "trae-cli", "traecli":
		return "trae"
	case "karp", "warp", "warposs", "warp-oss":
		return "karp"
	case "claude", "claude-code", "claude-cli", "anthropic":
		return "claude"
	case "opencode", "opencode-ai":
		return "opencode"
	case "grok", "grok-cli":
		return "grok"
	case "gemini", "gemini-cli", "@google/gemini-cli":
		return "gemini"
	case "cursor":
		return "cursor"
	default:
		return ""
	}
}

var toolIconFiles = map[string][]string{
	"cursor": {
		"/Applications/Cursor.app/Contents/Resources/Cursor.icns",
	},
	"trae": {
		"/Applications/Trae.app/Contents/Resources/AppIcon.icns",
		"/Applications/Trae.app/Contents/Resources/icon.icns",
	},
	"karp": {
		"/Applications/Karp.app/Contents/Resources/WarpOss.icns",
	},
	"claude": {
		"/Applications/Claude.app/Contents/Resources/icon.icns",
		"/Applications/Claude.app/Contents/Resources/AppIcon.icns",
	},
}

var embeddedToolIconFiles = map[string][]string{
	"codex":    {"ui/tool-icons/codex.svg"},
	"trae":     {"ui/tool-icons/trae.svg"},
	"claude":   {"ui/tool-icons/claude.svg"},
	"opencode": {"ui/tool-icons/opencode.svg"},
	"gemini":   {"ui/tool-icons/gemini.svg"},
	"grok":     {"ui/tool-icons/grok.svg"},
}

func resolveToolIconFile(tool string) (string, string, bool) {
	return resolveIconFile(tool, toolIconFiles[tool])
}

func resolveHostAppIconFile(app snapshot.HostApp) (string, string, bool) {
	bundlePath := strings.TrimSpace(app.BundlePath)
	if bundlePath == "" {
		return "", "", false
	}
	resourcesDir := filepath.Join(bundlePath, "Contents", "Resources")
	candidates := []string{}
	for _, name := range bundleIconResourceNames(bundlePath) {
		name = strings.TrimSpace(name)
		if !filepath.IsLocal(name) {
			continue
		}
		if filepath.Ext(name) == "" {
			candidates = append(candidates, filepath.Join(resourcesDir, name+".icns"))
			candidates = append(candidates, filepath.Join(resourcesDir, name+".png"))
		}
		candidates = append(candidates, filepath.Join(resourcesDir, name))
	}
	for _, name := range []string{"AppIcon.icns", "appicon.icns", "Icon.icns", "icon.icns"} {
		candidates = append(candidates, filepath.Join(resourcesDir, name))
	}
	for _, pattern := range []string{"*.icns", "*.png", "*.jpg", "*.jpeg"} {
		matches, _ := filepath.Glob(filepath.Join(resourcesDir, pattern))
		candidates = append(candidates, matches...)
	}
	return resolveIconFile("host-"+safeIconCacheKey(app.Name), candidates)
}

func resolveIconFile(key string, candidates []string) (string, string, bool) {
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(candidate)) {
		case ".png":
			return candidate, "image/png", true
		case ".jpg", ".jpeg":
			return candidate, "image/jpeg", true
		case ".icns":
			if converted, err := cachedPNGForICNS(key, candidate); err == nil {
				return converted, "image/png", true
			}
		}
	}
	return "", "", false
}

func bundleIconResourceNames(bundlePath string) []string {
	infoPath := filepath.Join(bundlePath, "Contents", "Info.plist")
	commands := []string{
		"Print :CFBundleIconFile",
		"Print :CFBundleIcons:CFBundlePrimaryIcon:CFBundleIconFiles",
	}
	out := []string{}
	for _, command := range commands {
		output, err := exec.Command("/usr/libexec/PlistBuddy", "-c", command, infoPath).Output()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(output), "\n") {
			value := strings.TrimSpace(line)
			if value == "" || value == "Array {" || value == "}" || strings.HasSuffix(value, "Dict {") {
				continue
			}
			value = strings.Trim(value, `"'`)
			if value != "" {
				out = append(out, value)
			}
		}
	}
	return uniqueSortedStrings(out)
}

func safeIconCacheKey(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	key := strings.Trim(b.String(), "-")
	if key == "" {
		return "app"
	}
	return key
}

func resolveEmbeddedToolIconFile(tool string) (string, string, bool) {
	for _, candidate := range embeddedToolIconFiles[tool] {
		info, err := fs.Stat(uiAssets, candidate)
		if err != nil || info.IsDir() {
			continue
		}
		ctype := contentTypeFor(candidate)
		if ctype != "application/octet-stream" {
			return candidate, ctype, true
		}
	}
	return "", "", false
}

func serveLocalToolIcon(w http.ResponseWriter, r *http.Request, filePath, ctype string) {
	f, err := os.Open(filePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, filepath.Base(filePath), stat.ModTime(), f)
}

func cachedPNGForICNS(tool, source string) (string, error) {
	sourceInfo, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	cacheRoot, err := os.UserCacheDir()
	if err != nil || cacheRoot == "" {
		cacheRoot = os.TempDir()
	}
	sum := sha1.Sum([]byte(source))
	targetDir := filepath.Join(cacheRoot, "agentload", "tool-icons")
	target := filepath.Join(targetDir, fmt.Sprintf("%s-%x.png", tool, sum[:8]))
	if targetInfo, err := os.Stat(target); err == nil && !targetInfo.IsDir() && !targetInfo.ModTime().Before(sourceInfo.ModTime()) {
		return target, nil
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", err
	}
	cmd := exec.Command("/usr/bin/sips", "-s", "format", "png", source, "--out", target)
	if output, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(target)
		return "", fmt.Errorf("convert %s: %w: %s", source, err, strings.TrimSpace(string(output)))
	}
	return target, nil
}
