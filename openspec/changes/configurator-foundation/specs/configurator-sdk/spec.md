## ADDED Requirements

### Requirement: Product integration

The SDK SHALL allow a target service to register its configuration capabilities and expose the registered capabilities to the CLI on request. The service SHALL control how its configuration is handled.

#### Scenario: Discovery

- **WHEN** a CLI requests the capabilities of a service with registered capabilities
- **THEN** the SDK returns information about the capabilities registered by that service

### Requirement: Directory configuration

The SDK and CLI design SHALL support a configuration composed of multiple `.hcl` files in one directory, without using file names as execution order.

#### Scenario: Cross-file reference

- **WHEN** a configuration references a resource declared in another `.hcl` file in the same directory
- **THEN** the reference is resolved independently of file names

### Requirement: Resource references

Configurator SHALL support references between resources.

#### Scenario: Resource reference

- **WHEN** a resource refers to another declared resource
- **THEN** the reference is available for configuration processing

### Requirement: Product schema version

Configurator SHALL support an explicitly declared and validated schema version.

#### Scenario: Unsupported schema

- **WHEN** the declared schema version is unsupported
- **THEN** validation reports an error before configuration is applied

### Requirement: File references

Configuration SHALL support references to files used during configuration. Path resolution, transfer and integrity rules remain open for agreement.

#### Scenario: File reference

- **WHEN** configuration references a file
- **THEN** the reference is available for subsequent configuration handling
