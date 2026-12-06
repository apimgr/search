# CI/CD Rules (PART 27)

⚠️ **These rules are NON-NEGOTIABLE. Violations are bugs.** ⚠️

## CRITICAL - NEVER DO
- Use Makefile targets in CI/CD.
- Skip supported provider/platform workflows, security checks, or release verification.
- Embed credentials or use mutable third-party actions without the prescribed pinning.

## CRITICAL - ALWAYS DO
- Use explicit toolchain-container commands in workflows.
- Write specification-based regression tests before implementation; preserve existing behavior while changing its form.
- Keep CI behavior aligned across supported providers and use least-privilege permissions.
- Build/test all required platforms and publish only through the documented workflows.

## Key rules
- Workflows must match current project commands and generated artifact names.
- Use the canonical per-project Go cache paths in each toolchain container; provider persistence is optional and cold builds must work.
- Check CI runs after a push and resolve failures before reporting completion.

- This file is a concise navigation summary; read the complete current applicable AI.md PARTs and follow their cross-references before making changes.

For complete details, see AI.md PART 27.
