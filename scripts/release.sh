#!/usr/bin/env bash
# Release helper driven by CHANGELOG.md (Keep a Changelog) and Semantic Versioning.
#
#   release.sh next-version            print the next vX.Y.Z derived from [Unreleased], or nothing
#   release.sh cut VERSION DATE        move [Unreleased] under "## [VERSION] - DATE"
#   release.sh notes VERSION           print the release notes of VERSION
#
# Bump rules: "### Breaking" is MAJOR (MINOR while 0.x); Added, Changed,
# Deprecated, or Removed is MINOR; Fixed or Security only is PATCH.
set -euo pipefail

changelog="${CHANGELOG:-CHANGELOG.md}"

# Print the body of a "## [name]" section, without its heading.
section() {
  awk -v name="$1" '
    /^## \[/ { inside = index($0, "## [" name "]") == 1; next }
    inside { print }
  ' "$changelog"
}

latest_tag() {
  git tag --list 'v[0-9]*' --sort=-version:refname | awk '/^v[0-9]+\.[0-9]+\.[0-9]+$/ { print; exit }'
}

next_version() {
  local unreleased bump tag major minor patch
  unreleased="$(section Unreleased)"
  if ! grep -q '^- ' <<<"$unreleased"; then
    return 0
  fi
  if grep -q '^### Breaking' <<<"$unreleased"; then
    bump=major
  elif grep -Eq '^### (Added|Changed|Deprecated|Removed)' <<<"$unreleased"; then
    bump=minor
  elif grep -Eq '^### (Fixed|Security)' <<<"$unreleased"; then
    bump=patch
  else
    return 0
  fi

  tag="$(latest_tag)"
  if [[ -z "$tag" ]]; then
    echo "v0.1.0"
    return 0
  fi
  [[ "$tag" =~ ^v([0-9]+)\.([0-9]+)\.([0-9]+)$ ]] || {
    echo "Latest tag '$tag' is not vMAJOR.MINOR.PATCH." >&2
    exit 1
  }
  major="${BASH_REMATCH[1]}" minor="${BASH_REMATCH[2]}" patch="${BASH_REMATCH[3]}"
  if [[ "$bump" == major && "$major" == 0 ]]; then
    bump=minor
  fi
  case "$bump" in
    major) echo "v$((major + 1)).0.0" ;;
    minor) echo "v${major}.$((minor + 1)).0" ;;
    patch) echo "v${major}.${minor}.$((patch + 1))" ;;
  esac
}

cut_version() {
  local version="${1#v}" date="$2" tmp
  if section "$version" | grep -q .; then
    echo "CHANGELOG.md already has a section for $version." >&2
    exit 1
  fi
  tmp="$(mktemp)"
  awk -v heading="## [$version] - $date" '
    !done && /^## \[Unreleased\]/ { print; print ""; print heading; done = 1; next }
    { print }
  ' "$changelog" >"$tmp"
  mv "$tmp" "$changelog"
}

notes() {
  local version="${1#v}" body
  body="$(section "$version")"
  if ! grep -q '[^[:space:]]' <<<"$body"; then
    echo "CHANGELOG.md has no release notes for $version." >&2
    exit 1
  fi
  sed -e '/./,$!d' <<<"$body"
}

usage() {
  echo "usage: $0 next-version | cut VERSION DATE | notes VERSION" >&2
  exit 2
}

case "${1:-}" in
  next-version) next_version ;;
  cut) [[ $# -eq 3 ]] || usage; cut_version "$2" "$3" ;;
  notes) [[ $# -eq 2 ]] || usage; notes "$2" ;;
  *) usage ;;
esac
