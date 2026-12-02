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
