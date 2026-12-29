## ADDED Requirements

### Requirement: Planning and application

The SDK SHALL support a read-only plan through product handlers and application of the resulting changes. The product SHALL own its persisted state.

#### Scenario: Version conflict

- **WHEN** the authoritative version differs from the planned version
- **THEN** the dependent branch stops and the result requests a new plan

### Requirement: Removed resources

Applying a configuration SHALL delete resources removed from that configuration. The identity and ownership boundary used to determine the managed set remain to be agreed in QUESTIONS.md.

#### Scenario: Removed managed resource

- **WHEN** a previously managed resource is absent from the applied configuration and its ownership is established
- **THEN** the plan includes its deletion and application executes that deletion

#### Scenario: Unknown ownership

- **WHEN** ownership cannot be established
- **THEN** the operation reports the ambiguity without deleting the resource

### Requirement: Recoverable operations

The SDK and CLI SHALL support idempotency keys and status lookup for interrupted application. Long operations SHALL return an operation ID and expose status and results. The product MAY register actions in addition to resource operations.

#### Scenario: Lost response

- **WHEN** the CLI loses the response to an apply request
- **THEN** it checks operation status before retrying with the same idempotency key

### Requirement: Saved plans

A saved plan SHALL include schema versions, service identity and revisions, exclude secret values and be checked before application.

#### Scenario: Stale saved plan

- **WHEN** a saved plan no longer matches the service or revisions
- **THEN** application rejects the stale plan

### Requirement: Cross-service dependencies

The CLI SHALL build a dependency graph across explicitly addressed services and pass results to dependent blocks.

#### Scenario: Cross-service reference

- **WHEN** a block depends on a result from another service
- **THEN** the CLI passes that result to the dependent block after the source operation succeeds
