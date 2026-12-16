package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

func command(dir, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	return cmd
}

func invoke(dir, name string, args ...string) error {
	cmd := command(dir, name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func capture(dir, name string, args ...string) (string, error) {
	data, err := command(dir, name, args...).Output()
	return strings.TrimSpace(string(data)), err
}

func nativeExists(name string) bool {
	_, err := capture("", "xbps-query", "-R", "-p", "pkgver", name)
	return err == nil
}

func checkout(dir, url, commit string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); errors.Is(err, os.ErrNotExist) {
		if err := invoke(dir, "git", "init", "--quiet"); err != nil {
			return err
		}
	}
	if command(dir, "git", "cat-file", "-e", commit+"^{commit}").Run() != nil {
		if err := invoke(dir, "git", "fetch", "--quiet", "--depth=1", url, commit); err != nil {
			return err
		}
	}
	return invoke(dir, "git", "checkout", "--quiet", "--detach", commit)
}

func isTrackedInGit(repo, relPath string) bool {
	return command(repo, "git", "ls-files", "--error-unmatch", "--", relPath).Run() == nil
}

// diffRecipe compares two recipe directories using git diff --no-index.
func diffRecipe(oldDir, newDir string, color bool) (string, bool, error) {
	colorArg := "--color=never"
	if color {
		colorArg = "--color=always"
	}
	cmd := command("", "git", "diff", "--no-index", colorArg, "--", oldDir, newDir)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return "", false, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return string(out), true, nil
	}
	return "", false, fmt.Errorf("git diff: %w", err)
}

func replaceDir(src, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	return invoke("", "cp", "-a", src, dst)
}

// Match XBPS archs in declaration order, including negated shell patterns.
func supportsArch(patterns []string, arch string) bool {
	for _, pattern := range patterns {
		allowed := !strings.HasPrefix(pattern, "~")
		if matched, _ := filepath.Match(strings.TrimPrefix(pattern, "~"), arch); matched {
			return allowed
		}
	}
	return len(patterns) == 0 || strings.HasPrefix(patterns[len(patterns)-1], "~")
}

func (a app) build(index catalog, p recipe, install bool, flags []string) error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("run vcn as a regular user; only XBPS installation uses sudo")
	}
	arch, err := capture("", "xbps-uhelper", "arch")
	if err != nil {
		return fmt.Errorf("cannot detect the Void XBPS architecture: %w", err)
	}
	mismatch := !supportsArch(p.Arch, arch)
	if err := os.MkdirAll(a.cache, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(a.cache, "build.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}

	tree := filepath.Join(a.cache, "void-packages")
	if err := checkout(tree, upstream, index.Upstream); err != nil {
		return err
	}
	recipeDir := filepath.Join("srcpkgs", p.Pkgbase)
	recipeTree := tree
	if p.Provider == "community" {
		recipeTree, err = os.MkdirTemp(a.cache, "recipe-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(recipeTree)
		if err := checkout(recipeTree, p.Git, p.Commit); err != nil {
			return err
		}
	}
	sourceDir := filepath.Join(recipeTree, recipeDir)
	destination := filepath.Join(tree, recipeDir)
	cachedRecipe := filepath.Join(a.cache, "recipes", p.Pkgbase)

	var previousDir string
	if p.Provider == "community" {
		if _, err := os.Lstat(destination); err == nil {
			if isTrackedInGit(tree, recipeDir) {
				return fmt.Errorf("refusing to overwrite upstream package %s", destination)
			}
			previousDir = destination
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		} else if _, err := os.Lstat(cachedRecipe); err == nil {
			previousDir = cachedRecipe
		}
	}

	if previousDir != "" {
		diffText, changed, err := diffRecipe(previousDir, sourceDir, searchColors())
		if err != nil {
			return err
		}
		fmt.Printf("\n%s %s\n%s at %s\n\n", p.Name, p.Version, p.Git, p.Commit)
		if !changed {
			fmt.Println("nothing changed")
		} else {
			fmt.Print(diffText)
			if !strings.HasSuffix(diffText, "\n") {
				fmt.Println()
			}
		}
	} else {
		template := filepath.Join(sourceDir, "template")
		data, err := os.ReadFile(template)
		if err != nil {
			return err
		}
		files, err := capture(recipeTree, "git", "ls-tree", "-r", "--name-only", p.Commit, "--", recipeDir)
		if err != nil {
			return err
		}
		fmt.Printf("\n%s %s\n%s at %s\n\n%s\n\n%s\n", p.Name, p.Version, p.Git, p.Commit, files, data)
	}

	if mismatch {
		fmt.Fprintf(os.Stderr, "vcn: %s does not declare support for %s (archs: %s).\n", p.Name, arch, strings.Join(p.Arch, " "))
		fmt.Print("Attempt this build anyway? [y/N] ")
	} else {
		fmt.Print("Build this recipe? [y/N] ")
	}
	answer, _ := readInput()
	if !slices.Contains([]string{"y", "yes"}, strings.ToLower(strings.TrimSpace(answer))) {
		return fmt.Errorf("build cancelled")
	}
	if p.Provider == "community" {
		if err := replaceDir(sourceDir, cachedRecipe); err != nil {
			return err
		}
		if err := replaceDir(sourceDir, destination); err != nil {
			return err
		}
		defer os.RemoveAll(destination)
	}
	if err := writeFile(filepath.Join(tree, "etc", "conf.vcn"), []byte("XBPS_ALLOW_RESTRICTED=yes\n")); err != nil {
		return err
	}
	args := []string{"-c", "vcn"}
	if mismatch {
		args = append(args, "-b")
	}
	if err := invoke(tree, "./xbps-src", append(args, "pkg", p.Pkgbase)...); err != nil {
		return err
	}

	pkgver := p.Name + "-" + p.Version
	root := filepath.Join(tree, "hostdir", "binpkgs")
	for _, repo := range []string{filepath.Join(root, p.Repository), root, filepath.Join(root, "nonfree")} {
		for _, packageArch := range []string{arch, "noarch"} {
			artifact := filepath.Join(repo, pkgver+"."+packageArch+".xbps")
			if _, err := os.Stat(artifact); err != nil {
				continue
			}
			fmt.Println(artifact)
			if !install {
				return nil
			}
			if err := invokeXBPS("xbps-install", append(slices.Clone(flags), "--repository", repo, "--", pkgver)...); err != nil {
				return err
			}
			installed, err := capture("", "xbps-query", "-p", "pkgver", p.Name)
			if err != nil || installed != pkgver {
				return fmt.Errorf("%s was not installed at the requested version", p.Name)
			}
			if err := os.MkdirAll(a.state, 0700); err != nil {
				return err
			}
			data, err := json.Marshal(p)
			if err != nil {
				return err
			}
			return writeFile(filepath.Join(a.state, p.Name+".json"), data)
		}
	}
	return fmt.Errorf("expected XBPS artifact for %s not found", pkgver)
}

func (a app) upgrade(index catalog, flags []string) error {
	entries, err := os.ReadDir(a.state)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var failures []error
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.state, entry.Name()))
		if err != nil {
			failures = append(failures, err)
			continue
		}
		var old recipe
		if err := json.Unmarshal(data, &old); err != nil {
			failures = append(failures, err)
			continue
		}
		current, ok := index.find(old.Name)
		if !ok {
			fmt.Fprintf(os.Stderr, "vcn: %s is no longer in the catalog\n", old.Name)
			continue
		}
		installed, err := capture("", "xbps-query", "-p", "pkgver", old.Name)
		if err != nil || installed != old.Name+"-"+old.Version || current.Version == old.Version {
			continue
		}
		order, err := compareVersions(current.Version, old.Version)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if order != 1 {
			continue
		}
		if slices.Contains(flags, "-n") {
			fmt.Printf("%s-%s -> %s local build\n", old.Name, old.Version, current.Version)
			continue
		}
		if err := a.build(index, current, true, flags); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
