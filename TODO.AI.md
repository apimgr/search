# AI.md alignment work

- [ ] Finish the remaining browser E2E failures against the current AI.md and IDEA.md, then rerun the affected scenarios. Latest fixes cover safe instant-answer markup, generated QR SVG downloads, native form navigation readiness, and mobile search layout assertions.
- [ ] Confirm whether the user-directed generated favicon and icon assets are project-owned original content before adding the ownership statement required in IDEA.md and `/server/about`.
- [ ] Run the final `make test` gate after the homepage API route implementation, then repeat checks affected by final changes and complete the checklist.
- [ ] Review the complete working-tree diff, prepare `.git/COMMIT_MESS`, commit and push through `gitcommit`, then check and resolve CI results.
