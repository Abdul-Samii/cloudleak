# Synthetic fixture validation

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

Use `make demo-json` for JSON on stdout. The timestamp changes with each run. Run `make lint`, `make test` and `go test -race ./...` for local checks. SDK tests use fake clients and a loopback HTTP server. No live AWS validation was performed.

Run `go test -count=1 -v ./tests` to check process exit codes. A complete scan returns 0. Invalid input returns 1. Incomplete inventory returns 2 even when the candidate gate is enabled. A complete scan with candidates and `--fail-on-candidate` returns 3.
