#!/usr/bin/env bash
# Build the photo site and upload it to the photos.thaniri.ca S3 bucket,
# then invalidate the CloudFront cache so the new content is served.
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
# Overridable with environment variables:
#   BUCKET      S3 bucket to upload to        (default: photos.thaniri.ca)
#   REGION      region of the bucket          (default: ca-central-1)
#   STACK_NAME  site CloudFormation stack     (default: thaniriPhotos)
set -euo pipefail

BUCKET="${BUCKET:-photos.thaniri.ca}"
REGION="${REGION:-ca-central-1}"
STACK_NAME="${STACK_NAME:-thaniriPhotos}"

dry_run=false
case "${1:-}" in
  "") ;;
  --dry-run) dry_run=true ;;
  *) echo "Usage: $0 [--dry-run]" >&2; exit 2 ;;
esac

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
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

echo "==> Deployed to https://$BUCKET/"
