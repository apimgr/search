# AI.md alignment work

- [ ] Get the coordinator's custom-bang no-JavaScript storage contract; document and implement its size and overflow behavior.
- [ ] Complete asset provenance documentation once owner-directed content ownership is confirmed.
- [ ] Implement remote Loki/syslog delivery, including redaction, bounded queues, retries, metrics, TLS paths and backup/restore support; update docs and tests. The obsolete Loki metrics endpoint has already been removed.
- [ ] Finish and rerun the full browser E2E suite against current AI.md and IDEA.md.
- [ ] Rerun `make test` after the latest edits, then run `make build`, Docker, lint, and strict documentation gates; complete the final AI.md checklist.
- [ ] Review the complete diff, prepare `.git/COMMIT_MESS`, commit and push through `gitcommit`, then check and resolve CI results.
