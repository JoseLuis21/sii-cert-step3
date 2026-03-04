package mongodb

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type MongoDBClient struct {
	Client   *mongo.Client
	Database *mongo.Database
}

type MongoDBClientParams struct {
	URI          string
	DatabaseName string
	MaxPoolSize  uint64        // opcional, default 100 si = 0
	Timeout      time.Duration // opcional, default 10s si = 0
}

func NewMongoDBClient(ctx context.Context, p *MongoDBClientParams) (*MongoDBClient, error) {
	if p.Timeout == 0 {
		p.Timeout = 10 * time.Second
	}

	if p.MaxPoolSize == 0 {
		p.MaxPoolSize = 100
	}

	// Configuración del cliente
	clientOptions := options.Client().
		ApplyURI(p.URI).
		SetMaxPoolSize(p.MaxPoolSize).
		SetServerSelectionTimeout(p.Timeout).
		SetRegistry(BuildUTF8SafeRegistry())

	// Crear cliente
	client, err := mongo.Connect(ctx, clientOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MongoDB: %w", err)
	}

	// Ping para verificar la conexión
	pingCtx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()

	if err := client.Ping(pingCtx, nil); err != nil {
		client.Disconnect(ctx)
		return nil, fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	// Obtener la base de datos
	database := client.Database(p.DatabaseName)

	return &MongoDBClient{
		Client:   client,
		Database: database,
	}, nil
}

// Close cierra la conexión a MongoDB
func (m *MongoDBClient) Close(ctx context.Context) error {
	if m.Client != nil {
		return m.Client.Disconnect(ctx)
	}
	return nil
}
