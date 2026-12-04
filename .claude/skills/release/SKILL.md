---
name: release
description: Cut a kipitchat release — bump `VERSION` in a `chore(release): X.Y.Z` PR and merge it (the release workflow tags and publishes the image), then deploy it to the homelab. Use when the user says "release", "cut a release", "deploy", or invokes /release [version|major|minor|patch].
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

6. **Deploy.** Prod runs on the homelab k3s cluster: ArgoCD auto-syncs `main` of `~/work/homelab/ops` (origin
   `git.mathieuhoyer.fr/homelab/ops`), so the push is the deploy.

   **TODO: the ops manifests for kipitchat don't exist yet** (no `clusters/homelab/infrastructure/kipitchat/`, no
   ArgoCD application). Until someone adds them, stop here, say so in the report, and end the release at the image.
   What they need is in `docs/design.md` (Stack), modelled on `minecraft/` there: one replica (`Recreate`), pinned to
   `homelab/site: offsite` with the `homelab/region` toleration; HTTP through the Cloudflare tunnel to Traefik (an
   ingress); `hostPort` 7881 UDP and TCP for voice with `KIPITCHAT_PUBLIC_IP` set to that node's public IP; `/data`
   on a `local-path` volume, backed up by a nightly CronJob (`VACUUM INTO`, uploaded to Garage) since Velero doesn't
   reach that node.

   Once they exist, pin the tag only now that the image exists:
   ```sh
   cd ~/work/homelab/ops
   git status --porcelain            # must be empty, else stop
   git checkout main && git pull --ff-only
   docker buildx imagetools inspect ghcr.io/kipit-labs/kipitchat:X.Y.Z --format '{{.Manifest.Digest}}'
   ```
   In `clusters/homelab/infrastructure/kipitchat/deployment.yaml`, set the image to
   `ghcr.io/kipit-labs/kipitchat:X.Y.Z@<digest>` (exact version and digest, never `latest`); `git diff` shows only
   that line. Then `git commit -am "chore(kipitchat): bump image to X.Y.Z" && git push origin main`. ArgoCD can take a
   while to notice: `ssh mat@morpheus 'sudo -n kubectl -n argocd annotate application kipitchat
   argocd.argoproj.io/refresh=hard --overwrite'`. Check the rollout there:
   `sudo -n kubectl -n kipitchat rollout status deploy/kipitchat`, then the public URL's `/api/health` answers 204.
   To roll back, pin the previous version's tag and digest the same way (the git log of that file has it).

7. **Report**: version, GitHub release URL, image tag, and the ops commit with the rollout and health check results
   (or that the deploy waits on the ops manifests).
