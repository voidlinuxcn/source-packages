#!/usr/bin/env bash
set -euo pipefail

: "${GITLAB_PACKAGE_MIRROR_KEY:?Missing GitLab deploy key}"
: "${GITLAB_PAGES_RUNNER_TOKEN:?Missing GitLab runner token}"
: "${GITLAB_PAGES_TRIGGER_TOKEN:?Missing GitLab trigger token}"
[[ $GITLAB_PAGES_RUNNER_TOKEN =~ ^glrt-[a-zA-Z0-9_.-]+$ ]]

dist=$(realpath "${1:?Expected a prepared Pages directory}")
index=$dist/api/v1/packages.json
pages_url=https://voidlinuxcn.gitlab.io/source-packages
work=$(mktemp -d)
runner_pid=
cleanup() {
    if [[ -n $runner_pid ]]; then
        kill "$runner_pid" 2>/dev/null || true
        wait "$runner_pid" 2>/dev/null || true
    fi
    rm -rf -- "$work"
}
trap cleanup EXIT

install -m 0600 /dev/null "$work/key"
printf '%s\n' "$GITLAB_PACKAGE_MIRROR_KEY" >"$work/key"
unset GITLAB_PACKAGE_MIRROR_KEY
printf '%s\n' 'gitlab.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAfuCHKVTjquxvt6CM6tdG4SLp1Btn/nOeHHE5UOzRdf' >"$work/known_hosts"

jq -r '.packages[] | select(.provider == "community") | [.pkgbase, .commit] | @tsv' "$index" >"$work/recipes"
while IFS=$'\t' read -r package commit; do
    [[ $package =~ ^[a-z0-9][a-z0-9+._-]*$ && $commit =~ ^[a-f0-9]{40}$ ]]
    repo="voidlinuxcn/pkg-$package.git"
    git clone --quiet --bare "https://github.com/$repo" "$work/$package.git"
    git -C "$work/$package.git" cat-file -e "$commit^{commit}"
    git -C "$work/$package.git" \
        -c "core.sshCommand=ssh -i $work/key -o IdentitiesOnly=yes -o UserKnownHostsFile=$work/known_hosts -o StrictHostKeyChecking=yes" \
        push --atomic -o ci.skip "git@gitlab.com:$repo" 'refs/heads/*:refs/heads/*' 'refs/tags/*:refs/tags/*'
done <"$work/recipes"
rm -- "$work/key"

jq '(.packages[] | select(.provider == "community") | .git) |= sub("^https://github\\.com/"; "https://gitlab.com/")' \
    "$index" >"$work/packages.json"
cp "$work/packages.json" "$index"

flags="-s -w -X main.catalogURL=$pages_url/api/v1/packages.json -X main.catalogCache=packages.gitlab.json"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$flags" -o "$dist/download/vcn-x86_64" .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$flags" -o "$dist/download/vcn-aarch64" .
(cd "$dist/download" && sha256sum vcn-* >SHA256SUMS)

deployment="${GITHUB_SHA:?}-${GITHUB_RUN_ID:?}-${GITHUB_RUN_ATTEMPT:?}"
[[ $deployment =~ ^[a-f0-9]{40}-[0-9]+-[0-9]+$ ]]
printf '%s\n' "$deployment" >"$dist/deployment.txt"

runner=$work/gitlab-runner
curl -fsSL --retry 3 --max-time 90 \
    https://gitlab-runner-downloads.s3.amazonaws.com/v19.5.5/binaries/gitlab-runner-linux-amd64 -o "$runner"
printf '%s  %s\n' 1ab9e907d78d2a9a847791a6762c058b7fae765b0c1a2214808c607d2728873e "$runner" | sha256sum -c -
chmod 0700 "$runner"

jq -n --arg deployment "$deployment" \
    '{token:env.GITLAB_PAGES_TRIGGER_TOKEN, ref:"main", inputs:{deployment:$deployment}}' |
    curl -fsS --max-time 30 --json @- \
        https://gitlab.com/api/v4/projects/voidlinuxcn%2Fsource-packages/trigger/pipeline |
    jq -er .web_url
unset GITLAB_PAGES_TRIGGER_TOKEN

export VCN_PAGES_DIST=$dist
install -m 0600 /dev/null "$work/config.toml"
printf '[[runners]]\nname = "pages"\nurl = "https://gitlab.com/"\ntoken = "%s"\nexecutor = "shell"\n' \
    "$GITLAB_PAGES_RUNNER_TOKEN" >"$work/config.toml"
unset GITLAB_PAGES_RUNNER_TOKEN
# Use the same runner manager across serial GitHub Actions deployments.
printf '%s\n' r_vcnpagesgh01 >"$work/.runner_system_id"
(cd "$work" && exec "$runner" run-single --config "$work/config.toml" --runner pages --wait-timeout 180 --shutdown-timeout 10) &
runner_pid=$!

for ((attempt=1; attempt<=50; attempt++)); do
    if published=$(curl -fsSL --max-time 5 "$pages_url/deployment.txt?run=$deployment&attempt=$attempt" 2>/dev/null) &&
        [[ $published == "$deployment" ]]; then
        printf 'Published %s\n' "$pages_url"
        exit 0
    fi
    kill -0 "$runner_pid" 2>/dev/null || break
    sleep 4
done
echo "GitLab Pages did not publish deployment $deployment" >&2
exit 1
