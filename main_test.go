package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestXBPSStyleArguments(t *testing.T) {
	for _, args := range [][]string{{"query", "-Rs", "QQ"}, {"install", "-Su"}, {"install", "--source", "linuxqq"}} {
		if _, err := parse(args); err != nil {
			t.Errorf("%q: %v", args, err)
		}
	}
	for _, args := range [][]string{{"build", "../../foo"}, {"install", "-Su", "linuxqq"}, {"query", "-Z", "QQ"}} {
		if _, err := parse(args); err == nil {
			t.Errorf("accepted invalid command %q", args)
		}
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
	for location, want := range map[string]string{
		"https://repo-default.voidlinux.org/current/aarch64":                                        "main",
		"https://repo-default.voidlinux.org/current/multilib/nonfree":                               "multilib-nonfree",
		"https://gitlab.com/api/v4/projects/89690577/packages/generic/repo-xbps/1":                  "zhiyu",
		"https://gitlab.com/api/v4/projects/voidlinuxcn%2Frepository/packages/generic/xbps/current": "voidlinuxcn",
		"https://gitlab.com/api/v4/projects/example%2Fpkgs/packages/generic/xbps/current":           "gitlab-example-pkgs",
		"/var/cache/local-packages": "local-packages",
	} {
		if got := repositoryName(location); got != want {
			t.Errorf("repositoryName(%q) = %q, want %q", location, got, want)
		}
	}
}

func TestSelectResults(t *testing.T) {
	results := []searchResult{
		{pkgver: "foo-tools-1.0_1", repository: "main"},
		{pkgver: "foo-2.0_1", repository: "main"},
		{pkgver: "bar-3.0_1", repository: "community"},
		{pkgver: "foo-2.0_1", repository: "custom"},
		{pkgver: "baz-4.0_1", repository: "restricted", unavailable: "not supported on aarch64-musl"},
	}
	got, err := selectResults("3,1-2 3", results)
	if err != nil || len(got) != 3 || got[0] != results[2] || got[1] != results[0] || got[2] != results[1] {
		t.Fatalf("multi-selection: %+v, %v", got, err)
	}
	for _, text := range []string{"2 4", "2,5", "0", "6", "3-1", "abc"} {
		if got, err := selectResults(text, results); err == nil || len(got) != 0 {
			t.Errorf("expected %q to fail without selecting packages, got %+v, %v", text, got, err)
		}
	}
	if got, err := selectResults("  ", results); err != nil || len(got) != 0 {
		t.Fatalf("cancel: %+v, %v", got, err)
	}
}
