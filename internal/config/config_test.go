package config

import "testing"

func TestLoadDefaultsAndFallbacks(t *testing.T) {
	t.Setenv("RABBITMQ", "amqp://guest:guest@localhost:5672/")
	t.Setenv("MONGO_DB_URI", "mongodb://localhost:27017")
	t.Setenv("R2_ACCESS_KEY_ID", "key")
	t.Setenv("R2_SECRET_ACCESS_KEY", "secret")
	t.Setenv("R2_ENDPOINT", "https://example.r2.cloudflarestorage.com")
	t.Setenv("R2_BUCKET", "")
	t.Setenv("R2_BUCKET_NAME", "legacy-bucket")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.MaxProcessAttempts != 3 {
		t.Fatalf("MaxProcessAttempts = %d; want 3", cfg.MaxProcessAttempts)
	}
	if cfg.R2BucketName != "legacy-bucket" {
		t.Fatalf("R2BucketName = %q; want legacy-bucket", cfg.R2BucketName)
	}
	if cfg.DLQQueueName != "invoices_dlq" {
		t.Fatalf("DLQQueueName = %q; want invoices_dlq", cfg.DLQQueueName)
	}
	if cfg.DTEStatusQueueName != "dte_status" {
		t.Fatalf("DTEStatusQueueName = %q; want dte_status", cfg.DTEStatusQueueName)
	}
	if cfg.Stage3Queue != "certificacion-stage3" {
		t.Fatalf("Stage3Queue = %q; want certificacion-stage3", cfg.Stage3Queue)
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
	t.Setenv("R2_ACCESS_KEY_ID", "key")
	t.Setenv("R2_SECRET_ACCESS_KEY", "secret")
	t.Setenv("R2_ENDPOINT", "https://example.r2.cloudflarestorage.com")
	t.Setenv("R2_BUCKET", "bucket")
	t.Setenv("MAX_PROCESS_ATTEMPTS", "0")

	if _, err := Load(); err == nil {
		t.Fatal("Load() expected error for MAX_PROCESS_ATTEMPTS=0")
	}
}

func TestPublicXMLURLDoesNotDuplicateBucketPath(t *testing.T) {
	cfg := Config{
		R2PublicEndpoint: "https://pub-abc.r2.dev",
		R2BucketName:     "fulldte",
	}

	got := cfg.PublicXMLURL("dtes/699da85e219b2d0db4e62412/dte33/5809.xml")
	want := "https://pub-abc.r2.dev/dtes/699da85e219b2d0db4e62412/dte33/5809.xml"

	if got != want {
		t.Fatalf("PublicXMLURL() = %q; want %q", got, want)
	}
}
