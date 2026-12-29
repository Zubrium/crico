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

The SDK SHALL use product-provided handlers to obtain and change state. The product SHALL decide where and how to store that state and SHALL return opaque identifiers for resources.

#### Scenario: State access

- **WHEN** an operation needs current state
- **THEN** the SDK uses the registered product handler

### Requirement: Schema revision

A plan SHALL be bound to the schema version used to create it. The SDK SHALL reject application when the registration version has changed.

#### Scenario: Registration changed after planning

- **WHEN** the product changes its registered schema after a plan was created
- **THEN** applying the plan reports that a new plan is required

### Requirement: Service outputs

The product SHALL register named typed outputs and handlers for retrieving their values through the SDK.

#### Scenario: Output discovery

- **WHEN** the CLI requests service capabilities
- **THEN** the SDK includes the registered output names and types

#### Scenario: Output retrieval

- **WHEN** an authorized request retrieves a registered output
- **THEN** the SDK calls the product handler and returns a value matching the declared type
