## ADDED Requirements

### Requirement: Core RPC client
Crico SHALL use the selected Core system identity and its Describe, Read,
Plan and Apply methods. It SHALL not host product configuration servers.

#### Scenario: Dependency fails
- **WHEN** an Apply fails or its outcome is unknown
- **THEN** dependent resources are blocked and independent resources may run

### Requirement: Secret files
Crico SHALL support explicitly selected .env files as data sources and SHALL
never print or journal resolved sensitive values.

#### Scenario: A file contains a shell expression
- **WHEN** a secret file contains shell syntax
- **THEN** Crico treats it as literal data and never executes it

### Requirement: Recovery
Crico SHALL query Read operation after an interrupted Apply and SHALL
require product reconciliation when the outcome remains unknown.

#### Scenario: Receipt expired
- **WHEN** no receipt exists for an interrupted operation
- **THEN** no automatic Apply is sent
