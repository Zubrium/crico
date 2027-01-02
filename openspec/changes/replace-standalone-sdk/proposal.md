## Why

Core owns configuration execution and persistence. Crico becomes its HCL
client and removes the standalone server SDK.

## What Changes

Consume the Core configuration RPC, retain the CLI library and HCL engine,
remove the old server SDK and move reusable neutral contracts to Core first.
Support explicitly selected ordinary .env files as secret sources.

## Impact

Breaking RPC and package changes. No compatibility server or fallback.
