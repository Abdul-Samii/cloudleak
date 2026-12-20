# Reading a finding

- **EBS_UNATTACHED** requires an available volume with an explicitly empty attachment list, a positive size and a volume type. Creation time cannot establish when it was detached.
- **EIP_UNASSOCIATED** requires a VPC allocation in the Amazon pool with no association ID, instance, network interface or private IP association. An attached network interface alone rules out a candidate.
- **CANDIDATE** means the structural rule matched. Ask the owner about disaster recovery, retention and infrastructure state before deciding what to do.
- **PROTECTED** means a matching resource has the exact tag key `cloudleak:keep` with a case-insensitive value of `true`. Its estimate is displayed separately and excluded from the candidate total and exit gate.
- **UNKNOWN** means evidence is insufficient or inconsistent. Examples include an available volume with attachments and an address without a known pool.
- **SKIPPED** resources count toward the inventory but stay out of the findings table. Examples include attached volumes, service-managed resources, customer-owned addresses and carrier addresses.
- Unknown price and unknown classification are separate. An unattached gp2 volume can be a candidate without contributing to the known total.
