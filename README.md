# Chamada Praças

SaaS multiempresa para chamada de senhas por praças de preparação em restaurantes.

## Requisitos

- Go 1.22+
- Docker e Docker Compose
- PostgreSQL (via Docker)

## Configuração

### 1. Variáveis de ambiente

Copie o arquivo de exemplo e ajuste se necessário:

```bash
cp .env.example .env
```

O arquivo `.env.example` contém:

```env
# Database
DATABASE_URL=postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable

# API
API_PORT=8080
API_HOST=0.0.0.0

# Environment
ENV=development
```

**Importante**: O PostgreSQL expõe a porta **5434** no host (dentro do container usa a porta padrão 5432).

### 2. Subir o banco de dados

```bash
make up
```

Isso iniciará o container PostgreSQL na porta 5434.

### 3. Rodar migrations

```bash
make migrate-up
```

### 4. Rodar a API

```bash
make run
```

A API estará disponível em `http://localhost:8080`.

## Endpoints

- `GET /health` - Health check retorna `{ "status": "ok" }`

## Comandos Makefile

| Comando | Descrição |
|---------|-----------|
| `make up` | Sobe o container PostgreSQL |
| `make down` | Para o container PostgreSQL |
| `make run` | Roda a API localmente |
| `make migrate-up` | Executa migrations (up) |
| `make migrate-down` | Reverte última migration |
| `make test` | Roda testes com race detector |
| `make build` | Compila o binário em `bin/api` |
| `make vet` | Executa `go vet` |
| `make fmt` | Executa `gofmt` |
| `make install-tools` | Instala goose e sqlc |
| `make sqlc-generate` | Gera código sqlc |

## Estrutura do Projeto

```
chamada-pracas/
├── cmd/
│   └── api/
│       └── main.go          # Entry point da aplicação
├── internal/
│   ├── config/
│   │   └── config.go        # Configuração via variáveis de ambiente
│   ├── db/
│   │   └── db.go            # Pool de conexões PostgreSQL
│   ├── handler/
│   │   └── health.go        # Handlers HTTP
│   └── middleware/
│       ├── logging.go       # Middleware de logging
│       └── recovery.go      # Middleware de recovery de panic
├── migrations/
│   ├── 000001_create_uuid_extension.up.sql
│   └── 000001_create_uuid_extension.down.sql
├── queries/                 # Queries SQL para sqlc (futuro)
├── docker-compose.yml
├── .env.example
├── Makefile
├── go.mod
└── go.sum
```

## Desenvolvimento

### Instalar ferramentas

```bash
make install-tools
```

### Formatação e verificação

```bash
make fmt
make vet
make test
```

### Build

```bash
make build
```

O binário será gerado em `bin/api`.

## Tecnologias

- **Go** 1.22+
- **Chi** - Router HTTP
- **pgx/v5** - Driver PostgreSQL
- **goose** - Migrations
- **sqlc** - Type-safe SQL (futuro)
- **zerolog** - Logging estruturado
- **godotenv** - Carregamento de .env