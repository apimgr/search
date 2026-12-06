# AI.md implementation backlog

- Resolve the AI.md PART 16 conflict between “Submit Button Behavior,” which requires every state-changing POST form to carry a hidden `submit_id`, and “Header and Navigation,” which requires the theme-toggle form to contain exactly `csrf_token` and `theme` with no extra hidden field. The implementation follows the newer global submit-once rule; adjust the theme form and route drift expectation after AI.md states the priority.
