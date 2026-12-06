# API Rules (PART 13, 14, 15)

⚠️ **These rules are NON-NEGOTIABLE. Violations are bugs.** ⚠️

## CRITICAL - NEVER DO
- Expose internal `/debug/*`, metrics, or Tor control routes in OpenAPI.
- Skip request validation, authorization, or consistent error envelopes.
- Drift route definitions, OpenAPI, GraphQL, and server behavior.

## CRITICAL - ALWAYS DO
- Follow the canonical versioned API route patterns and access rules.
- Write specification-based regression tests before implementation; preserve existing behavior while changing its form.
- Document every public route with correct methods, schemas, and responses.
- Keep TLS and Let's Encrypt configuration secure and operator-controlled.
- Keep GraphQL public and read-only; operator and owner data stays REST-only.

## Key rules
- The server owns API work; clients consume the server contract.
- Internal routes remain internal and must be excluded from served/generated OpenAPI.
- Treat documented one-off POST actions as the only exception to noun-only routes; keep route inventory, OpenAPI, GraphQL, and handlers aligned.

- This file is a concise navigation summary; read the complete current applicable AI.md PARTs and follow their cross-references before making changes.

For complete details, see AI.md PART 13, 14, 15.
