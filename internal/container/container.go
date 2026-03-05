package container

import (
	"github.com/JoseLuis21/sii-cert-step3/internal/config"
	ports_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/ports"
	ports_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/ports"
	ports_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/ports"
	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/mongodb"
	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/rabbitmq"
	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/s3storage"
)

type Container struct {
	Config               config.Config
	MongoDB              *mongodb.MongoDBClient
	RabbitMQ             *rabbitmq.RabbitMQClient
	S3                   *s3storage.S3Client
	CertificationService ports_certification.BusinessService
	SetTxtParseService   ports_set_txt_parse.BusinessService
	SiiService           ports_sii.BusinessService
}

func NewContainer(
	mongoDB *mongodb.MongoDBClient,
	rabbitMQ *rabbitmq.RabbitMQClient,
	s3Client *s3storage.S3Client,
	certificationService ports_certification.BusinessService,
	setTxtParseService ports_set_txt_parse.BusinessService,
	siiService ports_sii.BusinessService,
	cfg config.Config,
) *Container {

	return &Container{
		Config:               cfg,
		MongoDB:              mongoDB,
		RabbitMQ:             rabbitMQ,
		S3:                   s3Client,
		CertificationService: certificationService,
		SetTxtParseService:   setTxtParseService,
		SiiService:           siiService,
	}
}
