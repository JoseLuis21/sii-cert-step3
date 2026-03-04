package container

import (
	"github.com/JoseLuis21/sii-cert-step3/internal/config"
	ports_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/ports"
	ports_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/ports"
	ports_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/ports"

	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/cloudflare"
	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/mongodb"
	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/rabbitmq"
)

type Container struct {
	Config               config.Config
	MongoDB              *mongodb.MongoDBClient
	RabbitMQ             *rabbitmq.RabbitMQClient
	R2                   *cloudflare.R2Client
	CertificationService ports_certification.BusinessService
	SetTxtParseService   ports_set_txt_parse.BusinessService
	SiiService           ports_sii.BusinessService
}

func NewContainer(
	mongoDB *mongodb.MongoDBClient,
	rabbitMQ *rabbitmq.RabbitMQClient,
	r2Client *cloudflare.R2Client,
	certificationService ports_certification.BusinessService,
	setTxtParseService ports_set_txt_parse.BusinessService,
	siiService ports_sii.BusinessService,
	cfg config.Config,
) *Container {

	return &Container{
		Config:               cfg,
		MongoDB:              mongoDB,
		RabbitMQ:             rabbitMQ,
		R2:                   r2Client,
		CertificationService: certificationService,
		SetTxtParseService:   setTxtParseService,
		SiiService:           siiService,
	}
}
