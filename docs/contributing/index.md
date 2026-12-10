---
title: Contributing
description: Contribute to MCP Notify
icon: material/heart
---

# Contributing

Thank you for your interest in contributing to MCP Notify! 

## Ways to Contribute

<div class="grid cards" markdown>

-   :material-bug:{ .lg .middle } **Report Bugs**

    ---

    Found a bug? Open an issue with reproduction steps.

    [:octicons-issue-opened-24: Report Bug](https://github.com/nirholas/mcp-notify/issues/new?template=bug_report.md)

-   :material-lightbulb:{ .lg .middle } **Request Features**

    ---

    Have an idea? We'd love to hear it.

    [:octicons-issue-opened-24: Request Feature](https://github.com/nirholas/mcp-notify/issues/new?template=feature_request.md)

-   :material-code-tags:{ .lg .middle } **Submit Code**

    ---

    Fix bugs or add features via pull requests.

    [:octicons-git-pull-request-24: Development Guide](development.md)

-   :material-file-document:{ .lg .middle } **Improve Docs**

    ---

    Help us improve documentation.

    [:octicons-pencil-24: Edit on GitHub](https://github.com/nirholas/mcp-notify/tree/main/docs)

</div>

## Quick Start

```bash
# Fork and clone
git clone https://github.com/YOUR-USERNAME/mcp-notify.git
cd mcp-notify

# Download dependencies
make deps

# Run tests
make test

# Start PostgreSQL and Redis, then the daemon
make dev-services
cp config.example.yaml config.yaml
make dev
```

## Guides

- [Development Setup](development.md)
- [Code Style](code-style.md)
- [Testing](testing.md)
- [Pull Requests](pull-requests.md)

## Code of Conduct

We are committed to providing a welcoming and inclusive experience. Please read our [Code of Conduct](https://github.com/nirholas/mcp-notify/blob/main/CODE_OF_CONDUCT.md).

## License

See the [LICENSE](https://github.com/nirholas/mcp-notify/blob/main/LICENSE) file in the repository for the terms that apply to the code and to contributions.
