# Monthly estimates

- Check the region, units and effective date against [Amazon EBS pricing](https://aws.amazon.com/ebs/pricing/) and [Amazon VPC public IPv4 pricing](https://aws.amazon.com/vpc/pricing/). CloudLeak does not query billing or pricing APIs.
- The [demo rate file](../examples/rates-demo.json) illustrates the schema and uses synthetic values. AWS mode rejects demo rates. Supply a separate file with schema version 1, mode `verified-list-price`, currency `USD`, an official AWS source URL, an `as_of` date in YYYY-MM-DD format and a `regions` map.
- Verify rates yourself. CloudLeak checks the format and warns after 90 days. Omit unverified rates. If no file is supplied, all candidate prices are unknown.
- Standard regional gp3 storage uses provisioned GiB × monthly storage rate. Add IOPS above 3,000 and throughput above 125 MiB/s, each multiplied by its monthly unit rate. See [gp3 performance](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html).
- Missing performance attributes or a required extra rate make the entire gp3 estimate unknown. Other volume types and special locations are unpriced.
- Eligible regional Amazon IPv4 allocations use the hourly rate × 730 hours. The same 730-hour month represents continuous allocation throughout the report.
- Enter nonnegative decimal strings with up to six fractional digits. CloudLeak sums integer micro-USD before rounding half up to cents for display. JSON uses null for an unknown finding price.
- The known total excludes protected resources and unpriced candidates. It omits taxes, discounts, credits and other charges. It cannot predict realized savings.
