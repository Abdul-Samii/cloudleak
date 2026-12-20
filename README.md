# CloudLeak

CloudLeak is a read-only Go CLI that finds unattached EBS volumes and unassociated Amazon-provided Elastic IPs. Each finding shows the evidence and, when rates are available, an estimated monthly list price. CloudLeak never deletes or modifies infrastructure.

## Try the synthetic demo

From the repository root with Go 1.27 and Make, run the following commands. The first build downloads Go dependencies. The demo needs no AWS account or credentials.

```sh
make demo
make demo-json
```

The [sample inventory](examples/inventory.json) contains 14 resources. Four need review. The three priced candidates total **$8.45/month** at synthetic rates. The gp2 volume remains unpriced, and the protected volume’s $1.60 is excluded. See the [JSON report](examples/report-demo.json).

![Synthetic terminal scan showing complete inventory, one unpriced candidate and a protected volume](docs/images/fixture.png)

## Scan an authorized AWS account

Use a [read-only profile](docs/iam-policy.json). Set `PROFILE`, `REGION` and `EXPECTED_ACCOUNT` to the profile name, target region and independently confirmed 12-digit account ID. For a named IAM Identity Center session, first run `aws sso login --profile "$PROFILE"`.

```sh
make build
./bin/cloudleak scan --aws --profile "$PROFILE" \
  --region "$REGION" --expect-account "$EXPECTED_ACCOUNT"
```

Repeat `--region` for additional regions. Add `--format json` for automation or `--rates FILE` for [verified regional estimates](docs/pricing.md). Without rates, costs are unknown. Keep live resource IDs private.

## How it works

```text
Fixture JSON ─┐
              ├─► Normalize inventory ─► Classify and protect ─► Estimate ─► Table or JSON
AWS SDK v2 ───┘
```

A scan describes one point in time. It cannot establish how long a resource has been idle, whether it can be removed safely, or what you would save. Check ownership, infrastructure code and retention requirements before acting.

## Verification

Run `make lint` and `make test`. Local tests cover detection, pricing, SDK requests and process exit codes. Detection on populated inventories was tested with synthetic data.

### Live AWS sandbox scan

CloudLeak and the AWS CLI both found zero EBS volumes and zero Elastic IPs in Paris (`eu-west-3`). Both inventory queries completed successfully.

![Redacted CloudLeak terminal showing a complete live AWS scan with zero volumes and zero addresses](docs/images/aws-live-redacted.png)

*The account ID, local username and hostname are redacted.*

[Architecture](docs/architecture.md) · [Detection rules](docs/detection.md) · [Pricing](docs/pricing.md) · [Validation and exit codes](docs/validation.md)
