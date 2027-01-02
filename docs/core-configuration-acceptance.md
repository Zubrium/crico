# Core configuration client acceptance

The staged-only source snapshot passed `npm ci --ignore-scripts`,
`make check`, `make race` and `make fuzz`. The HCL fuzz run executed
7,970 inputs in 3 seconds. Installation and Windows cross-build checks also
passed in the development checkout.

Core commit `fb8ce37` passed the SQLite/FS
`TestConfigurationControlPlaneSQLite/CricoClient` mTLS integration using
the binary built from the staged-only Crico snapshot. It exercises discovery,
plan, apply and repeat against the real Core RPC. Product-specific and
physical failover acceptance are separate from this client test.

The client does not retry an unknown effect. Recovery reads the operation
receipt and requires reconciliation when it cannot establish the outcome.
