---
title: Pull Requests
description: What a pull request to MCP Notify should contain and how it is reviewed
icon: material/source-pull
---

# Pull Requests

## Before you open one

1. Fork the repository and branch from `main`. Branch names that describe the work, such as `fix/feed-title` or `docs/cli-pages`, are easy to review.
2. Make the change with tests. A bug fix includes a test that failed before the fix. See [Testing](testing.md).
3. Run the checks:

    ```bash
    go vet ./...
    go test ./...
    gofmt -s -l $(git diff --name-only --diff-filter=AM -- '*.go')   # prints nothing when clean
    ```

4. Update the docs and `CHANGELOG.md` (under `[Unreleased]`) for anything a user or operator would notice. If you edited `docs/` or `mkdocs.yml`, run `mkdocs build --strict`.
5. Write [conventional commit](code-style.md#commit-messages) messages with one topic per commit.

## In the pull request description

- What changed and why.
- How you verified it: the command you ran and what you observed.
- Anything a reviewer should look at closely, for example a behavior change to an API route (also update `api/openapi.yaml`).

## Review

A maintainer reviews every pull request. Expect questions about test coverage and about changes to the public API, the CLI flags, the configuration keys and the database tables, because users depend on all four. Breaking changes need a discussion in an issue first.

## Reporting problems instead

- **Bugs:** open an issue with the version, the steps to reproduce, what you expected and what happened, plus log output.
- **Security issues:** follow `SECURITY.md` and do not open a public issue.
- **Ideas:** open an issue that explains the problem before proposing a solution.
