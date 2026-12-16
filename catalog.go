package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	upstream         = "https://github.com/void-linux/void-packages.git"
	githubCatalogURL = "https://voidlinuxcn.github.io/source-packages/api/v1/packages.json"
	gitlabCatalogURL = "https://voidlinuxcn.gitlab.io/source-packages/api/v1/packages.json"
	systemConfigPath = "/etc/vcn.conf"
)

var catalogURL = githubCatalogURL
var catalogCache = "packages.json"

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._-]*$`)
var validSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
var validVersion = regexp.MustCompile(`^[0-9][a-zA-Z0-9.+-]*_[0-9]+$`)

type recipe struct {
	Name        string   `json:"name"`
	Pkgbase     string   `json:"pkgbase"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Provider    string   `json:"provider"`
	Git         string   `json:"git"`
	Commit      string   `json:"commit"`
	Repository  string   `json:"repository"`
	Arch        []string `json:"arch"`
}

type catalog struct {
	Schema   int      `json:"schema"`
	Upstream string   `json:"upstream"`
	Packages []recipe `json:"packages"`
}

func decodeCatalog(data []byte) (catalog, error) {
	var c catalog
	if err := json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	if c.Schema != 1 || !validSHA.MatchString(c.Upstream) {
		return c, fmt.Errorf("invalid catalog schema or upstream commit")
	}
	names := make(map[string]bool)
	for _, p := range c.Packages {
		if !validName.MatchString(p.Name) || !validName.MatchString(p.Pkgbase) ||
			!validSHA.MatchString(p.Commit) || !validVersion.MatchString(p.Version) || names[p.Name] {
			return c, fmt.Errorf("invalid catalog entry %q", p.Name)
		}
		if !validRecipeOrigin(p, c.Upstream) {
			return c, fmt.Errorf("unexpected provider or Git URL for %s", p.Name)
		}
		if p.Repository != "" && !validName.MatchString(p.Repository) {
			return c, fmt.Errorf("invalid XBPS repository for %s", p.Name)
		}
		names[p.Name] = true
	}
	return c, nil
}

func validRecipeOrigin(p recipe, upstreamCommit string) bool {
	switch p.Provider {
	case "official":
		return p.Git == upstream && p.Commit == upstreamCommit
	case "community":
		repository := "/voidlinuxcn/pkg-" + p.Pkgbase + ".git"
		return p.Git == "https://github.com"+repository || p.Git == "https://gitlab.com"+repository
	default:
		return false
	}
}

func (c catalog) find(name string) (recipe, bool) {
	for _, p := range c.Packages {
		if p.Name == name {
			return p, true
		}
	}
	return recipe{}, false
}

type app struct {
	cache, state string
	configs      []string
}

func newApp() (app, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return app{}, err
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return app{}, err
		}
		state = filepath.Join(home, ".local", "state")
	}
	var configs []string
	if cfgDir, err := os.UserConfigDir(); err == nil {
		configs = append(configs, filepath.Join(cfgDir, "vcn", "config"))
	}
	configs = append(configs, systemConfigPath)
	return app{filepath.Join(cache, "vcn"), filepath.Join(state, "vcn"), configs}, nil
}

func resolveMirrorValue(value string) (string, string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "github":
		return githubCatalogURL, "packages.json", nil
	case "gitlab":
		return gitlabCatalogURL, "packages.gitlab.json", nil
	}
	trimmed := strings.TrimSpace(value)
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return "", "", fmt.Errorf("invalid mirror %q (expected github, gitlab, or https:// URL)", value)
	}
	switch trimmed {
	case githubCatalogURL:
		return trimmed, "packages.json", nil
	case gitlabCatalogURL:
		return trimmed, "packages.gitlab.json", nil
	default:
		sum := sha256.Sum256([]byte(trimmed))
		return trimmed, fmt.Sprintf("packages-%x.json", sum[:8]), nil
	}
}

func parseConfigMirror(path string) (string, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	var mirror string
	var found bool
	for idx, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return "", false, fmt.Errorf("%s:%d: expected key=value", path, idx+1)
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		switch key {
		case "mirror":
			mirror = val
			found = val != ""
		default:
			return "", false, fmt.Errorf("%s:%d: unknown option %q", path, idx+1, key)
		}
	}
	return mirror, found, nil
}

func (a app) catalogSource() (string, string, error) {
	if env := strings.TrimSpace(os.Getenv("VCN_MIRROR")); env != "" {
		return resolveMirrorValue(env)
	}
	for _, path := range a.configs {
		mirror, ok, err := parseConfigMirror(path)
		if err != nil {
			return "", "", err
		}
		if ok {
			return resolveMirrorValue(mirror)
		}
	}
	return catalogURL, catalogCache, nil
}

func (a app) index(refresh bool) (catalog, error) {
	if path := os.Getenv("VCN_INDEX_FILE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return catalog{}, err
		}
		return decodeCatalog(data)
	}
	sourceURL, cacheFile, err := a.catalogSource()
	if err != nil {
		return catalog{}, err
	}
	if err := os.MkdirAll(a.cache, 0700); err != nil {
		return catalog{}, err
	}
	path := filepath.Join(a.cache, cacheFile)
	var cached catalog
	if !refresh {
		if data, err := os.ReadFile(path); err == nil {
			cached, err = decodeCatalog(data)
			if err != nil {
				cached = catalog{}
			} else if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) < 6*time.Hour {
				return cached, nil
			}
		}
	}
	data, err := downloadCatalog(sourceURL)
	var current catalog
	if err == nil {
		current, err = decodeCatalog(data)
	}
	if err != nil {
		if cached.Schema != 0 {
			fmt.Fprintf(os.Stderr, "vcn: catalog refresh failed; using cached recipes: %v\n", err)
			return cached, nil
		}
		return current, err
	}
	return current, writeFile(path, data)
}

func downloadCatalog(sourceURL string) ([]byte, error) {
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Get(sourceURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

func writeFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".vcn-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
