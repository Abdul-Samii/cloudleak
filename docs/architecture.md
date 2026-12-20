# Architecture and access

- `cmd/cloudleak` requires exactly one input mode. Fixture mode reads synthetic JSON without loading AWS configuration.
- `internal/inventory` converts either input to the same regional snapshot. The AWS adapter retains association evidence and the protection marker while discarding address values and unrelated tags.
- AWS mode uses an explicit shared profile with resolved credentials or a named IAM Identity Center session. Static credential environment variables, credential processes and role chains are rejected.
- SSO uses the session’s own region for temporary role credentials. The SDK may refresh the cached session. CloudLeak does not write access keys.
- [GetCallerIdentity](https://docs.aws.amazon.com/STS/latest/APIReference/API_GetCallerIdentity.html) checks the expected account before EC2 calls. The [IAM policy](iam-policy.json) grants the two inventory reads.
- Each distinct region is scanned sequentially. CloudLeak paginates [DescribeVolumes](https://docs.aws.amazon.com/AWSEC2/latest/APIReference/API_DescribeVolumes.html) and calls [DescribeAddresses](https://docs.aws.amazon.com/AWSEC2/latest/APIReference/API_DescribeAddresses.html) once. Requests have up to three attempts under a shared timeout of 30 seconds by default.
- Failed reads and pagination cycles mark coverage incomplete. Successful results remain visible. Inspect coverage by region and rule before using the total.
- `internal/scan` classifies and prices the snapshot. `internal/report` renders the same ordered findings as a table or versioned JSON on stdout. Errors go to stderr.
