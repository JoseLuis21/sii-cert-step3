package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JoseLuis21/sii-cert-step3/internal/config"
	"github.com/JoseLuis21/sii-cert-step3/internal/container"
	repository_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/repository"
	services_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/services"
	services_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/services"
	services_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/services"
	"github.com/JoseLuis21/sii-cert-step3/internal/driving/handler"
	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/mongodb"
	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/rabbitmq"
	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/s3storage"

	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		slog.Error("stage3 application failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	if _, err := os.Stat(".env"); err == nil {
		_ = godotenv.Load()
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rabbitmqClient, err := rabbitmq.NewRabbitMQClient(ctx, &rabbitmq.RabbitMQClientParams{
		URI:               cfg.RabbitMQURI,
		ReconnectDelay:    5 * time.Second,
		MaxReconnectTries: 5,
	})
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := rabbitmqClient.Close(); closeErr != nil {
			slog.Warn("close rabbitmq", "err", closeErr)
		}
	}()

	mongoClient, err := mongodb.NewMongoDBClient(ctx, &mongodb.MongoDBClientParams{
		URI:          cfg.MongoURI,
		DatabaseName: cfg.MongoDatabase,
		MaxPoolSize:  100,
		Timeout:      10 * time.Second,
	})
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if closeErr := mongoClient.Close(closeCtx); closeErr != nil {
			slog.Warn("close mongodb", "err", closeErr)
		}
	}()

	s3Client, err := s3storage.NewS3Client(ctx, &s3storage.S3ClientParams{
		AccessKeyID:     cfg.S3AccessKeyID,
		SecretAccessKey: cfg.S3SecretAccessKey,
		Region:          cfg.S3Region,
		Endpoint:        cfg.S3Endpoint,
		Bucket:          cfg.S3BucketName,
		UsePathStyle:    cfg.S3UsePathStyle,
		PublicRead:      cfg.S3PublicRead,
	})
	if err != nil {
		return err
	}

	certificationRepository := repository_certification.NewCertificationRepository(mongoClient)
	certificationService := services_certification.NewCertificationService(certificationRepository)
	setTxtParseService := services_set_txt_parse.NewSetTxtParseService()
	siiService := services_sii.NewSiiService()

	appContainer := container.NewContainer(mongoClient, rabbitmqClient, s3Client, certificationService, setTxtParseService, siiService, cfg)
	h := handler.NewStage3Handler(appContainer)

	err = h.Run(ctx)
	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}

	slog.Info("stage3 service stopped")
	return nil
}
