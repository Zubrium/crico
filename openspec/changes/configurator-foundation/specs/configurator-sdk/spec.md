## ADDED Requirements

### Requirement: Product integration

The Go SDK SHALL let the product register resource schemas, supported operation handlers and actions through an explicit Go API. The product SHALL control business processing and state storage.

#### Scenario: Discovery

- **WHEN** a CLI requests capabilities
- **THEN** the SDK returns the capabilities currently registered by the product

#### Scenario: Registration changes

- **WHEN** the product changes registration after the listener starts
- **THEN** the exposed schema version changes and the updated capabilities can be discovered

### Requirement: Listener lifecycle

The product SHALL explicitly start and stop the SDK listener at its configured address. The product MAY run without the listener.

#### Scenario: Disabled listener

- **WHEN** the product does not start the listener
- **THEN** the product can continue running without a configuration endpoint

### Requirement: Product state ownership

The SDK SHALL use product-provided handlers to obtain and change state. The product SHALL decide where and how to store that state.

#### Scenario: State access

- **WHEN** an operation needs current state
- **THEN** the SDK uses the registered product handler
