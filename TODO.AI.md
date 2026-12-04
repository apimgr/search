# AI-owned work

## Dependency order

1. Align configuration file discovery, precedence, and yaml.d migration with
   AI.md PART 5.
2. Align config writes, key migration, secret placement, and first-run seeds
   with that merged-file model.
3. Implement the always-on remote SQLite mirror required by AI.md PART 8,
   including startup fallback, journal replay, synchronization, and health state.
4. Align locale-aware date/time formatting and client timezone behavior with
   AI.md PART 30.
5. Update configuration documentation, examples, tests, and generated command
   references to match the final behavior.
6. Run the complete verification gates and remove this completed task before
   its commit.

## Work

- [ ] Align configuration loading, saving, migration, environment handling,
  and operator documentation with the latest AI.md PART 5 and PART 29.
- [ ] Implement and verify the AI.md PART 8 remote SQLite mirror.
- [ ] Implement AI.md PART 30 locale-aware date/time formatting on all
  user-facing surfaces and use the client machine timezone for CLI/TUI output.
