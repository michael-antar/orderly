#!/usr/bin/env bash
set -euo pipefail

# The image is built from TAG, but the branch can advance while it builds.
# Update the latest branch tip only if none of this image's inputs changed.
image=$1
shift

git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"

for attempt in {1..5}; do
  git fetch --no-tags origin "$BRANCH"
  if ! git merge-base --is-ancestor "$TAG" FETCH_HEAD; then
    echo "Build commit is no longer on $BRANCH; refusing stale rollout."
    exit 0
  fi
  if ! git diff --quiet "$TAG" FETCH_HEAD -- "$@"; then
    echo "Image inputs changed since $TAG; a newer build must roll out."
    exit 0
  fi

  git switch --detach FETCH_HEAD
  current=$(IMAGE=$image yq -r '.images[] | select(.name == strenv(IMAGE)) | .newTag // ""' deploy/overlays/prod/kustomization.yaml)
  if [[ -n "$current" && "$current" != "$TAG" ]] &&
    git cat-file -e "$current^{commit}" 2>/dev/null &&
    git merge-base --is-ancestor "$TAG" "$current"; then
    echo "A newer image is already pinned; refusing stale rollout."
    exit 0
  fi
  IMAGE=$image yq -i '(.images[] | select(.name == strenv(IMAGE))).newTag = strenv(TAG)' deploy/overlays/prod/kustomization.yaml
  git add deploy/overlays/prod/kustomization.yaml
  if git diff --cached --quiet; then
    exit 0
  fi
  git commit -m "deploy(${image#orderly-}): ${TAG:0:7}"
  if git push origin "HEAD:refs/heads/$BRANCH"; then
    exit 0
  fi
  echo "Branch advanced during rollout; retrying against its new tip ($attempt/5)."
done

echo "Could not update the image pin after 5 attempts."
exit 1
