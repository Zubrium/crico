## ADDED Requirements

### Requirement: Separate Go module

The CLI SHALL be implemented in a Go module separate from the SDK module.

#### Scenario: Independent modules

- **WHEN** the SDK and CLI modules are inspected
- **THEN** each has its own Go module definition

### Requirement: Remote configuration endpoint

The CLI SHALL communicate with configured service endpoints using JSON-RPC 2.0 over HTTP. It SHALL request registered capabilities and associate each configuration block with an explicitly configured service.

#### Scenario: Multiple services

- **WHEN** a configuration references two configured services
- **THEN** the CLI addresses each service through its corresponding endpoint

### Requirement: Commands and output

The CLI SHALL provide fmt, validate, schema, plan, apply, diff, inspect, import and status. It SHALL support human-readable output and JSON through --output json.

#### Scenario: Machine output

- **WHEN** the user selects JSON output
- **THEN** the CLI emits a machine-readable result
