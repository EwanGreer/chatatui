#!/usr/bin/env bash
#MISE description="pick a version bump, then tag origin/main and push the tag"

set -euo pipefail

git fetch --quiet --tags origin

# Release what is on the remote, so that unpushed commits do not get into a tag.
target=$(git rev-parse origin/main)
current=$(git tag --list 'v*' --sort=-v:refname | head -1)

[[ $current =~ ^v([0-9]+)\.([0-9]+)\.([0-9]+)$ ]] || { echo "latest tag '$current' is not vX.Y.Z" >&2; exit 1; }
major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} patch=${BASH_REMATCH[3]}

# gum does not fit a printed table to the terminal. The other columns and the borders use 45.
subject_width=$(($(tput cols) - 45))

# gum reads CSV: without a color code before it, a quote at the start of a subject would open a quoted field.
changelog=$(git log --color --format="%C(yellow)%h%C(reset)%x1f%as%x1f%<(15,trunc)%an%x1f%C(reset)%<($subject_width,trunc)%s" "$current..$target")
[[ $changelog ]] || { echo "no commits on origin/main since $current"; exit 0; }

gum style --bold "Changelog since $current"
gum table --print --lazy-quotes --separator $'\x1f' --columns Commit,Date,Author,Subject <<<"$changelog"

bump=$(gum choose --header "Bump $current" \
  "major v$((major + 1)).0.0" \
  "minor v$major.$((minor + 1)).0" \
  "patch v$major.$minor.$((patch + 1))")
next=${bump#* }

gum style --foreground 1 -- "- $current"
gum style --foreground 2 -- "+ $next"
gum confirm --default=false "Push $next?" || exit 0

git tag "$next" "$target"

# A tag that stays local after a failed push would become the base of the next bump.
git push origin "$next" || { git tag --delete "$next"; exit 1; }
