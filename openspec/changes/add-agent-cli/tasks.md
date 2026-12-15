## 1. Discovery and records

- [ ] 1.1 Define version 1 record schemas, command metadata and stable error codes. Add a coverage test for every public command and alias.
- [ ] 1.2 Add global `--json`, discoverable help outside projects, and structured argument errors. Verify normal terminal output still works.

## 2. Inspection and recipe editing

- [ ] 2.1 Render inspection from typed facts. Test missing inputs, unsupported access, redaction and inspection without executing project code.
- [ ] 2.2 Return structured skill listings and implement preview, apply and no-op results for add and remove. Test that preview leaves the manifest unchanged.

## 3. Workload execution

- [ ] 3.1 Add noninteractive supervision and separate control and output channels for Apple Container and Colima Compose.
- [ ] 3.2 Test both runtimes with binary output, simulated result records, nonzero exits, launch errors, interruption and cleanup.

## 4. Verification

- [ ] 4.1 Document discovery and examples. Exercise the agent workflow using only CLI output, including a failed operation and recovery.
- [ ] 4.2 Run strict OpenSpec validation, Go tests and vet. Check existing recipes and human CLI behavior before archiving.
