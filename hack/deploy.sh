#!/usr/bin/env bash
# Build the photo site and upload it to its S3 bucket, then invalidate the
# CloudFront cache so the new content is served.
#
# Usage: hack/deploy.sh [--dry-run]
#
# Runs inside the Nix dev shell (re-executing itself via `nix develop` if
# go, exiftool or aws are not on PATH). AWS credentials come from the usual
# AWS CLI sources, e.g. AWS_PROFILE set in .envrc.local.
#
# Cache headers:
#   img/*        public, max-age=31536000, immutable   (file names contain a content hash)
#   everything   public, max-age=300                   (HTML, fragments, css/js, robots, sitemap)
#
# Settings come from deploy.env at the repo root:
#   DOMAIN      the site's domain, also the S3 bucket's name
#   REGION      region of the bucket and the site stack
#   STACK_NAME  site CloudFormation stack (infra/site.yaml)
# Environment variables of the same names override it, and BUCKET overrides
# the bucket name.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Values from the environment win over deploy.env.
env_domain="${DOMAIN:-}" env_region="${REGION:-}" env_stack="${STACK_NAME:-}"
if [[ -f "$repo_root/deploy.env" ]]; then
  # deploy.env holds plain VAR=value settings; nothing for shellcheck to follow.
  # shellcheck source=/dev/null
  source "$repo_root/deploy.env"
fi
DOMAIN="${env_domain:-${DOMAIN:-}}"
REGION="${env_region:-${REGION:-}}"
STACK_NAME="${env_stack:-${STACK_NAME:-}}"
BUCKET="${BUCKET:-$DOMAIN}"
for setting in DOMAIN REGION STACK_NAME; do
  if [[ -z "${!setting}" ]]; then
    echo "$setting is not set: add it to deploy.env" >&2
    exit 2
  fi
done

dry_run=false
case "${1:-}" in
  "") ;;
  --dry-run) dry_run=true ;;
  *) echo "Usage: $0 [--dry-run]" >&2; exit 2 ;;
esac

cd "$repo_root"

if ! command -v go >/dev/null || ! command -v exiftool >/dev/null || ! command -v aws >/dev/null; then
  echo "==> go, exiftool or aws not found, re-running inside the Nix dev shell"
  exec nix develop "$repo_root" --command "$repo_root/hack/deploy.sh" "$@"
fi

echo "==> Checking AWS credentials"
aws sts get-caller-identity --query Arn --output text

echo "==> Building site"
go run ./cmd/photos build

sync_args=(--delete --region "$REGION")
if "$dry_run"; then
  sync_args+=(--dryrun)
fi

# Images first, so pages that reference new images never go live before them.
echo "==> Uploading public/img/ to s3://$BUCKET/img"
aws s3 sync public/img "s3://$BUCKET/img" "${sync_args[@]}" \
  --cache-control "public, max-age=31536000, immutable"

# The build's output-folder marker is not part of the site.
echo "==> Uploading the rest of public/ to s3://$BUCKET"
aws s3 sync public/ "s3://$BUCKET" "${sync_args[@]}" \
  --exclude "img/*" \
  --exclude ".photos-output" \
  --cache-control "public, max-age=300"

if "$dry_run"; then
  echo "==> Dry run: skipping CloudFront invalidation"
  exit 0
fi

echo "==> Invalidating CloudFront cache"
distribution_id="$(aws cloudformation describe-stack-resource \
  --stack-name "$STACK_NAME" \
  --logical-resource-id CDNDistribution \
  --region "$REGION" \
  --query StackResourceDetail.PhysicalResourceId \
  --output text)"
aws cloudfront create-invalidation \
  --distribution-id "$distribution_id" \
  --paths '/*' \
  --query Invalidation.Id \
  --output text

echo "==> Deployed to https://$DOMAIN/"
