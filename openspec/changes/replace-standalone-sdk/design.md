## Boundaries

Core owns resource registration, validation, storage, authorization and
execution. Crico compiles HCL using Describe, sends Plan for the complete
graph and issues one Apply per resource in dependency order. Read operation
reconciles an interrupted response. Unknown results block automatic retries.

The CLI keeps local journals without secret values. An explicitly selected
.env file is parsed as data, never executed. Process environment overrides
are disabled unless explicitly selected. Sensitive values are redacted from
plans, diagnostics and logs. Existing user changes are preserved.

## Core client execution
The Core client uses one explicit system per plan, HTTPS with a client
certificate and a Core bearer credential. HCL resource blocks declare an
intent (manage, adopt, delete), attributes, nested blocks and depends_on.
A traversal resource.type.name.output is a typed output reference. Plan files
contain permissions and addresses only; desired values are re-read for Apply.
An on-disk journal records submission before sending Apply. An interrupted
submission is reconciled through Read operation; unknown outcomes never cause
another Apply. A plan with diagnostics cannot be applied.
