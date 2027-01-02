## Why

A service can accept a mutation and return an unknown outcome. Treating every RPC error as a rejection prevents recovery of the accepted operation.

## What changes

Reconcile uncertain submissions by their original idempotency key. Reject invalid operation status responses and keep dependent steps blocked until the outcome is known.

## Impact

Crico execution, group submission, status and rollback validation. No new RPC methods or automatic mutation retries.
