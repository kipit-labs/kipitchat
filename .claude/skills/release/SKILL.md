---
name: release
description: Cut a kipitchat release — bump `VERSION` in a `chore(release): X.Y.Z` PR and merge it (the release workflow tags and publishes the image), then check the image. Use when the user says "release", "cut a release", "deploy", or invokes /release [version|major|minor|patch].
argument-hint: "[patch|minor|major|X.Y.Z]"
disable-model-invocation: true
---

# Release

A release is a chore PR that bumps the root `VERSION` file. Merging it into `main` runs
`.github/workflows/release.yml`: it tags the merged commit `X.Y.Z`, publishes `ghcr.io/kipit-labs/kipitchat:X.Y.Z` +
`:latest` (amd64, arm64) and the GitHub release with generated notes. It refuses a `VERSION` that isn't above the last
tag. Tags are bare semver, no `v` prefix.

## Steps

1. **Preflight** — stop and report if any fails:
   - on `main`, working tree clean (`git status --porcelain` empty)
   - `git fetch --tags origin`, then local `main` == `origin/main`
   - there are commits since the last tag (`git describe --tags --abbrev=0`; the first release has no tag yet)
   - `make cover`, `make test`, `make e2e` and `make lint` green

2. **Pick the version.** `$ARGUMENTS` may be `X.Y.Z` or `major|minor|patch`. Without one, infer from the
   conventional commits since the last tag (`git log <last>..HEAD --format=%s`): any `!:` or `BREAKING CHANGE` →
   major, any `feat` → minor, otherwise patch. There is no `VERSION` before the first release: its release PR adds
   the file, `0.1.0` unless the user says otherwise.

3. **Confirm with the user**: last tag → new version and the commit subjects included. Wait for a yes.

4. **Release PR, merged once green** (the repo doesn't allow auto-merge):
   ```sh
   git switch -c chore/release-X.Y.Z
   printf 'X.Y.Z\n' > VERSION
   git add VERSION && git commit -m "chore(release): X.Y.Z"
   git push -u origin chore/release-X.Y.Z
   gh pr create --title "chore(release): X.Y.Z" --body "Release X.Y.Z."
   gh pr checks --watch            # all green, else stop and show the failure
   gh pr merge --rebase --delete-branch
   ```
   No AI attribution on the commit or the PR. Never push a tag by hand: the workflow makes it.

5. **Wait for the image.** Once the PR is `MERGED`: `git switch main && git pull --ff-only && git branch -d
   chore/release-X.Y.Z`, then watch the run (`gh run list --workflow release.yml --limit 1`, `gh run watch <id>
   --exit-status`; on failure stop and show `gh run view <id> --log-failed`). Check the image is pullable:
   `docker manifest inspect ghcr.io/kipit-labs/kipitchat:X.Y.Z`.

6. **Deploy.** Not set up yet: kipitchat will run on kipitiny. Until then the release ends at the image.

7. **Report**: version, GitHub release URL and image tag.
