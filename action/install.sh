#!/usr/bin/env bash
# Installs the gopdfrab CLI for the PDF/A check action and puts it on PATH.
#
# It downloads the release archive for the runner's platform, checks it
# against the release's checksums.txt, and caches it in the tool cache. If the
# release has no archives (releases before GoReleaser) and Go is installed, it
# builds the CLI with go install instead.
#
# Environment: GOPDFRAB_VERSION (a version or "latest"), GH_TOKEN (optional),
# and the runner's RUNNER_OS, RUNNER_ARCH, RUNNER_TEMP, RUNNER_TOOL_CACHE,
# GITHUB_PATH.
set -euo pipefail

repo=voidrab/gopdfrab
module=github.com/voidrab/gopdfrab/cmd/gopdfrab
version=${GOPDFRAB_VERSION:-latest}

api() {
	local auth=()
	[ -n "${GH_TOKEN:-}" ] && auth=(-H "Authorization: Bearer $GH_TOKEN")
	# The ${a[@]+...} form keeps macOS's bash 3.2 from failing on an empty
	# array under set -u.
	curl -fsSL ${auth[@]+"${auth[@]}"} -H "Accept: application/vnd.github+json" "https://api.github.com/$1"
}

if [ "$version" = latest ]; then
	tag=$(api "repos/$repo/releases/latest" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n1)
	if [ -z "$tag" ]; then
		echo "::error title=gopdfrab::could not look up the latest release of $repo" >&2
		exit 1
	fi
else
	tag=v${version#v}
fi
ver=${tag#v}

case "${RUNNER_OS:-$(uname -s)}" in
Linux) os=linux ;;
macOS | Darwin) os=darwin ;;
Windows | MINGW* | MSYS*) os=windows ;;
*)
	echo "::error title=gopdfrab::unsupported runner OS ${RUNNER_OS:-}" >&2
	exit 1
	;;
esac
case "${RUNNER_ARCH:-$(uname -m)}" in
X64 | x86_64 | amd64) arch=amd64 ;;
ARM64 | arm64 | aarch64) arch=arm64 ;;
*)
	echo "::error title=gopdfrab::unsupported runner architecture ${RUNNER_ARCH:-}" >&2
	exit 1
	;;
esac
ext=tar.gz
exe=gopdfrab
if [ "$os" = windows ]; then
	ext=zip
	exe=gopdfrab.exe
fi

tool_dir="${RUNNER_TOOL_CACHE:-${RUNNER_TEMP:-/tmp}}/gopdfrab/$ver/$arch"
if [ -x "$tool_dir/$exe" ]; then
	echo "gopdfrab $ver: cached in $tool_dir"
	echo "$tool_dir" >>"$GITHUB_PATH"
	exit 0
fi

sha256() {
	if command -v sha256sum >/dev/null; then
		sha256sum <"$1" | cut -d' ' -f1
	else
		shasum -a 256 <"$1" | cut -d' ' -f1
	fi
}

archive="gopdfrab_${ver}_${os}_${arch}.$ext"
base="https://github.com/$repo/releases/download/$tag"
work=$(mktemp -d "${RUNNER_TEMP:-/tmp}/gopdfrab.XXXXXX")

if curl -fsSL -o "$work/$archive" "$base/$archive" && curl -fsSL -o "$work/checksums.txt" "$base/checksums.txt"; then
	want=$(awk -v f="$archive" '$2 == f { print $1 }' "$work/checksums.txt")
	got=$(sha256 "$work/$archive")
	if [ -z "$want" ] || [ "$want" != "$got" ]; then
		echo "::error title=gopdfrab::checksum mismatch for $archive (want ${want:-none}, got $got)" >&2
		exit 1
	fi
	mkdir -p "$tool_dir"
	if [ "$ext" = zip ]; then
		if command -v unzip >/dev/null; then
			unzip -q -o "$work/$archive" -d "$work/x"
		else
			pwsh -NoProfile -Command "Expand-Archive -Force -Path '$work/$archive' -DestinationPath '$work/x'"
		fi
	else
		mkdir -p "$work/x"
		tar -xzf "$work/$archive" -C "$work/x"
	fi
	cp "$work/x/$exe" "$tool_dir/$exe"
	chmod +x "$tool_dir/$exe"
	echo "gopdfrab $ver: installed from $base/$archive"
elif command -v go >/dev/null; then
	echo "gopdfrab $ver: no release archive for $os/$arch, building with go install"
	mkdir -p "$tool_dir"
	GOBIN="$tool_dir" GOTOOLCHAIN=auto go install "$module@$tag"
else
	echo "::error title=gopdfrab::$tag has no archive for $os/$arch and Go is not installed; add actions/setup-go before this step, or use a newer version" >&2
	exit 1
fi

rm -rf "$work"
echo "$tool_dir" >>"$GITHUB_PATH"
