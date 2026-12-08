# Frontend Rules (PART 16)

⚠️ **These rules are NON-NEGOTIABLE. Violations are bugs.** ⚠️

## CRITICAL - NEVER DO
- Use client-side rendering frameworks or add JavaScript for HTML/CSS-native behavior.
- Use hardcoded colors, fixed desktop-only layouts, or oversized unbounded SVGs.
- Make core pages or controls require JavaScript.

## CRITICAL - ALWAYS DO
- Render pages with Go templates on the server and make all features work without JavaScript.
- Keep every state-changing form usable without JavaScript; the server in-flight guard deduplicates matching submissions for the same form request, without a hidden submit ID.
- Make every submit button show a busy state and reject repeat submits without disabling the button or losing its submitted value.
- Write specification-based regression tests before implementation; preserve existing behavior while changing its form.
- Build mobile-first responsive layouts with dark/light/auto themes and accessible markup.
- Bound every SVG; use the prescribed icon sizes and accessible names/hidden decoration.
- Apply `word-break` rules to prevent long strings from breaking mobile layouts.

## Key rules
- Reuse shared components and styles; keep all server pages consistent with PART 16.
- Keep theme and direction handling in server-rendered HTML/CSS.
- Use the shared `path` helper for same-origin links, actions, and asset paths so reverse-proxy prefixes remain correct.
- A browser-only feature may depend on localStorage only when IDEA.md declares it unavailable without JavaScript.

- This file is a concise navigation summary; read the complete current applicable AI.md PARTs and follow their cross-references before making changes.

For complete details, see AI.md PART 16.
