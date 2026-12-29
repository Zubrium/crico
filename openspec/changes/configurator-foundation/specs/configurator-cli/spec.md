## ADDED Requirements

### Requirement: Separate Go module

The CLI SHALL be implemented in a Go module separate from the SDK module.

#### Scenario: Independent modules

- **WHEN** the SDK and CLI modules are inspected
- **THEN** each has its own Go module definition

### Requirement: Remote configuration endpoint

The CLI SHALL communicate with a target service's configuration endpoint using JSON-RPC 2.0 over HTTP and SHALL be able to request its registered capabilities.

#### Scenario: Capability request

- **WHEN** the CLI connects to a configured service endpoint
- **THEN** it can request the capabilities registered by the service

#### Scenario: Configuration delivery

- **WHEN** the CLI sends configuration to a service
- **THEN** the service determines how to handle the configuration
