package main

import (
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
)

type binaryRepository struct {
	location string
	signer   string
	name     string
	count    int
}

func parseRepositories(output string) []binaryRepository {
	configs := make(map[string]string)
	var repos []binaryRepository
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if debug, ok := strings.CutPrefix(line, "[DEBUG] "); ok {
			if file, location, ok := strings.Cut(debug, ": added repository "); ok {
				location = strings.TrimRight(location, "/")
				if _, exists := configs[location]; !exists {
					configs[location] = file
				}
			}
			continue
		}
		if signer, ok := strings.CutPrefix(line, "Signed-by: "); ok && len(repos) > 0 {
			repos[len(repos)-1].signer = signer
			continue
		}
		rawCount, rest, _ := strings.Cut(line, " ")
		count, err := strconv.Atoi(rawCount)
		if end := strings.LastIndex(rest, " (RSA "); err == nil && end > 0 {
			location := strings.TrimSuffix(rest[:end], " (Staged)")
			repos = append(repos, binaryRepository{location: location, count: count})
		}
	}

	// Source recipes use these labels, so binary repositories also need
	// disambiguation if their derived names match one of them.
	names := map[string]int{"community": 1, "restricted": 1}
	for i := range repos {
		repo := &repos[i]
		repo.name = repositoryName(repo.location, configs[strings.TrimRight(repo.location, "/")], repo.signer)
		names[repo.name]++
	}
	for i := range repos {
		if names[repos[i].name] > 1 {
			repos[i].name = fmt.Sprintf("%s-%08x", repos[i].name, repositoryHash(repos[i].location))
		}
	}
	return repos
}

func repositoryName(location, file, signer string) string {
	if file != "" {
		base := strings.TrimSuffix(path.Base(file), ".conf")
		if prefix, name, ok := strings.Cut(base, "-"); ok {
			if _, err := strconv.Atoi(prefix); err == nil {
				base = name
			}
		}
		base = strings.TrimPrefix(base, "repository-")
		if name := repoSlug(base); name != "" && name != "repository" && name != "xbps" {
			return name
		}
	}
	if name := repoSlug(signer); name != "" {
		return name
	}
	u, err := url.Parse(location)
	if err == nil {
		host, leaf := repoSlug(u.Hostname()), repoSlug(path.Base(u.Path))
		if host != "" && leaf != "" {
			return host + "-" + leaf
		}
		if name := host + leaf; name != "" {
			return name
		}
	}
	return "xbps"
}

func repoSlug(value string) string {
	words := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-')
	})
	return strings.Trim(strings.Join(words, "-"), "._-")
}
