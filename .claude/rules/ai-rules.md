# AI Rules (PART 0, 1)

⚠️ **These rules are NON-NEGOTIABLE. Violations are bugs.** ⚠️

## CRITICAL - NEVER DO
- Guess when the specification, product definition, or repository can answer.
- Implement before reading the complete relevant PART and following its cross-references.
- Modify AI.md or add unspecified behavior.
- Leave stubs, partial implementations, or TODO/FIXME/HACK markers.

## CRITICAL - ALWAYS DO
- Treat AI.md as the read-only implementation source of truth and IDEA.md as product behavior.
- Change implementation form without removing existing feature behavior; never weaken, skip, or delete a test to make a change pass.
- For every change, write a regression test from the applicable specification first and verify that it fails before implementing the fix.
- Keep implementation, IDEA.md, README, API descriptions, and docs synchronized.
- Finish the current section before following references, then return to the original section.
- Verify changes against the relevant PARTs and FINAL CHECKPOINT.

## Key rules
- Read the current relevant PARTs completely before changes; refresh these summaries whenever AI.md changes.
- Ask only when a material product decision is absent from both AI.md and IDEA.md.
- Search for reusable code and preserve existing user changes.
- Do not claim checks that were not run.
- AI.md is read-only; log only verified internal AI.md issues in the shared template issue tracker.

- This file is a concise navigation summary; read the complete current applicable AI.md PARTs and follow their cross-references before making changes.

For complete details, see AI.md PART 0, 1.
