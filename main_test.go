package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestXBPSStyleArguments(t *testing.T) {
	for _, args := range [][]string{{"query", "-Rs", "QQ"}, {"install", "-Su"}, {"install", "--source", "linuxqq"}} {
		if _, err := parse(args); err != nil {
			t.Errorf("%q: %v", args, err)
		}
	}
	for _, args := range [][]string{{"build", "../../foo"}, {"install", "--source", "-Su", "linuxqq"}, {"install", "-Z", "qq"}} {
		if _, err := parse(args); err == nil {
			t.Errorf("accepted invalid command %q", args)
		}
	}
	req, err := parseInstall([]string{"-Sny", "--repository=/tmp/repo", "foo", "bar>=2.0_1"})
	if err != nil || strings.Join(req.nativeArgs(), " ") != "-n -y -M --repository /tmp/repo -- foo bar>=2.0_1" {
		t.Fatalf("native install args: %v, %v", req.nativeArgs(), err)
	}
	req, err = parseInstall([]string{"-SR/tmp/repo", "foo"})
	if err != nil || strings.Join(req.nativeArgs(), " ") != "-S --repository /tmp/repo -- foo" {
		t.Fatalf("attached repository: %v, %v", req.nativeArgs(), err)
	}
	req, err = parseInstall([]string{"-Mnr", "/tmp/root", "foo"})
	if err != nil || !req.dryRun || strings.Join(req.native, " ") != "-Mnr /tmp/root foo" {
		t.Fatalf("native-only transaction: %+v, %v", req, err)
	}
	if got, err := parse([]string{"query", "-R", "-p", "pkgver", "qq"}); err != nil || strings.Join(got.args, " ") != "-R -p pkgver qq" {
		t.Fatalf("native query args: %v, %v", got.args, err)
	}
	if got, err := parse([]string{"linuxqq"}); err != nil || got.command != "select" || got.name != "linuxqq" {
		t.Fatalf("bare search: %+v, %v", got, err)
	}
}

func TestCatalogPinsCommunityRecipe(t *testing.T) {
	sha := strings.Repeat("a", 40)
	pkg := recipe{Name: "linuxqq", Pkgbase: "linuxqq", Version: "3.2.36.55123_1",
		Provider: "community", Git: "https://github.com/voidlinuxcn/pkg-linuxqq.git", Commit: sha}
	index := catalog{Schema: 1, Upstream: sha, Packages: []recipe{pkg}}
	data, _ := json.Marshal(index)
	if _, err := decodeCatalog(data); err != nil {
		t.Fatal(err)
	}
	index.Packages[0].Git = "https://gitlab.com/voidlinuxcn/pkg-linuxqq.git"
	data, _ = json.Marshal(index)
	if _, err := decodeCatalog(data); err != nil {
		t.Fatalf("GitLab recipe mirror: %v", err)
	}
	index.Packages[0].Git = "https://example.com/pkg-linuxqq.git"
	data, _ = json.Marshal(index)
	if _, err := decodeCatalog(data); err == nil {
		t.Fatal("accepted an unregistered Git origin")
	}
}

func TestOfficialArchitecturePatterns(t *testing.T) {
	glibcOnly := []string{"x86_64", "aarch64"}
	for _, arch := range []string{"x86_64-musl", "aarch64-musl"} {
		if supportsArch(glibcOnly, arch) {
			t.Fatalf("glibc-only recipe accepted %s", arch)
		}
	}
	if !supportsArch([]string{"i686", "x86_64", "armv[67]l", "aarch64"}, "armv7l") {
		t.Fatal("did not recognize an official architecture pattern")
	}
	if supportsArch([]string{"~*-musl", "*"}, "aarch64-musl") {
		t.Fatal("negated patterns must take precedence")
	}
	if !supportsArch([]string{"~*-musl"}, "aarch64") {
		t.Fatal("a non-matching negation should allow the architecture")
	}
}

func TestRepositoryNames(t *testing.T) {
	for _, test := range []struct{ location, file, signer, want string }{
		{"https://mirror.example/current/aarch64", "/usr/share/xbps.d/00-repository-main.conf", "Void Linux", "main"},
		{"https://forge.example/api/v4/projects/12345/packages/generic/xbps/1", "/etc/xbps.d/20-my-bsp.conf", "My BSP", "my-bsp"},
		{"https://forge.example/foo", "/etc/xbps.d/xbps.conf", "Example Linux", "example-linux"},
		{"https://repo.example/custom/stable", "", "", "repo.example-stable"},
		{"/var/cache/local-packages", "", "", "local-packages"},
	} {
		if got := repositoryName(test.location, test.file, test.signer); got != test.want {
			t.Errorf("repositoryName(%q, %q, %q) = %q, want %q", test.location, test.file, test.signer, got, test.want)
		}
	}
}

func TestParseRepositories(t *testing.T) {
	const output = `[DEBUG] /etc/xbps.d/20-platform.conf: added repository https://forge.example/opaque/
11 https://forge.example/opaque (RSA signed)
      Signed-by: Platform Maintainer
 2 https://mirror.example/stable (RSA signed)
      Signed-by: Example
 3 https://mirror.example/testing (Staged) (RSA signed)
      Signed-by: Example
-1 https://mirror.example/offline (RSA maybe-signed)`
	repos := parseRepositories(output)
	if len(repos) != 4 || repos[0].name != "platform" || repos[0].count != 11 ||
		repos[2].location != "https://mirror.example/testing" || repos[3].count != -1 {
		t.Fatalf("unexpected repositories: %+v", repos)
	}
	if repo1, repo2 := repos[1].name, repos[2].name; repo1 == repo2 ||
		!strings.HasPrefix(repo1, "example-") || !strings.HasPrefix(repo2, "example-") {
		t.Fatalf("repositories with a shared signer were not distinguished: %+v", repos)
	}
}

func TestSelectResults(t *testing.T) {
	results := []searchResult{
		{pkgver: "foo-tools-1.0_1", repository: "main"},
		{pkgver: "foo-2.0_1", repository: "main"},
		{pkgver: "bar-3.0_1", repository: "community"},
		{pkgver: "foo-2.0_1", repository: "custom"},
		{pkgver: "baz-4.0_1", repository: "restricted", archMismatch: true},
	}
	got, err := selectResults("3,1-2 3", results)
	if err != nil || len(got) != 3 || got[0] != results[2] || got[1] != results[0] || got[2] != results[1] {
		t.Fatalf("multi-selection: %+v, %v", got, err)
	}
	for _, text := range []string{"2 4", "0", "6", "3-1", "abc"} {
		if got, err := selectResults(text, results); err == nil || len(got) != 0 {
			t.Errorf("expected %q to fail without selecting packages, got %+v, %v", text, got, err)
		}
	}
	if got, err := selectResults("2,5", results); err != nil || len(got) != 2 || !got[1].archMismatch {
		t.Fatalf("mismatched recipe must remain selectable: %+v, %v", got, err)
	}
	if got, err := selectResults("  ", results); err != nil || len(got) != 0 {
		t.Fatalf("cancel: %+v, %v", got, err)
	}
}

func TestCommonRepositoryColors(t *testing.T) {
	used := make(map[int]string)
	for _, name := range []string{"main", "nonfree", "multilib", "multilib-nonfree", "debug", "voidlinuxcn", "community", "restricted"} {
		color := repositoryColor(name)
		if previous := used[color]; previous != "" {
			t.Errorf("%s and %s use the same color", name, previous)
		}
		used[color] = name
	}
}

func TestDiffRecipeAndReplaceDir(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "old")
	newDir := filepath.Join(root, "new")
	if err := os.MkdirAll(oldDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(newDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "template"), []byte("version=1.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "template"), []byte("version=1.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	diffText, changed, err := diffRecipe(oldDir, newDir, false)
	if err != nil || changed || diffText != "" {
		t.Fatalf("identical recipes: changed=%v err=%v diff=%q", changed, err, diffText)
	}
	if err := os.WriteFile(filepath.Join(newDir, "template"), []byte("version=2.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	diffText, changed, err = diffRecipe(oldDir, newDir, false)
	if err != nil || !changed || !strings.Contains(diffText, "-version=1.0") || !strings.Contains(diffText, "+version=2.0") {
		t.Fatalf("modified recipes: changed=%v err=%v diff=%q", changed, err, diffText)
	}
	if err := replaceDir(newDir, oldDir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(oldDir, "template"))
	if err != nil || string(got) != "version=2.0\n" {
		t.Fatalf("replaceDir result: %q, %v", got, err)
	}
}

func TestCatalogMirrorConfig(t *testing.T) {
	t.Setenv("VCN_MIRROR", "")
	root := t.TempDir()
	userCfg := filepath.Join(root, "user.conf")
	sysCfg := filepath.Join(root, "sys.conf")
	a := app{configs: []string{userCfg, sysCfg}}

	// Default fallback when no config files exist.
	gotURL, gotCache, err := a.catalogSource()
	if err != nil || gotURL != catalogURL || gotCache != catalogCache {
		t.Fatalf("default source: %q %q %v", gotURL, gotCache, err)
	}

	// System config selects gitlab.
	if err := os.WriteFile(sysCfg, []byte("# comment\nmirror = gitlab\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gotURL, gotCache, err = a.catalogSource()
	if err != nil || gotURL != gitlabCatalogURL || gotCache != "packages.gitlab.json" {
		t.Fatalf("system gitlab config: %q %q %v", gotURL, gotCache, err)
	}

	// User config overrides system config.
	if err := os.WriteFile(userCfg, []byte("mirror=\"https://mirror.example/packages.json\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gotURL, gotCache, err = a.catalogSource()
	if err != nil || gotURL != "https://mirror.example/packages.json" || !strings.HasPrefix(gotCache, "packages-") {
		t.Fatalf("user custom config: %q %q %v", gotURL, gotCache, err)
	}

	// Environment variable overrides config files.
	t.Setenv("VCN_MIRROR", "github")
	gotURL, gotCache, err = a.catalogSource()
	if err != nil || gotURL != githubCatalogURL || gotCache != "packages.json" {
		t.Fatalf("env override: %q %q %v", gotURL, gotCache, err)
	}
}
