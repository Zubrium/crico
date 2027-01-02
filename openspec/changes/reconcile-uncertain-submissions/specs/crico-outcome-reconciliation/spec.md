## ADDED Requirements

### Requirement: Reconcile uncertain submissions
Crico SHALL query the original idempotency key after an uncertain submission and SHALL NOT repeat the mutation to determine its outcome.

#### Scenario: The service accepted a request but the reply was lost
- **WHEN** a submission returns an unknown outcome
- **THEN** Crico reads its status using the original key

#### Scenario: Status is unavailable
- **WHEN** the status read fails
- **THEN** the journal retains the submitted state and dependent steps remain blocked

### Requirement: Validate operation status
Crico SHALL reject a status without an operation identity or a recognized state. Polling SHALL reject a change of operation identity.

#### Scenario: A service returns an unknown state
- **WHEN** Crico reads a status with an unrecognized state
- **THEN** Crico reports an uncertain outcome and does not advance dependent steps
