# Scripts

Utility scripts for development and operations.

## Available Scripts

### Development

```bash
# Run locally with hot reload
make dev

# Run tests
make test

# Run linter
make lint
```

### Database

```bash
# The daemon applies the goose files in internal/db/migrations on startup.
# To apply, inspect or roll them back yourself (DATABASE_URL must be set):
make migrate
make migrate-status
make migrate-down

# Create a new migration file
make migrate-create name=add_new_table
```

### Build

```bash
# Build all binaries
make build

# Build Docker image
make docker-build

# Build for all platforms
make build-all
```

See the [Makefile](../Makefile) for all available commands.
