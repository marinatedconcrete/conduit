# Development

Use the devcontainer CLI. Run `just format` before each commit.
Run `just check` for the same lint and race tests as CI.
Run `just build-image` and `just smoke` on a host with Docker and just.
Keep all tests independent of external peers, production keys and cluster access.

Use Conventional Commits for commits and PR titles.
Use ASD-STE100 Issue 9 for documentation and comments. Use short active sentences and American English.
Keep the target fixed. Use only the WireGuard stack for outbound TCP.
Do not log command arguments, tunnel state, keys or payloads.
