# Validation

## Synthetic fixture

Run `make demo` from the repository root with Go 1.27 and Make. The first build requires the Go dependencies. The fixture uses no AWS account or credentials.

[Terminal capture](images/fixture.png) · [JSON report](../examples/report-demo.json) · [Inventory](../examples/inventory.json) · [Demo rates](../examples/rates-demo.json)

| Metric | Expected | Observed |
| --- | ---: | ---: |
| Volumes / addresses | 8 / 6 | 8 / 6 |
| Candidates | 4 | 4 |
| Priced / unpriced candidates | 3 / 1 | 3 / 1 |
| Protected | 1 | 1 |
| Unknown / skipped | 3 / 6 | 3 / 6 |
| Known monthly exposure | $8.45 | $8.45 |
| Protected amount excluded | $1.60 | $1.60 |

The two priced volumes contribute $0.80 and $4.00. The address adds $3.65 over 730 hours. The gp2 candidate has no applicable rate, so inventory coverage is complete while pricing coverage is incomplete. All amounts use synthetic rates.

Use `make demo-json` for JSON on stdout. The timestamp changes with each run. Run `make lint`, `make test` and `go test -race ./...` for local checks. SDK tests use fake clients and a loopback HTTP server.

Run `go test -count=1 -v ./tests` to check process exit codes. A complete scan returns 0. Invalid input returns 1. Incomplete inventory returns 2 even when the candidate gate is enabled. A complete scan with candidates and `--fail-on-candidate` returns 3.

## Live sandbox comparison

On 2026-12-20 UTC, CloudLeak authenticated through IAM Identity Center and verified the expected sandbox account in `eu-west-3`. Both reads completed. CloudLeak and the AWS CLI each reported **0 volumes and 0 addresses**. This verifies connectivity and empty responses only. No test resources were created, so no cleanup was needed.

The private rate file used the [AWS public IPv4 price](https://aws.amazon.com/vpc/pricing/) of $0.005 per hour. The regional gp3 price was unverified and omitted. There were no live findings to price. No bill comparison was performed.

To repeat the inventory check in an authorized sandbox, set the variables in the [quick start](../README.md) and confirm the account locally. Keep identity output private.

```sh
make build
aws sts get-caller-identity --profile "$PROFILE" --region "$REGION"
./bin/cloudleak scan --aws --profile "$PROFILE" --region "$REGION" \
  --expect-account "$EXPECTED_ACCOUNT" --format json
aws ec2 describe-volumes --include-managed-resources --profile "$PROFILE" \
  --region "$REGION" --query 'length(Volumes)' --output json
aws ec2 describe-addresses --profile "$PROFILE" --region "$REGION" \
  --query 'length(Addresses)' --output json
```

Compare the two counts with the corresponding JSON coverage entries in a stable inventory. A failed read cannot establish a zero count.
