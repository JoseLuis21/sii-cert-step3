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
	defaultStage3Queue     = "certificacion-stage3"
	defaultSIIInsecureProd = false
	defaultS3Region        = "us-east-1"
)

type Config struct {
	RabbitMQURI string
	Queue       string

	MongoURI      string
	MongoDatabase string

	S3AccessKeyID     string
	S3SecretAccessKey string
	S3Region          string
	S3Endpoint        string
	S3PublicEndpoint  string
	S3BucketName      string
	S3UsePathStyle    bool
	S3PublicRead      bool

	MaxProcessAttempts int
	DLQQueueName       string
	DTEStatusQueueName string

	SIIInsecureTLS    bool
	SIIInsecureTLSSet bool
}

func Load() (Config, error) {
	cfg := Config{
		RabbitMQURI:   strings.TrimSpace(os.Getenv("RABBITMQ")),
		Queue:         strings.TrimSpace(os.Getenv("RABBITMQ_QUEUE")),
		MongoURI:      strings.TrimSpace(os.Getenv("MONGO_DB_URI")),
		MongoDatabase: strings.TrimSpace(os.Getenv("MONGO_DB_DATABASE")),

		S3AccessKeyID:     envWithFallback("S3_ACCESS_KEY_ID", "R2_ACCESS_KEY_ID"),
		S3SecretAccessKey: envWithFallback("S3_SECRET_ACCESS_KEY", "R2_SECRET_ACCESS_KEY"),
		S3Region:          envWithDefault("S3_REGION", defaultS3Region),
		S3Endpoint:        envWithFallback("S3_ENDPOINT", "R2_ENDPOINT"),
		S3PublicEndpoint:  strings.TrimRight(envWithFallback("S3_ENDPOINT_PUBLIC", "R2_ENDPOINT_PUBLIC"), "/"),

		DLQQueueName:       envWithDefault("INVOICES_DLQ_QUEUE", defaultDLQQueue),
		DTEStatusQueueName: envWithDefault("DTE_STATUS_QUEUE", defaultStatusQueue),
	}

	cfg.S3BucketName = envWithFallback("S3_BUCKET", "R2_BUCKET", "R2_BUCKET_NAME")

	if cfg.MongoDatabase == "" {
		cfg.MongoDatabase = defaultMongoDatabase
	}

	if cfg.Queue == "" {
		cfg.Queue = defaultStage3Queue
	}

	s3PathStyleRaw := strings.TrimSpace(os.Getenv("S3_USE_PATH_STYLE"))
	if s3PathStyleRaw == "" {
		cfg.S3UsePathStyle = cfg.S3Endpoint != ""
	} else {
		parsed, err := strconv.ParseBool(s3PathStyleRaw)
		if err != nil {
			return Config{}, fmt.Errorf("S3_USE_PATH_STYLE must be a boolean")
		}
		cfg.S3UsePathStyle = parsed
	}

	s3PublicReadRaw := strings.TrimSpace(os.Getenv("S3_PUBLIC_READ"))
	if s3PublicReadRaw != "" {
		parsed, err := strconv.ParseBool(s3PublicReadRaw)
		if err != nil {
			return Config{}, fmt.Errorf("S3_PUBLIC_READ must be a boolean")
		}
		cfg.S3PublicRead = parsed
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
	trimmedKey := strings.TrimPrefix(strings.TrimSpace(key), "/")
	if trimmedKey == "" {
		return ""
	}

	if c.S3PublicEndpoint != "" {
		return fmt.Sprintf("%s/%s", c.S3PublicEndpoint, trimmedKey)
	}

	if c.S3Endpoint == "" {
		if c.S3BucketName == "" || c.S3Region == "" {
			return ""
		}
		if c.S3Region == "us-east-1" {
			return fmt.Sprintf("https://%s.s3.amazonaws.com/%s", c.S3BucketName, trimmedKey)
		}
		return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", c.S3BucketName, c.S3Region, trimmedKey)
	}

	endpoint := strings.TrimRight(c.S3Endpoint, "/")
	if !strings.Contains(endpoint, "://") {
		endpoint = "https://" + endpoint
	}

	if c.S3UsePathStyle {
		return fmt.Sprintf("%s/%s/%s", endpoint, c.S3BucketName, trimmedKey)
	}
	return fmt.Sprintf("%s/%s", endpoint, trimmedKey)
}

func (c Config) validateRequired() error {
	missing := make([]string, 0, 8)

	if c.RabbitMQURI == "" {
		missing = append(missing, "RABBITMQ")
	}
	if c.MongoURI == "" {
		missing = append(missing, "MONGO_DB_URI")
	}
	if c.S3AccessKeyID == "" {
		missing = append(missing, "S3_ACCESS_KEY_ID (or R2_ACCESS_KEY_ID)")
	}
	if c.S3SecretAccessKey == "" {
		missing = append(missing, "S3_SECRET_ACCESS_KEY (or R2_SECRET_ACCESS_KEY)")
	}
	if c.S3Region == "" {
		missing = append(missing, "S3_REGION")
	}
	if c.S3BucketName == "" {
		missing = append(missing, "S3_BUCKET (or R2_BUCKET or R2_BUCKET_NAME)")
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

func envWithFallback(keys ...string) string {
	for _, key := range keys {
		val := strings.TrimSpace(os.Getenv(key))
		if val != "" {
			return val
		}
	}
	return ""
}
