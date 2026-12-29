## ADDED Requirements

### Requirement: Planning and application

The SDK SHALL support a read-only plan through product handlers and application of the resulting changes. The product SHALL decide how to store and use state and SHALL return opaque resource identifiers.

#### Scenario: Version conflict

- **WHEN** the authoritative revision differs from the planned revision
- **THEN** the dependent branch stops and the result requests a new plan

### Requirement: Configuration project identity

The user SHALL specify a stable project ID in CLI configuration. The product SHALL associate managed resources with that ID and return opaque resource keys.

#### Scenario: Project isolation

- **WHEN** a plan is created for one project
- **THEN** resources managed only by another project are outside its managed set

### Requirement: Managed resource deletion

Applying a configuration SHALL delete removed resources only if the product identifies them as created or explicitly adopted by that configuration project. The product SHALL establish ownership before deletion.

#### Scenario: Removed managed resource

- **WHEN** a managed resource is absent from the applied configuration
- **THEN** the plan includes deletion and application executes it

#### Scenario: Unmanaged resource

- **WHEN** a resource is absent from the configuration and has not been created or adopted by its project
- **THEN** application leaves the resource unchanged

### Requirement: Recoverable operations

The SDK and CLI SHALL support idempotency keys and status lookup for interrupted application. Long operations SHALL return an operation ID and expose status and results. The SDK SHALL require separate retention intervals for statuses and idempotency keys.

#### Scenario: Lost response

- **WHEN** the CLI loses the response to an apply request and the key is still valid
- **THEN** it checks operation status before retrying with the same idempotency key

#### Scenario: Expired key

- **WHEN** the idempotency key has expired and the outcome is unknown
- **THEN** the CLI reports the uncertain result and requests reconciliation with product state without an automatic retry

#### Scenario: Missing retention configuration

- **WHEN** either required retention interval is absent
- **THEN** SDK configuration fails

### Requirement: Registered actions

Products SHALL be able to register actions invoked by explicit HCL action blocks.

#### Scenario: Action invocation

- **WHEN** an authorized configuration includes a registered action
- **THEN** the SDK invokes the product handler for that action

### Requirement: Saved plans

A saved plan SHALL include schema versions, service identity and revisions, exclude secret values and be checked before application. The CLI SHALL obtain required secrets again from the external source and verify their binding through the opaque identifier issued by the product.

#### Scenario: Stale saved plan

- **WHEN** a saved plan no longer matches the service or revisions
- **THEN** application rejects the stale plan

#### Scenario: Secret binding mismatch

- **WHEN** a re-entered secret fails the product's binding verification
- **THEN** the saved plan is rejected without exposing the secret

### Requirement: Cross-service dependencies

The CLI SHALL resolve named typed service outputs, build a dependency graph across explicitly addressed services and pass results to dependent blocks.

#### Scenario: Service unavailable

- **WHEN** one service is unavailable
- **THEN** the CLI marks dependent branches blocked and continues independent branches

#### Scenario: Cross-service reference

- **WHEN** a block depends on a named output from another service
- **THEN** the CLI passes the output after the source operation succeeds

#### Scenario: Output unknown during planning

- **WHEN** a required output is available only after application
- **THEN** the plan marks its value unknown and defers planning the dependent operation until the value is available

#### Scenario: Deferred plan approval

- **WHEN** the source operation returns the required output
- **THEN** the CLI builds the dependent plan and requests approval before making dependent changes

#### Scenario: Deferred plan not approved

- **WHEN** the dependent plan is not approved
- **THEN** the CLI does not apply its changes
