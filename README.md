# CRS Backend

## Getting Started

setup env for prod and dev

dev

```bash
.env
```

prod

```bash
.env.prod
```

### JWT configuration

The REST server requires `JWT_SECRET` and `JWT_AUDIENCE` before it starts.
Set `JWT_SECRET` to a cryptographically random value of at least 32 bytes (for
example, generate 32 random bytes with `openssl rand -hex 32`). Keep the value
in the local `.env` or production `.env.prod` file and outside version control.
Do not use the example file's empty `JWT_SECRET` value.

Set `JWT_AUDIENCE` to the identifier for the service that accepts these tokens.
Services sharing token validation must agree on this value. `JWT_AUDIENCE` is
validated for both access tokens and password reset tokens.

Changing `JWT_SECRET` invalidates existing access and password reset tokens, so
users will need to log in again and request a new reset link if needed. JWT
configuration validation applies when the REST server starts; CLI commands such
as `--migrate` and `--seeder` do not start the REST server.

### Run program

```bash
go run main.go
```

### Run migrate

```bash
go run main.go --migrate
```

### Run seeder

```bash
go run main.go --seeder
```

### Run Air (auto loading for development)

```bash
go run main.go --watch
```

### Deploy Using Docker

You can run it using the Makefile. For instructions, refer to the 'run' guide.

#### Deploy

initialize dev deployment

```bash
make init-[prod/dev]
```

#### Redeploy

```bash
make rebuild-[prod/dev]
```

### Additional

You can run it using the Makefile. For instructions, refer to the 'run' guide.

```bash
make help
```
