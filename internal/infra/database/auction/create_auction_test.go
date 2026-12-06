package auction

import (
	"context"
	"fullcycle-auction_go/internal/entity/auction_entity"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// connectTestDB abre uma conexão com o MongoDB de teste.
// A URL vem de MONGODB_URL (utilize a do docker-compose) ou usa localhost.
func connectTestDB(t *testing.T) *mongo.Database {
	t.Helper()

	mongoURL := os.Getenv("MONGODB_URL")
	if mongoURL == "" {
		mongoURL = "mongodb://admin:admin@localhost:27017/auctions?authSource=admin"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURL))
	if err != nil {
		t.Skipf("MongoDB indisponível (%v). Suba com `docker compose up -d mongodb` para rodar o teste.", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		t.Skipf("Não foi possível conectar ao MongoDB (%v). Suba com `docker compose up -d mongodb`.", err)
	}

	return client.Database("auctions_test")
}

// TestCreateAuction_AutoClose verifica o cenário do desafio:
//  1. Cria um leilão (status aberto/Active);
//  2. Aguarda o tempo configurado em AUCTION_INTERVAL;
//  3. Confere que o status mudou para Completed (fechado) automaticamente.
func TestCreateAuction_AutoClose(t *testing.T) {
	// Duração curta para o teste não demorar. A goroutine lê AUCTION_INTERVAL.
	os.Setenv("AUCTION_INTERVAL", "2s")
	defer os.Unsetenv("AUCTION_INTERVAL")

	db := connectTestDB(t)
	repo := NewAuctionRepository(db)

	ctx := context.Background()

	auction, internalErr := auction_entity.CreateAuction(
		"Produto Teste", "Categoria Teste", "Descrição de teste", auction_entity.New)
	if internalErr != nil {
		t.Fatalf("erro ao criar entidade do leilão: %v", internalErr)
	}

	// Limpa o documento ao final para não deixar resíduos.
	defer repo.Collection.DeleteOne(ctx, map[string]interface{}{"_id": auction.Id})

	// Passo 1: cria o leilão e confirma que nasce aberto.
	if internalErr := repo.CreateAuction(ctx, auction); internalErr != nil {
		t.Fatalf("erro ao criar leilão: %v", internalErr)
	}

	stored, internalErr := repo.FindAuctionById(ctx, auction.Id)
	if internalErr != nil {
		t.Fatalf("erro ao buscar leilão recém-criado: %v", internalErr)
	}
	if stored.Status != auction_entity.Active {
		t.Fatalf("leilão deveria nascer aberto (Active), veio %v", stored.Status)
	}

	// Passo 2: aguarda o tempo de duração + margem para a goroutine agir.
	time.Sleep(3 * time.Second)

	// Passo 3: verifica o fechamento automático.
	closed, internalErr := repo.FindAuctionById(ctx, auction.Id)
	if internalErr != nil {
		t.Fatalf("erro ao buscar leilão após o tempo: %v", internalErr)
	}
	if closed.Status != auction_entity.Completed {
		t.Fatalf("leilão deveria ter sido fechado (Completed) automaticamente, veio %v", closed.Status)
	}
}

// TestGetAuctionInterval garante a leitura/parse da variável de ambiente.
func TestGetAuctionInterval(t *testing.T) {
	os.Setenv("AUCTION_INTERVAL", "45m")
	defer os.Unsetenv("AUCTION_INTERVAL")

	if got := GetAuctionInterval(); got != 45*time.Minute {
		t.Fatalf("esperado 45m, veio %v", got)
	}

	// Valor inválido deve cair no padrão de 1h.
	os.Setenv("AUCTION_INTERVAL", "invalido")
	if got := GetAuctionInterval(); got != time.Hour {
		t.Fatalf("esperado 1h (padrão) para valor inválido, veio %v", got)
	}
}

// TestCreateAuction_DoesNotBlock confirma que CreateAuction retorna rápido,
// ou seja, o fechamento em background não bloqueia a thread principal.
func TestCreateAuction_DoesNotBlock(t *testing.T) {
	os.Setenv("AUCTION_INTERVAL", "1h") // longo de propósito
	defer os.Unsetenv("AUCTION_INTERVAL")

	db := connectTestDB(t)
	repo := NewAuctionRepository(db)
	ctx := context.Background()

	auction, _ := auction_entity.CreateAuction(
		uuid.NewString(), "Categoria Teste", "Descrição de teste", auction_entity.New)
	defer repo.Collection.DeleteOne(ctx, map[string]interface{}{"_id": auction.Id})

	start := time.Now()
	if internalErr := repo.CreateAuction(ctx, auction); internalErr != nil {
		t.Fatalf("erro ao criar leilão: %v", internalErr)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("CreateAuction bloqueou por %v; deveria retornar imediatamente", elapsed)
	}
}