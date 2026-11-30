# AI.md alignment work

- [ ] Finish the remaining browser E2E failures against the current AI.md and IDEA.md, then rerun the affected scenarios. Latest fixes cover safe instant-answer markup, generated QR SVG downloads, native form navigation readiness, and mobile search layout assertions.
- [ ] Resolve the homepage API schema gap: AI.md requires `/api/{api_version}/homepage` using homepage data fields from IDEA.md, but IDEA.md defines no response fields; then implement the route and make the HTML homepage render from its handler.
- [ ] Run the final project gates in order: generators, `make test`, all required platform builds, Docker image/runtime checks, strict documentation build, and direct lint checks.
- [ ] Review the complete working-tree diff, prepare `.git/COMMIT_MESS`, commit and push through `gitcommit`, then check and resolve CI results.
