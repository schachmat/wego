---
name: release
description: >-
  Use this skill when the user asks to cut, tag, draft, or publish a new wego release,
  write release notes, or ship release binaries on GitHub.
---

# `wego` Release Workflow

Cut a tagged `wego` release with funny, concise, emoji-rich release notes and cross-platform binaries built and attached by [`.github/workflows/release.yml`](../../../.github/workflows/release.yml).

## Step 1: Pre-flight Checks

Run these checks before drafting anything:

```sh
git status --porcelain
git fetch --tags origin
git branch --show-current
git rev-parse HEAD
git rev-list --left-right --count origin/master...HEAD
```

- Confirm the working tree is clean.
- Confirm you are on `master` and synced with `origin/master` (stop if behind or diverged, unless the user explicitly specified another commit).
- Confirm `.github/workflows/release.yml` exists on the target commit (`git cat-file -e HEAD:.github/workflows/release.yml`) so pushing the tag automatically builds and attaches binaries.
- Check CI status on `HEAD`:
  ```sh
  gh run list --commit "$(git rev-parse HEAD)" --limit 10
  ```
  If tests or lint failed (or are still failing), stop and report it before releasing.

## Step 2: Pick Version & Inspect Changes

```sh
git tag -l --sort=-v:refname | head -n 10
```

- Match `wego`'s bare version tag convention (e.g. `2.4` → `2.5`, or `2.4.1` / `3.0` as appropriate — no `v` prefix unless the user explicitly requests it).
- Verify the proposed tag does not already exist locally or on `origin`:
  ```sh
  git rev-parse -q --verify "refs/tags/$TAG" || echo "local: free"
  git ls-remote --tags origin "refs/tags/$TAG"
  ```
- Inspect every commit since the previous tag:
  ```sh
  git log "$PREV_TAG"..HEAD --oneline --no-merges
  ```
  Optionally check PR titles/bodies for context when a commit summary is terse. **Only describe changes present in git history — never invent features or fixes.**

## Step 3: Draft Funny, Concise, Emoji-Rich Release Notes

Follow this format:

- **Opener**: 1–2 witty weather-themed sentences (forecasts, clouds, wind, sun, umbrellas). Punchy, not long-winded.
- **Categorized bullets**: Short, single-line bullets with emojis under sections that actually have changes (omit empty sections):
  - `### ✨ Highlights`
  - `### 🛠️ Fixes & Polish`
  - `### 🧹 Housekeeping`
  Cite PR numbers (`#123`) when present.
- **Binaries footer**: Mention the prebuilt archives for Linux, macOS, Windows, FreeBSD, and `SHA256SUMS` attached below.
- **Changelog link**:
  `**Full Changelog**: https://github.com/schachmat/wego/compare/<prev-tag>...<new-tag>`

Example:

```markdown
Forecast says 100% chance of nicer terminal weather, with scattered bug fixes clearing out by afternoon. ☀️

### ✨ Highlights
- 🌬️ Beaufort wind scale units and `--dual-temp` so you can measure gusts like a salty sea captain (#272).
- 🌍 Localized headers, dates, and astronomy output for non-English skies (#271).

### 🛠️ Fixes & Polish
- 🧭 Properly URL-escape OpenWeatherMap `q` and `zip` queries (#265).

### 📦 Binaries
Prebuilt archives for Linux, macOS, Windows, and FreeBSD plus `SHA256SUMS` are attached below.

**Full Changelog**: https://github.com/schachmat/wego/compare/2.4...2.5
```

## Step 4: Mandatory Confirmation Gate

Before creating any tag or GitHub Release, show the user:
1. Target commit SHA and subject (`git log -1 --oneline HEAD`)
2. Proposed tag name (e.g. `2.5`)
3. Exact rendered release notes preview

Wait for explicit approval before continuing (unless the user already waived confirmation).

## Step 5: Tag Commit, Publish Release, & Wait for Binaries

1. Create an annotated tag on the release commit and push it:
   ```sh
   git tag -a "$TAG" -m "Release $TAG"
   git push origin "$TAG"
   ```
2. Write the approved notes to a temp file and create/update the GitHub Release idempotently (so even if CI races ahead and auto-creates the release, your custom funny notes win):
   ```sh
   NOTES_FILE="$(mktemp)"
   trap 'rm -f "$NOTES_FILE"' EXIT
   cat <<'EOF' > "$NOTES_FILE"
   <approved release notes>
   EOF

   if gh release view "$TAG" >/dev/null 2>&1; then
     gh release edit "$TAG" --title "$TAG" --notes-file "$NOTES_FILE"
   else
     gh release create "$TAG" --title "$TAG" --notes-file "$NOTES_FILE"
   fi
   ```
3. Find and watch the `.github/workflows/release.yml` run for `$TAG`:
   ```sh
   gh run list --workflow release.yml --branch "$TAG" --limit 5 --json databaseId,status,conclusion,url
   ```
   - If no run appears immediately, wait a few seconds and re-check.
   - If it did not auto-trigger, dispatch it manually:
     ```sh
     gh workflow run release.yml -f tag="$TAG"
     ```
   - Watch it to completion:
     ```sh
     gh run watch <run-id> --exit-status
     ```

## Step 6: Verify Published Release & Assets

Confirm the tag target, notes, and all 8 expected attachments:

```sh
gh release view "$TAG" --json url,tagName,targetCommitish,assets --jq '{url, tag: .tagName, target: .targetCommitish, assets: [.assets[].name]}'
```

Expected assets:
- `wego_<tag>_linux_amd64.tar.gz`
- `wego_<tag>_linux_arm64.tar.gz`
- `wego_<tag>_darwin_amd64.tar.gz`
- `wego_<tag>_darwin_arm64.tar.gz`
- `wego_<tag>_windows_amd64.zip`
- `wego_<tag>_windows_arm64.zip`
- `wego_<tag>_freebsd_amd64.tar.gz`
- `SHA256SUMS`

Also double-check `git rev-list -n 1 "$TAG"` matches the intended commit and share the final GitHub Release URL with the user.
