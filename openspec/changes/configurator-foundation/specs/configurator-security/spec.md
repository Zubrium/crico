## ADDED Requirements

### Requirement: Endpoint protection

The SDK SHALL support Unix sockets with filesystem permissions and HTTPS with explicitly configured authentication. The SDK SHALL invoke the product-provided authorization mechanism. The product SHALL enforce business permissions.

#### Scenario: Unauthorized request

- **WHEN** the product authorization mechanism denies an operation
- **THEN** the operation is not executed

### Requirement: Secret handling

Secrets SHALL be supplied through external variables or secret files. Diagnostics, logs and saved plans SHALL mask secret values.

#### Scenario: Sensitive value in a plan

- **WHEN** a plan contains a sensitive input
- **THEN** its saved representation does not expose the secret value

### Requirement: Secret binding for saved plans

The product SHALL issue an opaque verifiable binding identifier without exposing the secret value. The identifier SHALL be usable to verify a re-entered secret for a saved plan.

#### Scenario: Persisted plan

- **WHEN** the CLI saves a plan requiring a secret
- **THEN** the plan contains the binding identifier and no secret value
