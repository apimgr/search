# Docker Rules (PART 26)

⚠️ **These rules are NON-NEGOTIABLE. Violations are bugs.** ⚠️

## CRITICAL - NEVER DO
- Place a Dockerfile in the repository root.
- Add a `USER` directive or create a user in the Dockerfile; the binary starts as root and drops privileges after initialization.
- Put build/runtime secrets in image layers.

## CRITICAL - ALWAYS DO
- Store Docker build files under `docker/` and follow the multi-stage image requirements.
- Start the application container as root so the binary can initialize permissions and drop privileges itself; keep runtime dependencies minimal and configure health checks.
- Write specification-based regression tests before implementation; preserve existing behavior while changing its form.
- Keep compose, image labels, build args, and docs consistent with the actual image.

## Key rules
- Build locally without publishing; CI owns image publication.
- Verify the produced image using the project image checks.
- The container health command invokes the server binary with `--status`, as specified in PART 26; preserve PART 13's status exit semantics.

- This file is a concise navigation summary; read the complete current applicable AI.md PARTs and follow their cross-references before making changes.

For complete details, see AI.md PART 26.
