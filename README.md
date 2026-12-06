# go-expert-lab-leilao-fechamento-automatico

Laboratório 3 da Pós Go Expert — Concorrência. Sistema de leilões em Go com
**fechamento automático** baseado em Goroutines: ao criar um leilão, uma rotina
em background agenda o encerramento e altera o status para `Completed` (fechado)
no MongoDB quando o tempo pré-definido expira, sem intervenção manual.

## O que foi implementado

- **Agendamento do fechamento** em `internal/infra/database/auction/create_auction.go`:
  - Ao inserir o leilão, `CreateAuction` dispara uma **goroutine** (`scheduleAuctionClose`)
    que não bloqueia a thread principal.
  - A goroutine aguarda a duração configurada e faz o `UpdateOne` alterando o
    status para `Completed`.
  - O update usa `context.Background()` (não o `ctx` da requisição HTTP), pois o
    contexto do handler é cancelado ao fim da request — o que impediria o fechamento.
- **Duração configurável** por variável de ambiente (`AUCTION_INTERVAL`), lida em
  `GetAuctionInterval()`.
- **Teste automatizado** em `create_auction_test.go` que comprova o ciclo:
  cria (aberto) → aguarda → verifica fechado.

> Observação: o status de "fechado" no código é `auction_entity.Completed`, que é
> exatamente o status verificado pela rotina de criação de lances para impedir
> lances em leilões encerrados.

## Variáveis de ambiente

Defina em `cmd/auction/.env` (carregado automaticamente) ou exporte no ambiente:

| Variável               | Descrição                                   | Padrão / Exemplo        |
| ---------------------- | ------------------------------------------- | ----------------------- |
| `AUCTION_INTERVAL`     | Duração do leilão até o fechamento automático (formato Go `time.ParseDuration`) | `30m` (padrão do projeto), `2s`, `1h` |
| `MONGODB_URL`          | Conexão com o MongoDB                       | `mongodb://admin:admin@mongodb:27017/auctions?authSource=admin` |
| `MONGODB_DB`           | Nome do banco de dados                      | `auctions`              |
| `BATCH_INSERT_INTERVAL`| Intervalo de lote de lances                 | `20s`                   |
| `MAX_BATCH_SIZE`       | Tamanho do lote de lances                   | `4`                     |

Formato de `AUCTION_INTERVAL`: sufixos `s` (segundos), `m` (minutos), `h` (horas),
ex.: `500ms`, `30s`, `30m`, `1h`. Valor vazio ou inválido cai no padrão de `1h`.

## Rodando com Docker / Docker Compose (recomendado)

```bash
# Sobe a API (porta 8080) e o MongoDB
docker compose up --build

# Para derrubar tudo
docker compose down
```

A API sobe em `http://localhost:8080` e o Mongo em `localhost:27017`.

### Exemplo de uso

```bash
# 1. Criar um leilão (AUCTION_INTERVAL=30m no .env padrão)
curl -X POST http://localhost:8080/auction \
  -H "Content-Type: application/json" \
  -d '{"product_name":"Produto X","category":"Categoria Y","description":"Descrição válida","condition":1}'

# 2. Consultar o leilão (status 0 = Active/aberto, 1 = Completed/fechado)
curl http://localhost:8080/auction/<auction_id>
```

Para testar o fechamento rápido, altere `AUCTION_INTERVAL` no `.env` para algo
curto (ex.: `10s`) e recrie o container.

## Rodando localmente (sem Docker)

Pré-requisitos: Go 1.20+ e um MongoDB acessível.

```bash
# 1. Ajuste MONGODB_URL no cmd/auction/.env para apontar para seu Mongo local
# 2. Rode a aplicação
go run cmd/auction/main.go
```

## Testes

O teste de fechamento é de **integração** e precisa de um MongoDB rodando.
Suba apenas o banco e execute:

```bash
docker compose up -d mongodb

# Windows (PowerShell)
$env:MONGODB_URL="mongodb://admin:admin@localhost:27017/auctions?authSource=admin"; go test ./internal/infra/database/auction/ -v

# Linux/macOS
MONGODB_URL="mongodb://admin:admin@localhost:27017/auctions?authSource=admin" go test ./internal/infra/database/auction/ -v
```

Caso o MongoDB não esteja disponível, os testes de integração fazem *skip*
automaticamente (os testes de configuração continuam rodando).

Cenário validado por `TestCreateAuction_AutoClose`:

| Passo | Ação | Resultado esperado |
| ----- | ---- | ------------------ |
| 1 | Criar leilão | Status aberto (`Active`) |
| 2 | Aguardar `AUCTION_INTERVAL` | — |
| 3 | Verificar status | `Completed` (fechado) automaticamente |

## Estrutura relevante

```
internal/infra/database/auction/
├── create_auction.go       # criação + goroutine de fechamento automático
├── create_auction_test.go  # testes (fechamento, config, não-bloqueio)
└── find_auction.go
cmd/auction/
├── main.go
└── .env
Dockerfile
docker-compose.yml
```