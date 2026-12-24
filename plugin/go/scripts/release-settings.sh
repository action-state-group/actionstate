#!/usr/bin/env bash
# The repository settings the company release depends on (RELEASING.md): capsule-cli's
# release settings (its scripts/release-settings.sh) scoped to this repository's company tag
# actionstate/v*, and the same protection for every package and module tag prefix. A repository
# admin runs this; nothing else applies these settings, and the publish workflow cannot.
#
#   plugin/go/scripts/release-settings.sh            print what would be applied
#   plugin/go/scripts/release-settings.sh --apply    apply it, then print what GitHub holds
#   plugin/go/scripts/release-settings.sh --show     print what GitHub holds
#
# It sets:
#   1. Three deployment environments, each approved by one of REVIEWERS:
#      `engine-go-release` for release-engine.yml (one engine/go tag), accepting only the
#      main branch;
#      `capsulectl-release` for full releases, accepting only actionstate/v*
#      tags (whoever pushed the tag may approve the run, evidencebook#1049); and
#      `capsulectl-release-candidate` for pre-releases, accepting only
#      actionstate/v*-* tags. Admins cannot bypass either. (The names are the
#      launchers' original ones, which the release workflow still names.)
#   2. Two tag rulesets. Creation: only the maintain and admin roles may create an
#      actionstate/v* tag (the release workflow pushes the per-package tags itself, so
#      those are not in the creation rule). Immutability: nobody may move, update or
#      delete an actionstate/v* tag, a per-package or Go module tag (each tag_prefix in
#      .github/company-packages.json and .github/releases.json) or an old capsulectl/v* tag.
#   3. Immutable releases, repository-wide: a published release's assets
#      cannot be replaced or removed.
set -euo pipefail

REPO="${REPO:-action-state-group/actionstate}"
COMPANY_TAGS="actionstate/v*"
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../../.." && pwd)"
# Every tag the repository's releases make: the company tag, the old module tags (bare v*, report/v*, capsulectl/v*;
# immutable for good, docs/design/module-paths.md section 4),
# and each package's own prefix, read from the two package files so a new package is covered by adding it there.
immutable_tags_json() {
  jq -n --arg company "$COMPANY_TAGS" \
    --slurpfile company_packages "$root/.github/company-packages.json" \
    --slurpfile releases "$root/.github/releases.json" '
    ([$company_packages[0], $releases[0]] | map(to_entries[] | select(.value | type == "object") | .value.tag_prefix // empty) ) as $prefixes
    | ([$company, "capsulectl/v*", "v*", "report/v*"] + ($prefixes | map(. + "*")) ) | unique'
}
REVIEWERS="${REVIEWERS:-ethanyzhang StevenMih}"
mode="${1:-}"
case "$mode" in
  "" | --apply | --show) ;;
  *) echo "usage: $0 [--apply | --show]" >&2; exit 2 ;;
esac

show() {
  for env in capsulectl-release capsulectl-release-candidate engine-go-release; do
    echo "== environment $env"
    gh api "repos/$REPO/environments/$env" \
      --jq '{can_admins_bypass, protection_rules, deployment_branch_policy}' || true
    gh api "repos/$REPO/environments/$env/deployment-branch-policies" \
      --jq '[.branch_policies[] | {name, type}]' || true
  done
  echo "== immutable releases"
  gh api "repos/$REPO/immutable-releases" || true
  echo "== tag rulesets"
  for id in $(gh api "repos/$REPO/rulesets?targets=tag" --jq '.[].id'); do
    gh api "repos/$REPO/rulesets/$id" \
      --jq '{name, enforcement, conditions, rules: [.rules[].type], bypass_actors}'
  done
}

if [ "$mode" = --show ]; then
  show
  exit 0
fi

reviewers_json='[]'
for login in $REVIEWERS; do
  id="$(gh api "users/$login" --jq .id)" || { echo "cannot resolve reviewer $login" >&2; exit 1; }
  reviewers_json="$(jq -c --argjson id "$id" '. + [{type: "User", id: $id}]' <<<"$reviewers_json")"
done

# environment NAME PREVENT_SELF_REVIEW PATTERN [tag|branch]
environment() {
  local kind="${4:-tag}"
  local body
  body="$(jq -n --argjson reviewers "$reviewers_json" --argjson prevent "$2" '{
    wait_timer: 0,
    prevent_self_review: $prevent,
    reviewers: $reviewers,
    can_admins_bypass: false,
    deployment_branch_policy: {protected_branches: false, custom_branch_policies: true}
  }')"
  if [ "$mode" != --apply ]; then
    printf 'PUT repos/%s/environments/%s\n%s\n' "$REPO" "$1" "$body"
    printf 'POST repos/%s/environments/%s/deployment-branch-policies {"name": "%s", "type": "%s"}\n\n' "$REPO" "$1" "$3" "$kind"
    return
  fi
  gh api -X PUT "repos/$REPO/environments/$1" --input - <<<"$body" >/dev/null
  local policies id
  policies="$(gh api "repos/$REPO/environments/$1/deployment-branch-policies" --jq '.branch_policies')"
  # Any other pattern could let a ref of the wrong kind into this environment.
  for id in $(jq -r --arg want "$3" --arg kind "$kind" '.[] | select(.type != $kind or .name != $want) | .id' <<<"$policies"); do
    gh api -X DELETE "repos/$REPO/environments/$1/deployment-branch-policies/$id" >/dev/null
  done
  if ! jq -e --arg want "$3" --arg kind "$kind" 'any(.[]; .type == $kind and .name == $want)' <<<"$policies" >/dev/null; then
    gh api -X POST "repos/$REPO/environments/$1/deployment-branch-policies" \
      -f name="$3" -f type="$kind" >/dev/null
  fi
}

# environment_holds PREVENT_SELF_REVIEW PATTERN ENVIRONMENT_JSON POLICIES_JSON [tag|branch]
# succeeds when GitHub's answers for an environment are what environment set.
environment_holds() {
  jq -e --argjson prevent "$1" --argjson reviewers "$reviewers_json" '
    .can_admins_bypass == false
    and .deployment_branch_policy == {protected_branches: false, custom_branch_policies: true}
    and any(.protection_rules[]; .type == "required_reviewers"
      and .prevent_self_review == $prevent
      and ([.reviewers[] | {type, id: .reviewer.id}] | sort) == ($reviewers | sort))' <<<"$3" >/dev/null \
    && jq -e --arg want "$2" --arg kind "${5:-tag}" '[.branch_policies[] | {name, type}] == [{name: $want, type: $kind}]' <<<"$4" >/dev/null
}

# check_environment NAME PREVENT_SELF_REVIEW PATTERN [tag|branch]: fail unless GitHub
# holds exactly what environment set.
check_environment() {
  local got policies
  got="$(gh api "repos/$REPO/environments/$1")"
  policies="$(gh api "repos/$REPO/environments/$1/deployment-branch-policies")"
  if ! environment_holds "$2" "$3" "$got" "$policies" "${4:-tag}"; then
    echo "environment $1 does not hold the settings (see --show). If can_admins_bypass is" >&2
    echo "not false, clear \"Allow administrators to bypass\" in its settings page." >&2
    return 1
  fi
}

# ruleset NAME RULES_JSON BYPASS_JSON TAGS_JSON
ruleset() {
  local body id
  body="$(jq -n --arg name "$1" --argjson tags "$4" --argjson rules "$2" --argjson bypass "$3" '{
    name: $name,
    target: "tag",
    enforcement: "active",
    conditions: {ref_name: {include: ($tags | map("refs/tags/" + .)), exclude: []}},
    rules: $rules,
    bypass_actors: $bypass
  }')"
  if [ "$mode" != --apply ]; then
    printf 'PUT or POST repos/%s/rulesets\n%s\n\n' "$REPO" "$body"
    return
  fi
  id="$(gh api "repos/$REPO/rulesets?targets=tag" --jq ".[] | select(.name == \"$1\") | .id")"
  if [ -n "$id" ]; then
    gh api -X PUT "repos/$REPO/rulesets/$id" --input - <<<"$body" >/dev/null
  else
    gh api -X POST "repos/$REPO/rulesets" --input - <<<"$body" >/dev/null
  fi
}

environment capsulectl-release false 'actionstate/v*'
environment capsulectl-release-candidate false 'actionstate/v*-*'
environment engine-go-release false main branch

# Repository role ids: 2 is maintain, 5 is admin.
ruleset "company release tags: maintainers create" '[{"type": "creation"}]' \
  '[{"actor_id": 2, "actor_type": "RepositoryRole", "bypass_mode": "always"},
    {"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always"}]' \
  "$(jq -cn --arg t "$COMPANY_TAGS" '[$t]')"
ruleset "release tags: immutable" \
  '[{"type": "update"}, {"type": "deletion"}, {"type": "non_fast_forward"}]' '[]' "$(immutable_tags_json)"

if [ "$mode" = --apply ]; then
  # An owner-enforced setting is already on and refuses the PUT (HTTP 409); only a setting that is off is written.
  if [ "$(gh api "repos/$REPO/immutable-releases" --jq .enabled 2>/dev/null || echo false)" != true ]; then
    gh api -X PUT "repos/$REPO/immutable-releases" >/dev/null
  fi
else
  printf 'PUT repos/%s/immutable-releases\n' "$REPO"
fi

if [ "$mode" = --apply ]; then
  show
  check_environment capsulectl-release false 'actionstate/v*'
  check_environment capsulectl-release-candidate false 'actionstate/v*-*'
  check_environment engine-go-release false main branch
  if [ "$(gh api "repos/$REPO/immutable-releases" --jq .enabled)" != true ]; then
    echo "immutable releases are not enabled (see --show)" >&2
    exit 1
  fi
  echo "applied and checked"
fi
