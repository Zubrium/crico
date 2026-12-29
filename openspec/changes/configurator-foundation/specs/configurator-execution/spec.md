## ADDED Requirements

### Requirement: Planning and application

The SDK SHALL support a read-only plan through product handlers and application of the resulting changes. The product SHALL decide how to store and use state and SHALL return opaque resource identifiers.

#### Scenario: Version conflict

- **WHEN** the authoritative revision differs from the planned revision
- **THEN** the dependent branch stops and the result requests a new plan

### Requirement: Managed resource deletion

Applying a configuration SHALL delete removed resources only if the product identifies them as created or explicitly adopted by that configuration project. The product SHALL establish ownership before deletion.

#### Scenario: Removed managed resource

- **WHEN** a managed resource is absent from the applied configuration
- **THEN** the plan includes deletion and application executes it

#### Scenario: Unmanaged resource

- **WHEN** a resource is absent from the configuration and has not been created or adopted by its project
- **THEN** application leaves the resource unchanged

### Requirement: Recoverable operations

The SDK and CLI SHALL support idempotency keys and status lookup for interrupted application. Long operations SHALL return an operation ID and expose status and results. The SDK SHALL require an explicit retention configuration for statuses and idempotency keys.

#### Scenario: Lost response

- **WHEN** the CLI loses the response to an apply request
- **THEN** it checks operation status before retrying with the same idempotency key

#### Scenario: Missing retention configuration

- **WHEN** the product has not configured the required retention period
- **THEN** SDK configuration fails

### Requirement: Registered actions

Products SHALL be able to register actions invoked by explicit HCL action blocks.

#### Scenario: Action invocation

- **WHEN** an authorized configuration includes a registered action
- **THEN** the SDK invokes the product handler for that action

### Requirement: Saved plans

A saved plan SHALL include schema versions, service identity and revisions, exclude secret values and be checked before application. The CLI SHALL obtain required secrets again from the external source and verify their binding to the plan.

#### Scenario: Stale saved plan

- **WHEN** a saved plan no longer matches the service or revisions
- **THEN** application rejects the stale plan

### Requirement: Cross-service dependencies

The CLI SHALL resolve named service outputs, build a dependency graph across explicitly addressed services and pass results to dependent blocks.

#### Scenario: Service unavailable

- **WHEN** one service is unavailable
- **THEN** the CLI marks dependent branches blocked and continues independent branches

#### Scenario: Cross-service reference

- **WHEN** a block depends on a named output from another service
- **THEN** the CLI passes the output after the source operation succeeds
