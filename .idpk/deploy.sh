#!/usr/bin/env bash
# Opens the pull request that deploys this app to one environment of its
# tenant, on the instances repository checked out in ./instances. Run by the
# ci and promote workflows, from the directory holding ./app and ./instances.
#
#   deploy.sh staging   the image the CI just built ($IMAGE), with app.yaml
#   deploy.sh prod      exactly what runs in staging: the spec and the image
#                       digest of the staging manifest on the instances
#                       repository's main branch
#
# Environment: TENANT, INSTANCES (<owner>/<repo>), GH_TOKEN (can push to it
# and open pull requests), APP_SLUG (the GitHub App, for the commit author),
# IMAGE (staging), AUTHOR (who triggered it).
set -euo pipefail

env=$1
name=$(yq eval '.name' app/app.yaml)
namespace="$TENANT-$env"
target="apps/$namespace/$name.yaml"
cd instances

# The tenant must exist and run in this environment.
tenant_file="tenants/$TENANT.yaml"
[ -f "$tenant_file" ] || { echo "::error::No tenant $TENANT in $INSTANCES ($tenant_file)"; exit 1; }
if ! yq eval '(.spec.environments // ["staging", "prod"]) | contains(["'"$env"'"])' "$tenant_file" | grep -q true; then
  echo "::error::Tenant $TENANT doesn't run in $env (spec.environments in $tenant_file)"
  exit 1
fi

mkdir -p "$(dirname "$target")"
case "$env" in
  staging)
    ../app/.idpk/render.sh "$namespace" "$IMAGE" > "$target.new"
    ;;
  prod)
    source="apps/$TENANT-staging/$name.yaml"
    [ -f "$source" ] || { echo "::error::$name isn't deployed to staging yet ($source on main)"; exit 1; }
    IMAGE=$(yq eval '.spec.images.app' "$source")
    # The spec from staging. The annotations stay prod's own: a deletion
    # confirmed in staging must not be copied to prod.
    NAMESPACE=$namespace yq eval '
      {
        "apiVersion": .apiVersion,
        "kind": .kind,
        "metadata": {"name": .metadata.name, "namespace": strenv(NAMESPACE)},
        "spec": .spec
      }' "$source" > "$target.new"
    if [ -f "$target" ] && [ "$(yq eval '.metadata.annotations // {} | length' "$target")" != 0 ]; then
      yq eval-all -i 'select(fileIndex == 0).metadata.annotations = select(fileIndex == 1).metadata.annotations | select(fileIndex == 0)' "$target.new" "$target"
    fi
    ;;
  *) echo "unknown environment: $env" >&2; exit 1 ;;
esac
mv "$target.new" "$target"

if git diff --quiet -- "$target" && git ls-files --error-unmatch "$target" >/dev/null 2>&1; then
  echo "$target is already up to date: nothing to deploy."
  exit 0
fi

digest=${IMAGE##*@sha256:}
branch="deploy/$name-$env-${digest:0:12}"
bot_id=$(gh api "/users/${APP_SLUG}%5Bbot%5D" --jq .id)
git config user.name "${APP_SLUG}[bot]"
git config user.email "${bot_id}+${APP_SLUG}[bot]@users.noreply.github.com"
git switch -c "$branch"
git add "$target"
git commit -q -m "deploy: $name to $namespace" -m "Image: $IMAGE"
git push -q origin "$branch"

title="Deploy $name to $namespace"
case "$env" in
  staging) why="Built by ${GITHUB_SERVER_URL}/${GITHUB_REPOSITORY}/actions/runs/${GITHUB_RUN_ID} from ${GITHUB_REPOSITORY}@${GITHUB_SHA::7}, pushed by $AUTHOR." ;;
  prod) why="Promotes the image and the spec running in $TENANT-staging, requested by $AUTHOR (${GITHUB_SERVER_URL}/${GITHUB_REPOSITORY}/actions/runs/${GITHUB_RUN_ID})." ;;
esac
url=$(gh pr create --repo "$INSTANCES" --head "$branch" --base main --title "$title" --body "$(printf '%s\n\nImage: `%s`\n\nMerging deploys it: Argo CD syncs the `App`, and the platform composes it.' "$why" "$IMAGE")")
echo "Opened $url"

# Older deployment pull requests of this app to this environment are
# superseded.
gh pr list --repo "$INSTANCES" --state open --json number,headRefName \
  --jq ".[] | select(.headRefName | startswith(\"deploy/$name-$env-\")) | select(.headRefName != \"$branch\") | .number" |
while read -r n; do
  [ -n "$n" ] || continue
  gh pr close "$n" --repo "$INSTANCES" --delete-branch --comment "Superseded by $url."
done
