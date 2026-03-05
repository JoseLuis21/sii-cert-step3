package config

import "testing"

func TestLoadUsesS3Config(t *testing.T) {
	t.Setenv("RABBITMQ", "amqp://guest:guest@localhost:5672/")
	t.Setenv("MONGO_DB_URI", "mongodb://localhost:27017")
	t.Setenv("S3_ACCESS_KEY_ID", "s3-key")
	t.Setenv("S3_SECRET_ACCESS_KEY", "s3-secret")
	t.Setenv("S3_REGION", "sa-east-1")
	t.Setenv("S3_ENDPOINT", "https://s3.example.com")
	t.Setenv("S3_ENDPOINT_PUBLIC", "https://cdn.example.com/")
	t.Setenv("S3_BUCKET", "s3-bucket")
	t.Setenv("S3_USE_PATH_STYLE", "false")
	t.Setenv("S3_PUBLIC_READ", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.S3AccessKeyID != "s3-key" {
		t.Fatalf("S3AccessKeyID = %q; want s3-key", cfg.S3AccessKeyID)
	}
	if cfg.S3SecretAccessKey != "s3-secret" {
		t.Fatalf("S3SecretAccessKey = %q; want s3-secret", cfg.S3SecretAccessKey)
	}
	if cfg.S3Region != "sa-east-1" {
		t.Fatalf("S3Region = %q; want sa-east-1", cfg.S3Region)
	}
	if cfg.S3Endpoint != "https://s3.example.com" {
		t.Fatalf("S3Endpoint = %q; want https://s3.example.com", cfg.S3Endpoint)
	}
	if cfg.S3PublicEndpoint != "https://cdn.example.com" {
		t.Fatalf("S3PublicEndpoint = %q; want https://cdn.example.com", cfg.S3PublicEndpoint)
	}
	if cfg.S3BucketName != "s3-bucket" {
		t.Fatalf("S3BucketName = %q; want s3-bucket", cfg.S3BucketName)
	}
	if cfg.S3UsePathStyle {
		t.Fatal("S3UsePathStyle = true; want false")
	}
	if !cfg.S3PublicRead {
		t.Fatal("S3PublicRead = false; want true")
	}
}

func TestLoadUsesR2Fallbacks(t *testing.T) {
	t.Setenv("RABBITMQ", "amqp://guest:guest@localhost:5672/")
	t.Setenv("MONGO_DB_URI", "mongodb://localhost:27017")
	t.Setenv("R2_ACCESS_KEY_ID", "r2-key")
	t.Setenv("R2_SECRET_ACCESS_KEY", "r2-secret")
	t.Setenv("R2_ENDPOINT", "https://example.r2.cloudflarestorage.com")
	t.Setenv("R2_ENDPOINT_PUBLIC", "https://pub-abc.r2.dev")
	t.Setenv("R2_BUCKET", "")
	t.Setenv("R2_BUCKET_NAME", "legacy-bucket")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.S3AccessKeyID != "r2-key" {
		t.Fatalf("S3AccessKeyID = %q; want r2-key", cfg.S3AccessKeyID)
	}
	if cfg.S3SecretAccessKey != "r2-secret" {
		t.Fatalf("S3SecretAccessKey = %q; want r2-secret", cfg.S3SecretAccessKey)
	}
	if cfg.S3Endpoint != "https://example.r2.cloudflarestorage.com" {
		t.Fatalf("S3Endpoint = %q; want https://example.r2.cloudflarestorage.com", cfg.S3Endpoint)
	}
	if cfg.S3PublicEndpoint != "https://pub-abc.r2.dev" {
		t.Fatalf("S3PublicEndpoint = %q; want https://pub-abc.r2.dev", cfg.S3PublicEndpoint)
	}
	if cfg.S3BucketName != "legacy-bucket" {
		t.Fatalf("S3BucketName = %q; want legacy-bucket", cfg.S3BucketName)
	}
	if !cfg.S3UsePathStyle {
		t.Fatal("S3UsePathStyle = false; want true when S3_ENDPOINT exists and S3_USE_PATH_STYLE is unset")
	}
	if cfg.S3Region != "us-east-1" {
		t.Fatalf("S3Region = %q; want us-east-1", cfg.S3Region)
	}
}

func TestShouldUseInsecureTLS(t *testing.T) {
	cfg := Config{}
	if !cfg.ShouldUseInsecureTLS("certification") {
		t.Fatal("ShouldUseInsecureTLS(certification) = false; want true")
	}
	if cfg.ShouldUseInsecureTLS("production") {
		t.Fatal("ShouldUseInsecureTLS(production) = true; want false")
	}

	cfg = Config{SIIInsecureTLSSet: true, SIIInsecureTLS: true}
	if !cfg.ShouldUseInsecureTLS("production") {
		t.Fatal("explicit true should force insecure TLS")
	}

	cfg = Config{SIIInsecureTLSSet: true, SIIInsecureTLS: false}
	if cfg.ShouldUseInsecureTLS("certification") {
		t.Fatal("explicit false should force secure TLS")
	}
}

func TestLoadInvalidMaxAttempts(t *testing.T) {
	t.Setenv("RABBITMQ", "amqp://guest:guest@localhost:5672/")
	t.Setenv("MONGO_DB_URI", "mongodb://localhost:27017")
	t.Setenv("S3_ACCESS_KEY_ID", "key")
	t.Setenv("S3_SECRET_ACCESS_KEY", "secret")
	t.Setenv("S3_BUCKET", "bucket")
	t.Setenv("MAX_PROCESS_ATTEMPTS", "0")

	if _, err := Load(); err == nil {
		t.Fatal("Load() expected error for MAX_PROCESS_ATTEMPTS=0")
	}
}

func TestPublicXMLURLUsesPublicEndpoint(t *testing.T) {
	cfg := Config{S3PublicEndpoint: "https://pub-abc.r2.dev"}

	got := cfg.PublicXMLURL("dtes/699da85e219b2d0db4e62412/dte33/5809.xml")
	want := "https://pub-abc.r2.dev/dtes/699da85e219b2d0db4e62412/dte33/5809.xml"

	if got != want {
		t.Fatalf("PublicXMLURL() = %q; want %q", got, want)
	}
}

func TestPublicXMLURLAWSFallback(t *testing.T) {
	t.Run("us-east-1", func(t *testing.T) {
		cfg := Config{S3BucketName: "fulldte", S3Region: "us-east-1"}
		got := cfg.PublicXMLURL("/certifications/a.xml")
		want := "https://fulldte.s3.amazonaws.com/certifications/a.xml"
		if got != want {
			t.Fatalf("PublicXMLURL() = %q; want %q", got, want)
		}
	})

	t.Run("other-region", func(t *testing.T) {
		cfg := Config{S3BucketName: "fulldte", S3Region: "sa-east-1"}
		got := cfg.PublicXMLURL("certifications/a.xml")
		want := "https://fulldte.s3.sa-east-1.amazonaws.com/certifications/a.xml"
		if got != want {
			t.Fatalf("PublicXMLURL() = %q; want %q", got, want)
		}
	})
}

func TestPublicXMLURLCustomEndpointPathStyle(t *testing.T) {
	t.Run("path-style", func(t *testing.T) {
		cfg := Config{S3Endpoint: "https://minio.local", S3BucketName: "fulldte", S3UsePathStyle: true}
		got := cfg.PublicXMLURL("certifications/a.xml")
		want := "https://minio.local/fulldte/certifications/a.xml"
		if got != want {
			t.Fatalf("PublicXMLURL() = %q; want %q", got, want)
		}
	})

	t.Run("virtual-host-like", func(t *testing.T) {
		cfg := Config{S3Endpoint: "https://pub-abc.r2.dev", S3BucketName: "fulldte", S3UsePathStyle: false}
		got := cfg.PublicXMLURL("certifications/a.xml")
		want := "https://pub-abc.r2.dev/certifications/a.xml"
		if got != want {
			t.Fatalf("PublicXMLURL() = %q; want %q", got, want)
		}
	})
}
