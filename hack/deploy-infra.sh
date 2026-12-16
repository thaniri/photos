#!/usr/bin/env bash
# Create or update the site's three CloudFormation stacks, in order:
#   1. edge  (us-east-1)  infra/edge.yaml   TLS certificate, AWS WAF web ACL
#   2. site  (REGION)     infra/site.yaml   S3 bucket, CloudFront, DNS, budget
#   3. plan  (us-east-1)  infra/plan.yaml   CloudFront Free flat-rate plan
# Each stack's outputs are passed to the next. Safe to re-run: unchanged
# stacks are left alone. See docs/deploying.md for what each step does.
#
# Usage: hack/deploy-infra.sh [--dry-run] [--no-plan]
#   --dry-run   lint and validate the templates, and show what would change
#               in stacks that already exist, without changing anything
#   --no-plan   skip the plan stack (stay on pay-as-you-go pricing)
#
# Settings come from deploy.env at the repo root (DOMAIN, HOSTED_ZONE,
# REGION, STACK_NAME, EDGE_STACK_NAME, PLAN_STACK_NAME); environment
# variables of the same names override it. Also read from the environment:
#   BUDGET_ALERT_EMAIL  address for the budget alerts. Needed when the site
#                       stack is created; later runs keep the previous value.
#
# Runs inside the Nix dev shell (re-executing itself via `nix develop` if aws
# or cfn-lint are not on PATH). AWS credentials come from the usual AWS CLI
# sources, e.g. AWS_PROFILE.
# The settings (REGION, DOMAIN, ...) are assigned indirectly with printf -v,
# which shellcheck can't follow.
# shellcheck disable=SC2153
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

usage() { echo "Usage: $0 [--dry-run] [--no-plan]" >&2; exit 2; }
dry_run=false
with_plan=true
for arg in "$@"; do
  case "$arg" in
    --dry-run) dry_run=true ;;
    --no-plan) with_plan=false ;;
    *) usage ;;
  esac
done

# Values from the environment win over deploy.env.
settings=(DOMAIN HOSTED_ZONE REGION STACK_NAME EDGE_STACK_NAME PLAN_STACK_NAME)
for s in "${settings[@]}"; do printf -v "env_$s" '%s' "${!s:-}"; done
if [[ -f "$repo_root/deploy.env" ]]; then
  # deploy.env holds plain VAR=value settings; nothing for shellcheck to follow.
  # shellcheck source=/dev/null
  source "$repo_root/deploy.env"
fi
for s in "${settings[@]}"; do
  env_var="env_$s"
  printf -v "$s" '%s' "${!env_var:-${!s:-}}"
  if [[ -z "${!s}" ]]; then
    echo "$s is not set: add it to deploy.env" >&2
    exit 2
  fi
done
BUDGET_ALERT_EMAIL="${BUDGET_ALERT_EMAIL:-}"

cd "$repo_root"

if ! command -v aws >/dev/null || ! command -v cfn-lint >/dev/null; then
  echo "==> aws or cfn-lint not found, re-running inside the Nix dev shell"
  exec nix develop "$repo_root" --command "$repo_root/hack/deploy-infra.sh" "$@"
fi

# stack_status REGION STACK prints the stack's status, or NONE if it doesn't exist.
stack_status() {
  local out
  if out="$(aws cloudformation describe-stacks --region "$1" --stack-name "$2" \
      --query 'Stacks[0].StackStatus' --output text 2>&1)"; then
    echo "$out"
  elif [[ "$out" == *"does not exist"* ]]; then
    echo NONE
  else
    echo "$out" >&2
    return 1
  fi
}

# output REGION STACK KEY prints one of the stack's outputs.
output() {
  aws cloudformation describe-stacks --region "$1" --stack-name "$2" \
    --query "Stacks[0].Outputs[?OutputKey=='$3'].OutputValue" --output text
}

# deploy_stack REGION STACK TEMPLATE PARAM=VALUE... creates or updates a stack.
# In a dry run it prints the changes an update would make instead. For a
# stack that doesn't exist yet it sets stop=true, as later stacks need its
# outputs.
stop=false
deploy_stack() {
  local region="$1" stack="$2" template="$3" status
  shift 3
  status="$(stack_status "$region" "$stack")"
  case "$status" in
    ROLLBACK_COMPLETE)
      echo "$stack failed when it was created and must be deleted before retrying:" >&2
      echo "  aws cloudformation delete-stack --region $region --stack-name $stack" >&2
      echo "See \"When something fails\" in docs/deploying.md for why it failed." >&2
      exit 1 ;;
    *_IN_PROGRESS)
      echo "$stack is busy ($status). Wait for it to finish, then re-run." >&2
      exit 1 ;;
  esac

  if ! "$dry_run"; then
    if [[ "$status" == NONE ]]; then
      echo "==> Creating $stack ($region, $template)"
    else
      echo "==> Updating $stack ($region, $template)"
    fi
    aws cloudformation deploy --region "$region" --stack-name "$stack" \
      --template-file "$template" --no-fail-on-empty-changeset \
      --parameter-overrides "$@"
    return 0
  fi

  if [[ "$status" == NONE ]]; then
    echo "==> Dry run: would create $stack ($region, $template), then the stacks after it"
    stop=true
    return 0
  fi
  echo "==> Dry run: changes to $stack ($region, $template)"
  local result changeset
  result="$(aws cloudformation deploy --region "$region" --stack-name "$stack" \
    --template-file "$template" --no-fail-on-empty-changeset --no-execute-changeset \
    --parameter-overrides "$@")"
  changeset="$(grep -o 'arn:aws[^ ]*:changeSet/[^ ]*' <<<"$result" | head -1 || true)"
  if [[ -z "$changeset" ]]; then
    echo "    no changes"
    return 0
  fi
  aws cloudformation describe-change-set --region "$region" --change-set-name "$changeset" \
    --query 'Changes[].ResourceChange.[Action,LogicalResourceId,ResourceType,Replacement]' \
    --output table
  aws cloudformation delete-change-set --region "$region" --change-set-name "$changeset"
}

echo "==> Checking AWS credentials"
caller="$(aws sts get-caller-identity --query Arn --output text)"
echo "$caller"
if [[ "$caller" == *":root" ]]; then
  echo "warning: signed in as the account's root user; an IAM Identity Center user or IAM role is safer" >&2
fi

echo "==> Linting and validating templates"
cfn-lint infra/*.yaml
aws cloudformation validate-template --region us-east-1 --template-body file://infra/edge.yaml >/dev/null
aws cloudformation validate-template --region "$REGION" --template-body file://infra/site.yaml >/dev/null
aws cloudformation validate-template --region us-east-1 --template-body file://infra/plan.yaml >/dev/null

zone_id="$(aws route53 list-hosted-zones-by-name --dns-name "$HOSTED_ZONE" --max-items 1 \
  --query 'HostedZones[0].[Name,Id]' --output text)"
if [[ "${zone_id%%$'\t'*}" != "${HOSTED_ZONE%.}." ]]; then
  echo "Route 53 has no hosted zone named $HOSTED_ZONE" >&2
  exit 1
fi
zone_id="${zone_id##*/}"
echo "==> Hosted zone $HOSTED_ZONE is $zone_id"

site_params=(DomainName="$DOMAIN" HostedZoneId="$zone_id")
site_status="$(stack_status "$REGION" "$STACK_NAME")"
if [[ -n "$BUDGET_ALERT_EMAIL" ]]; then
  site_params+=(BudgetAlertEmail="$BUDGET_ALERT_EMAIL")
elif [[ "$site_status" == NONE ]] && ! "$dry_run"; then
  echo "BUDGET_ALERT_EMAIL is not set: the site stack doesn't exist yet and needs it, e.g." >&2
  echo "  BUDGET_ALERT_EMAIL=you@example.com $0 $*" >&2
  exit 2
fi

# finish ends the run once a dry run reaches a stack that doesn't exist yet.
finish() {
  if "$dry_run"; then
    echo "==> Dry run: nothing was changed"
  else
    echo "==> Infrastructure is up to date. Upload the site with hack/deploy.sh"
  fi
  exit 0
}

deploy_stack us-east-1 "$EDGE_STACK_NAME" infra/edge.yaml \
  DomainName="$DOMAIN" HostedZoneId="$zone_id"
if "$stop"; then finish; fi
cert_arn="$(output us-east-1 "$EDGE_STACK_NAME" CertificateArn)"
web_acl_arn="$(output us-east-1 "$EDGE_STACK_NAME" WebAclArn)"

deploy_stack "$REGION" "$STACK_NAME" infra/site.yaml \
  "${site_params[@]}" CertificateArn="$cert_arn" WebAclArn="$web_acl_arn"
if "$stop"; then finish; fi
distribution_id="$(output "$REGION" "$STACK_NAME" DistributionId)"

if "$with_plan"; then
  deploy_stack us-east-1 "$PLAN_STACK_NAME" infra/plan.yaml \
    DistributionId="$distribution_id" WebAclArn="$web_acl_arn"
  if ! "$dry_run" && ! "$stop"; then
    plan_status="$(output us-east-1 "$PLAN_STACK_NAME" Status)"
    echo "==> Flat-rate plan: $plan_status"
    if [[ "$plan_status" != ACTIVE ]]; then
      echo "warning: the plan is not ACTIVE; see \"When something fails\" in docs/deploying.md" >&2
    fi
  fi
fi

finish
