package auction

import (
	"context"
	"fullcycle-auction_go/configuration/logger"
	"fullcycle-auction_go/internal/entity/auction_entity"
	"fullcycle-auction_go/internal/internal_error"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type AuctionEntityMongo struct {
	Id          string                          `bson:"_id"`
	ProductName string                          `bson:"product_name"`
	Category    string                          `bson:"category"`
	Description string                          `bson:"description"`
	Condition   auction_entity.ProductCondition `bson:"condition"`
	Status      auction_entity.AuctionStatus    `bson:"status"`
	Timestamp   int64                           `bson:"timestamp"`
}
type AuctionRepository struct {
	Collection *mongo.Collection
}

func NewAuctionRepository(database *mongo.Database) *AuctionRepository {
	return &AuctionRepository{
		Collection: database.Collection("auctions"),
	}
}

func (ar *AuctionRepository) CreateAuction(
	ctx context.Context,
	auctionEntity *auction_entity.Auction) *internal_error.InternalError {
	auctionEntityMongo := &AuctionEntityMongo{
		Id:          auctionEntity.Id,
		ProductName: auctionEntity.ProductName,
		Category:    auctionEntity.Category,
		Description: auctionEntity.Description,
		Condition:   auctionEntity.Condition,
		Status:      auctionEntity.Status,
		Timestamp:   auctionEntity.Timestamp.Unix(),
	}
	_, err := ar.Collection.InsertOne(ctx, auctionEntityMongo)
	if err != nil {
		logger.Error("Error trying to insert auction", err)
		return internal_error.NewInternalServerError("Error trying to insert auction")
	}

	// Inicia o fechamento automático em background sem bloquear a thread principal.
	// Usamos context.Background() (e não o ctx da requisição) porque o ctx do
	// handler HTTP é cancelado assim que a requisição termina, o que faria o
	// UpdateOne abaixo falhar com "context canceled" e o leilão nunca fecharia.
	go ar.scheduleAuctionClose(auctionEntity.Id, GetAuctionInterval())

	return nil
}

// scheduleAuctionClose aguarda a duração do leilão e altera o status para
// Completed (fechado) no banco de dados.
func (ar *AuctionRepository) scheduleAuctionClose(auctionId string, interval time.Duration) {
	timer := time.NewTimer(interval)
	defer timer.Stop()

	<-timer.C

	// Contexto independente com timeout para garantir que o update conclua
	// mesmo após o fim da requisição que criou o leilão.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	update := bson.M{"$set": bson.M{"status": auction_entity.Completed}}
	filter := bson.M{"_id": auctionId}
	if _, err := ar.Collection.UpdateOne(ctx, filter, update); err != nil {
		logger.Error("Error trying to update auction", err)
	}
}

func GetAuctionInterval() time.Duration {
	auctionInterval := os.Getenv("AUCTION_INTERVAL")

	if auctionInterval == "" {
		return 1 * time.Hour
	}
	duration, err := time.ParseDuration(auctionInterval)
	if err != nil {
		return 1 * time.Hour
	}
	return duration
}
