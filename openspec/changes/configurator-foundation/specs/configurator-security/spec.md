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

### Requirement: Sensitive service outputs

The product SHALL mark sensitive outputs. The CLI SHALL transfer a sensitive output between services only to an explicitly authorized recipient. Sensitive values SHALL be excluded from logs and saved plans.

#### Scenario: Authorized recipient

- **WHEN** a sensitive output is requested by an explicitly authorized recipient
- **THEN** the CLI may pass the value to that recipient and omit it from logs and saved plans

#### Scenario: Unauthorized recipient

- **WHEN** a recipient is not explicitly authorized for the sensitive output
- **THEN** the CLI blocks the transfer

### Requirement: Secret binding for saved plans

The product SHALL issue an opaque verifiable binding identifier without exposing the secret value. The identifier SHALL be usable to verify a re-entered secret for a saved plan.

#### Scenario: Persisted plan

- **WHEN** the CLI saves a plan requiring a secret
- **THEN** the plan contains the binding identifier and no secret value
