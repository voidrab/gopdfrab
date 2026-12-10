#!/usr/bin/env bash
# Fetch the official ZUGFeRD / Factur-X sample invoices listed in
# tests/zugferd/manifest.json and verify their sha256. Each file is taken from
# the first of its sources that can be reached: FeRD's example package, else a
# pinned npm package that carries the same bytes. Files already present with the
# right hash are left alone. A file no source yields is a warning, not a failure:
# the test checks only the files that are present. A hash mismatch is fatal.
#
# Usage: scripts/fetch-zugferd-samples.sh
#        scripts/fetch-zugferd-samples.sh --strict  # fail if any file is missing (CI)
#        scripts/fetch-zugferd-samples.sh --list <examples.zip>  # sha256 of each PDF, for the manifest
#
# Requires: jq, curl, sha256sum, unzip, tar.
set -euo pipefail

cd "$(dirname "$0")/.."
root="tests/zugferd"
manifest="$root/manifest.json"

if [ "${1:-}" = "--list" ]; then
  zip="${2:?usage: $0 --list <examples.zip>}"
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  unzip -q "$zip" -d "$tmp"
  (cd "$tmp" && find . -iname '*.pdf' -print0 | sort -z | xargs -0 sha256sum)
  exit 0
fi

strict=""
if [ "${1:-}" = "--strict" ]; then
  strict=1
fi

staging="$(mktemp -d)"
trap 'rm -rf "$staging"' EXIT

# source_dir prints the directory a source is unpacked in, downloading and
# unpacking it on first use; it prints nothing if the source cannot be had.
source_dir() {
  local id="$1" dir="$staging/$1"
  if [ -e "$dir.failed" ]; then return; fi
  if [ -d "$dir" ]; then echo "$dir"; return; fi
  local url kind want
  url="$(jq -r --arg id "$id" '.sources[$id].url' "$manifest")"
  kind="$(jq -r --arg id "$id" '.sources[$id].kind' "$manifest")"
  want="$(jq -r --arg id "$id" '.sources[$id].sha256 // empty' "$manifest")"
  echo "downloading $url" >&2
  if ! curl -fsSL --max-time 300 -o "$dir.download" "$url"; then
    echo "warning: $id cannot be downloaded" >&2
    touch "$dir.failed"
    return
  fi
  if [ -n "$want" ] && [ "$(sha256sum "$dir.download" | cut -d' ' -f1)" != "$want" ]; then
    echo "error: $id does not have the pinned sha256" >&2
    exit 1
  fi
  mkdir -p "$dir"
  case "$kind" in
    zip) unzip -q "$dir.download" -d "$dir" ;;
    tgz) tar xzf "$dir.download" -C "$dir" ;;
    *) echo "error: $id has unknown kind $kind" >&2; exit 1 ;;
  esac
  echo "$dir"
}

fetched=0 present=0 missing=0
while IFS= read -r entry; do
  path="$(jq -r '.path' <<<"$entry")"
  want="$(jq -r '.sha256' <<<"$entry")"
  dest="$root/$path"
  if [ -f "$dest" ] && [ "$(sha256sum "$dest" | cut -d' ' -f1)" = "$want" ]; then
    present=$((present + 1))
    continue
  fi
  got=""
  while IFS= read -r from; do
    dir="$(source_dir "$(jq -r '.source' <<<"$from")")"
    [ -n "$dir" ] || continue
    member="$dir/$(jq -r '.member' <<<"$from")"
    # FeRD's package may nest its folders one level down.
    if [ ! -f "$member" ]; then
      member="$(find "$dir" -path "*/$(jq -r '.member' <<<"$from")" -print -quit)"
    fi
    if [ -n "$member" ] && [ -f "$member" ]; then
      if [ "$(sha256sum "$member" | cut -d' ' -f1)" != "$want" ]; then
        echo "error: $path from $(jq -r '.source' <<<"$from") does not have the pinned sha256" >&2
        exit 1
      fi
      mkdir -p "$(dirname "$dest")"
      cp "$member" "$dest"
      got=1
      break
    fi
  done < <(jq -c '.from[]' <<<"$entry")
  if [ -n "$got" ]; then
    fetched=$((fetched + 1))
  else
    echo "warning: no source yields $path" >&2
    missing=$((missing + 1))
  fi
done < <(jq -c '.files[]' "$manifest")

echo "fetched=$fetched present=$present missing=$missing"
if [ -n "$strict" ] && [ "$missing" -gt 0 ]; then
  echo "error: $missing sample(s) missing" >&2
  exit 1
fi
