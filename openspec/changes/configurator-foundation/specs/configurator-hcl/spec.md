## ADDED Requirements

### Requirement: Directory configuration

The CLI SHALL treat .hcl files in one configuration directory as a single configuration without using file names as execution order. Environment selection SHALL remain external.

#### Scenario: Cross-file reference

- **WHEN** a resource references a resource declared in another file in the directory
- **THEN** the reference resolves independently of file names

### Requirement: HCL evaluation

The CLI SHALL parse HCL into typed configuration. The language SHALL support typed blocks, references, variables, locals, functions, for_each, count, conditions and modules. Exact expression and module rules remain open in QUESTIONS.md.

#### Scenario: Invalid configuration

- **WHEN** HCL cannot be parsed or a reference cannot be resolved
- **THEN** the CLI reports a diagnostic before sending the invalid configuration for application

### Requirement: Schema version

Configuration SHALL explicitly declare a schema version. The service SHALL reject an unsupported version before applying configuration.

#### Scenario: Unsupported version

- **WHEN** the requested schema version is unsupported
- **THEN** no configuration changes are applied

### Requirement: File references

Configuration SHALL support typed file references or file(). The CLI SHALL read only from the configuration directory and explicitly allowed directories, checking symbolic links. It SHALL transfer file contents as a separate stream and verify SHA-256 and size again before transfer.

#### Scenario: Changed file

- **WHEN** a file differs from the planned checksum or size
- **THEN** the CLI reports the change and does not transfer it as the planned file

#### Scenario: Path outside allowed roots

- **WHEN** a file resolves outside the allowed directories
- **THEN** the CLI rejects the reference
