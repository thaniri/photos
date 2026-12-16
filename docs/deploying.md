# Deploying to AWS

How to put the site on AWS the first time, check that it works, and update
or remove it later. After the first time, publishing changes is just
`hack/deploy.sh` (see the [README](../README.md#deploying)).

- [What gets created](#what-gets-created)
- [Before you start](#before-you-start)
- [The quick way: one script](#the-quick-way-one-script)
- [1. Load the settings](#1-load-the-settings)
- [2. Create the edge stack](#2-create-the-edge-stack)
- [3. Create the site stack](#3-create-the-site-stack)
- [4. Create the plan stack](#4-create-the-plan-stack)
- [5. Upload the site](#5-upload-the-site)
- [6. Check the live site](#6-check-the-live-site)
- [Changing the stacks later](#changing-the-stacks-later)
- [When something fails](#when-something-fails)
- [Removing everything](#removing-everything)

---

## What gets created

Three CloudFormation stacks, created in this order because each needs
outputs from the one before:

| # | Stack (`deploy.env`) | Region | Template | Creates |
|---|---|---|---|---|
| 1 | `EDGE_STACK_NAME` | `us-east-1` | `infra/edge.yaml` | TLS certificate for `DOMAIN`, validated through DNS. AWS WAF web ACL that blocks any IP sending more than 1,000 requests in 5 minutes. |
| 2 | `STACK_NAME` | `REGION` | `infra/site.yaml` | Private S3 bucket named `DOMAIN`. CloudFront distribution that reads it through Origin Access Control, with the web ACL attached. CloudFront Function serving `index.html` for `/path/`. DNS A and AAAA records. Monthly budget alert. |
| 3 | `PLAN_STACK_NAME` | `us-east-1` | `infra/plan.yaml` | Subscribes the distribution to CloudFront's Free flat-rate plan: $0/month, no overage charges. |

The edge and plan stacks are in `us-east-1` because CloudFront only accepts
certificates and web ACLs from there, and flat-rate plans are managed there.

## Before you start

- **Tools:** run everything below from the repo root inside `nix develop`.
- **AWS login:** `aws sts get-caller-identity` should print your account.
  Use an IAM Identity Center user or an IAM role rather than the account's
  root user.
- **Account type:** AWS Free Tier accounts (the free-only account type) can't
  use flat-rate plans. Older paid accounts can.
- **Hosted zone:** the domain's parent zone (`HOSTED_ZONE`) must already be
  in Route 53, and the domain must not already have A or AAAA records.
- **`deploy.env`:** set `DOMAIN`, `HOSTED_ZONE`, `REGION` and the three
  stack names.
- **Budget email:** decide which address gets budget alerts. It's passed on
  the command line, so it never goes into the repo.
- **The site builds:** `go run ./cmd/photos build` finishes without errors,
  and `site.toml` has `base_url` set to `https://<DOMAIN>`.

`aws cloudformation deploy` waits until the stack is finished and prints
`Successfully created/updated stack`. If it prints anything else, see
[When something fails](#when-something-fails).

## The quick way: one script

`hack/deploy-infra.sh` does steps 1 to 4 below: it lints and validates the
templates, finds the hosted zone, and creates or updates the three stacks in
order, passing each one's outputs to the next.

```sh
hack/deploy-infra.sh --dry-run                               # check; change nothing
BUDGET_ALERT_EMAIL=you@example.com hack/deploy-infra.sh      # first run
hack/deploy-infra.sh                                         # later runs
```

- `--dry-run` shows what would change in stacks that exist, and stops at the
  first one that doesn't, since the ones after it need its outputs.
- `--no-plan` skips the plan stack, leaving the site on pay-as-you-go.
- `BUDGET_ALERT_EMAIL` is only needed when the site stack is created. Later
  runs keep the address it was created with.
- It's safe to re-run: stacks with nothing to change are left alone, and it
  stops with instructions if a stack is busy or failed while being created.

Then continue at [5. Upload the site](#5-upload-the-site). The steps below
do the same by hand.

## 1. Load the settings

In one shell, which you keep for all the steps below:

```sh
. ./deploy.env

zone_id="$(aws route53 list-hosted-zones-by-name --dns-name "$HOSTED_ZONE" \
  --query 'HostedZones[0].Id' --output text | cut -d/ -f3)"
echo "$zone_id"
```

`zone_id` should look like `Z0123456789ABCDEFGHIJ`. If it prints `None`,
the hosted zone doesn't exist.

## 2. Create the edge stack

```sh
aws cloudformation deploy --region us-east-1 --stack-name "$EDGE_STACK_NAME" \
  --template-file infra/edge.yaml \
  --parameter-overrides DomainName="$DOMAIN" HostedZoneId="$zone_id"
```

Takes a few minutes: CloudFormation adds a validation record to the hosted
zone and waits for the certificate to be issued.

Then read its outputs:

```sh
edge_output() {
  aws cloudformation describe-stacks --region us-east-1 --stack-name "$EDGE_STACK_NAME" \
    --query "Stacks[0].Outputs[?OutputKey=='$1'].OutputValue" --output text
}
cert_arn="$(edge_output CertificateArn)"
web_acl_arn="$(edge_output WebAclArn)"
echo "$cert_arn"; echo "$web_acl_arn"
```

To change the rate limit, add `RateLimitPerIP=<n>` to the
`--parameter-overrides` (the default is 1000 requests per 5 minutes).

## 3. Create the site stack

```sh
aws cloudformation deploy --region "$REGION" --stack-name "$STACK_NAME" \
  --template-file infra/site.yaml \
  --parameter-overrides DomainName="$DOMAIN" HostedZoneId="$zone_id" \
    CertificateArn="$cert_arn" WebAclArn="$web_acl_arn" \
    BudgetAlertEmail=<your email>

distribution_id="$(aws cloudformation describe-stacks --region "$REGION" --stack-name "$STACK_NAME" \
  --query "Stacks[0].Outputs[?OutputKey=='DistributionId'].OutputValue" --output text)"
echo "$distribution_id"
```

Takes 5 to 15 minutes, mostly for CloudFront.

The budget covers the whole AWS account, not just this site. It emails when
the month's spend passes 80% of $10 or is forecast to pass $10. To change
the amount, add `MonthlyBudgetUSD=<n>` to the `--parameter-overrides`.

The bucket is empty at this point, so the site answers with errors until
step 5.

## 4. Create the plan stack

```sh
aws cloudformation deploy --region us-east-1 --stack-name "$PLAN_STACK_NAME" \
  --template-file infra/plan.yaml \
  --parameter-overrides DistributionId="$distribution_id" WebAclArn="$web_acl_arn"

aws cloudformation describe-stacks --region us-east-1 --stack-name "$PLAN_STACK_NAME" \
  --query "Stacks[0].Outputs[?OutputKey=='Status'].OutputValue" --output text
```

The status should be `ACTIVE`. Free plans start immediately, with no
approval step.

What the plan does:

- It allows 1M requests and 100 GB of transfer a month, and includes 5 GB
  of S3 storage. Those aren't hard limits: AWS keeps serving above them and
  never bills overage. It may slow delivery if usage stays high, and emails
  you at 50%, 80% and 100% of the allowance.
- Requests the web ACL blocks don't count towards the allowance.
- S3 requests, and storage above 5 GB, are billed as usual: cents a month
  for a site this size.
- While subscribed, the web ACL can't be detached from the distribution.

If this stack fails with "not eligible for this subscription tier", the
distribution uses something the Free plan doesn't support. The error doesn't
say what. See
[When something fails](#when-something-fails). The site works without the
plan; it's just billed pay-as-you-go.

## 5. Upload the site

```sh
hack/deploy.sh --dry-run      # build, then list what would be uploaded
hack/deploy.sh                # build, upload, clear the CloudFront cache
```

The first upload sends every image, so it takes a while. Later deploys only
upload what changed.

## 6. Check the live site

```sh
site="https://$DOMAIN"

# Front page: 200, with the short cache time.
curl -sI "$site/" | grep -i -E '^HTTP|^cache-control'

# A full-size image: cached for a year, and no GPS data in it.
img="$(curl -s "$site/" | grep -o '/img/[^" ]*-full\.jpg' | head -1)"
curl -sI "$site$img" | grep -i -E '^HTTP|^cache-control'
curl -s "$site$img" | exiftool - | grep -ci gps          # expect 0

# A missing page: 404, showing the site's 404 page.
curl -sI "$site/nope/" | grep -i '^HTTP'

# A folder URL without its trailing slash: redirected to the one with it.
curl -sI "$site/album" | grep -i -E '^HTTP|^location'

# The bucket itself: refused (403), so nothing bypasses CloudFront.
# (Path-style URL: a bucket name with dots breaks HTTPS on bucket.s3… URLs.)
curl -sI "https://s3.$REGION.amazonaws.com/$DOMAIN/index.html" | grep -i '^HTTP'

# The web ACL is attached, and the plan is active.
aws cloudfront get-distribution --id "$distribution_id" \
  --query Distribution.DistributionConfig.WebACLId --output text
aws pricing-plan-manager list-subscriptions --region us-east-1
```

Expected:

| Check | Result |
|---|---|
| Front page | `HTTP/2 200`, `cache-control: public, max-age=300` |
| Image | `HTTP/2 200`, `cache-control: public, max-age=31536000, immutable`, GPS count `0` |
| Missing page | `HTTP/2 404` |
| Folder without slash | `HTTP/2 301`, `location: /album/` |
| Bucket | `403` |
| Web ACL | the `web_acl_arn` from step 2 |
| Plan | one subscription with tier `FREE` |

Then open the site in a browser: open a photo, use the arrow keys, swipe on
a phone, and use Back to close the photo.

DNS can take a few minutes to reach your network after step 3. If `curl`
can't resolve the domain yet, wait and retry.

## Changing the stacks later

Edit the template, then run the same `aws cloudformation deploy` command as
when creating it. Parameters you leave out keep their previous values, so
you only list the ones you change. Add `--no-fail-on-empty-changeset` when
there may be nothing to change.

Two things can't be changed through the plan stack: the plan's tier, and
removing the web ACL from the distribution while subscribed.

## When something fails

When `aws cloudformation deploy` fails, the stack rolls back. Find the
reason:

```sh
aws cloudformation describe-stack-events --region <region> --stack-name <stack> \
  --query "StackEvents[?contains(ResourceStatus, 'FAILED')].[LogicalResourceId,ResourceStatusReason]" \
  --output table
```

A stack that failed while being created is left in `ROLLBACK_COMPLETE`, and
has to be deleted before you try again:

```sh
aws cloudformation delete-stack --region <region> --stack-name <stack>
aws cloudformation wait stack-delete-complete --region <region> --stack-name <stack>
```

Common causes:

| Symptom | Cause and fix |
|---|---|
| Edge stack waits a long time on `TLSCert` | The validation record can't be seen: check that the hosted zone is the one the domain's registrar points to, and that no CAA record on the zone forbids Amazon. |
| Site stack: bucket already exists | Bucket names are global. Someone else, or an old stack, owns `DOMAIN`. Use another domain. |
| Site stack: record already exists | `DOMAIN` already has A or AAAA records. Remove them, or use another domain. |
| Plan stack: "not eligible for this subscription tier" | The distribution uses something the Free plan doesn't support, and the error doesn't say what. One known cause: a price class other than `PriceClass_All`. Change `infra/site.yaml`, update the site stack, delete the failed plan stack and run it again; or skip the plan. |
| Plan stack: account not eligible | The account is on the AWS Free Tier. Skip the plan. |
| `hack/deploy.sh` can't find the stack | `STACK_NAME` or `REGION` in `deploy.env` don't match the site stack. |

## Removing everything

Delete in reverse order. The plan has to go first, because while it's
active the web ACL can't be detached, and the bucket has to be empty before
the site stack can delete it.

```sh
. ./deploy.env

aws cloudformation delete-stack --region us-east-1 --stack-name "$PLAN_STACK_NAME"
aws cloudformation wait stack-delete-complete --region us-east-1 --stack-name "$PLAN_STACK_NAME"

aws s3 rm "s3://$DOMAIN" --recursive
aws cloudformation delete-stack --region "$REGION" --stack-name "$STACK_NAME"
aws cloudformation wait stack-delete-complete --region "$REGION" --stack-name "$STACK_NAME"

aws cloudformation delete-stack --region us-east-1 --stack-name "$EDGE_STACK_NAME"
aws cloudformation wait stack-delete-complete --region us-east-1 --stack-name "$EDGE_STACK_NAME"
```

Cancelling a Free plan takes effect immediately.
