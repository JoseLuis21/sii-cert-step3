package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	defaultMongoDatabase   = "fulldte"
	defaultMaxAttempts     = 3
	defaultDLQQueue        = "invoices_dlq"
	defaultStatusQueue     = "dte_status"
	defaultRabbitMQQueue   = "invoices"
	defaultStage3Queue     = "certificacion-stage3"
	defaultSIIInsecureProd = false
)

type Config struct {
	RabbitMQURI   string
	RabbitMQQueue string
	Stage3Queue   string

	MongoURI      string
	MongoDatabase string

	R2AccessKeyID     string
	R2SecretAccessKey string
	R2Endpoint        string
	R2PublicEndpoint  string
	R2BucketName      string

	MaxProcessAttempts int
	DLQQueueName       string
	DTEStatusQueueName string

	SIIInsecureTLS    bool
	SIIInsecureTLSSet bool
}

func Load() (Config, error) {
	cfg := Config{
		RabbitMQURI:   strings.TrimSpace(os.Getenv("RABBITMQ")),
		RabbitMQQueue: strings.TrimSpace(os.Getenv("RABBITMQ_QUEUE")),
		Stage3Queue:   strings.TrimSpace(os.Getenv("STAGE3_RABBITMQ_QUEUE")),
		MongoURI:      strings.TrimSpace(os.Getenv("MONGO_DB_URI")),
		MongoDatabase: strings.TrimSpace(os.Getenv("MONGO_DB_DATABASE")),

		R2AccessKeyID:     strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID")),
		R2SecretAccessKey: strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY")),
		R2Endpoint:        strings.TrimSpace(os.Getenv("R2_ENDPOINT")),
		R2PublicEndpoint:  strings.TrimRight(strings.TrimSpace(os.Getenv("R2_ENDPOINT_PUBLIC")), "/"),

		DLQQueueName:       envWithDefault("INVOICES_DLQ_QUEUE", defaultDLQQueue),
		DTEStatusQueueName: envWithDefault("DTE_STATUS_QUEUE", defaultStatusQueue),
	}

	cfg.R2BucketName = strings.TrimSpace(os.Getenv("R2_BUCKET"))
	if cfg.R2BucketName == "" {
		cfg.R2BucketName = strings.TrimSpace(os.Getenv("R2_BUCKET_NAME"))
	}

	if cfg.MongoDatabase == "" {
		cfg.MongoDatabase = defaultMongoDatabase
	}

	if cfg.RabbitMQQueue == "" {
		cfg.RabbitMQQueue = defaultRabbitMQQueue
	}
	if cfg.Stage3Queue == "" {
		cfg.Stage3Queue = defaultStage3Queue
	}

	maxAttemptsRaw := strings.TrimSpace(os.Getenv("MAX_PROCESS_ATTEMPTS"))
	if maxAttemptsRaw == "" {
		cfg.MaxProcessAttempts = defaultMaxAttempts
	} else {
		maxAttempts, err := strconv.Atoi(maxAttemptsRaw)
		if err != nil || maxAttempts <= 0 {
			return Config{}, fmt.Errorf("MAX_PROCESS_ATTEMPTS must be a positive integer")
		}
		cfg.MaxProcessAttempts = maxAttempts
	}

	siiInsecureRaw := strings.TrimSpace(os.Getenv("SII_INSECURE_TLS"))
	if siiInsecureRaw == "" {
		cfg.SIIInsecureTLS = defaultSIIInsecureProd
		cfg.SIIInsecureTLSSet = false
	} else {
		parsed, err := strconv.ParseBool(siiInsecureRaw)
		if err != nil {
			return Config{}, fmt.Errorf("SII_INSECURE_TLS must be a boolean")
		}
		cfg.SIIInsecureTLS = parsed
		cfg.SIIInsecureTLSSet = true
	}

	if err := cfg.validateRequired(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) ShouldUseInsecureTLS(siiEnv string) bool {
	if c.SIIInsecureTLSSet {
		return c.SIIInsecureTLS
	}
	return !strings.EqualFold(strings.TrimSpace(siiEnv), "production")
}

func (c Config) PublicXMLURL(key string) string {
	if c.R2PublicEndpoint == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s", c.R2PublicEndpoint, strings.TrimPrefix(key, "/"))
}

func (c Config) validateRequired() error {
	missing := make([]string, 0, 8)

	if c.RabbitMQURI == "" {
		missing = append(missing, "RABBITMQ")
	}
	if c.MongoURI == "" {
		missing = append(missing, "MONGO_DB_URI")
	}
	if c.R2AccessKeyID == "" {
		missing = append(missing, "R2_ACCESS_KEY_ID")
	}
	if c.R2SecretAccessKey == "" {
		missing = append(missing, "R2_SECRET_ACCESS_KEY")
	}
	if c.R2Endpoint == "" {
		missing = append(missing, "R2_ENDPOINT")
	}
	if c.R2BucketName == "" {
		missing = append(missing, "R2_BUCKET (or R2_BUCKET_NAME)")
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return nil
}

func envWithDefault(key, def string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return def
	}
	return val
}
