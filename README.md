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

# Fuso da data de referência dos tickets (numeração diária)
APP_TIMEZONE=America/Sao_Paulo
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

### 5. Preparar dados locais para testar no navegador

Use somente um banco local de desenvolvimento. Depois das migrations, crie a empresa, loja e praças de demonstração com uma senha local escolhida por você:

```bash
DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='SENHA_LOCAL_SEGURA_AQUI' go run ./cmd/seed
```

O seed exige `ENV=development`, opt-in explícito e um host de banco local. Ele cria as praças **Bebidas** e **Cozinha**, e redefine a senha da conta demonstrativa `admin@demo.chamada-pracas.local`. Ele não cria chamadas: na tela operacional da praça, digite a senha da comanda pronta para chamá-la no painel. Não aponte esse comando para um banco em uso.

Para usar o painel em uma tela dedicada, atualize as migrations e, no Next.js, abra **Usuários** para criar um acesso somente de visualização vinculado à loja. Ao entrar com essa conta, o painel da loja abre automaticamente; os endpoints do snapshot e do stream SSE verificam sessão e escopo de loja.

### 6. Rodar a interface Next.js

Em outro terminal:

```bash
cd web
npm ci
npm run dev
```

Abra `http://localhost:3000` e entre com `admin@demo.chamada-pracas.local` e a senha definida no comando de seed. A interface Next.js usa `http://localhost:8080` como API por padrão; configure `BACKEND_URL` apenas se a API local estiver em outro endereço.

### 7. Stack completa de desenvolvimento (Docker, hot reload)

Para subir API + Web + Postgres + Redis + nginx com hot reload:

```bash
docker compose -f docker-compose.dev.yml up -d --build
```

Depois aplique as migrations e o seed (o Postgres do stack expõe a porta 5434):

```bash
goose -dir migrations postgres "postgres://postgres:postgres@localhost:5434/chamada_pracas?sslmode=disable" up
DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='SENHA_LOCAL_SEGURA_AQUI' ENV=development go run ./cmd/seed
```

Acesse `https://localhost:8443` (certificado self-signed). O login é feito por Server Action e grava o cookie httpOnly `auth_token`; o token não fica mais no `localStorage`.

> `APP_TIMEZONE` (default `America/Sao_Paulo`) define o fuso da data de referência dos tickets. Sem ele, a numeração diária reiniciava às 21:00 no horário de Brasília.

### 8. Stack local de validação de produção

`docker-compose.local.yml` sobe as **imagens de produção** com `ENV=production` (portas 8080/8443/3000/5434). Ele existe para validar o build final, a validação estrita de configuração e os security headers antes do deploy — não é o ambiente de desenvolvimento:

```bash
docker compose -f docker-compose.local.yml up -d --build
```

Para desenvolvimento com hot reload, use `docker-compose.dev.yml` (seção 7).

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
