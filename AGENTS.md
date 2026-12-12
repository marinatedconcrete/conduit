# Development

Use the devcontainer CLI. Run `just format` before each commit.
Run `just check` for the same lint and race tests as CI.
Run `just build-image` and `just smoke` on a host with Docker and just.
Keep tests independent of production keys, external peers and existing clusters.
Run `just e2e` on a Docker host for the separate Kind job. See the README for prerequisites.

Use Conventional Commits for commits and PR titles.
Use ASD-STE100 Issue 9 for documentation and comments. Use short active sentences and American English.
Keep the target fixed. Use only the WireGuard stack for outbound TCP.
Do not log command arguments, tunnel state, keys or payloads.
