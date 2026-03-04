package domain_certification

import (
	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Numeration struct {
	NumerationBase64 string `bson:"numerationBase64"`
	StartNumber      int    `bson:"startNumber"`
	EndNumber        int    `bson:"endNumber"`
	DocumentType     string `bson:"documentType,omitempty"`
	NextNumber       int    `bson:"nextNumber,omitempty"`
	LastUsedNumber   int    `bson:"lastUsedNumber,omitempty"`
}

type Event struct {
	Type      string `bson:"type" json:"type"`
	Message   string `bson:"message" json:"message"`
	CreatedAt string `bson:"createdAt" json:"createdAt"`
}

type Stage2XMLArtifacts struct {
	EnvioXMLKey string
	EnvioXMLURL string

	DTE33XMLKey string
	DTE33XMLURL string

	DTE61XMLKey string
	DTE61XMLURL string

	DTE56XMLKey string
	DTE56XMLURL string
}

type Stage3XMLArtifacts struct {
	RecepcionDTEXMLKey string
	RecepcionDTEXMLURL string
	RecepcionDTEXMLPath string
	EnvioRecibosXMLKey string
	EnvioRecibosXMLURL string
	EnvioRecibosXMLPath string
	ResultadoDTEXMLKey string
	ResultadoDTEXMLURL string
	ResultadoDTEXMLPath string
}

type Certification struct {
	ID                            primitive.ObjectID                       `bson:"_id,omitempty"`
	SetSiiBase64                  string                                   `bson:"setSiiBase64"`
	ExhangeDteBase64              string                                   `bson:"exhangeDteBase64,omitempty"`
	ParsedCases                   []domain_set_txt_parse.CasoCertificacion `bson:"parsedCases,omitempty"`
	ParsedPurchaseBook            []domain_set_txt_parse.PurchaseBookEntry `bson:"parsedPurchaseBook,omitempty"`
	ProcessingStatus              string                                   `bson:"processingStatus,omitempty"`
	Events                        []Event                                  `bson:"events,omitempty"`
	Numerations                   []Numeration                             `bson:"numerations"`
	RutEmisor                     string                                   `bson:"rutEmisor"`
	RazonSocialEmisor             string                                   `bson:"razonSocialEmisor"`
	GiroEmisor                    string                                   `bson:"giroEmisor"`
	ActecoEmisor                  string                                   `bson:"actecoEmisor"`
	DireccionEmisor               string                                   `bson:"direccionEmisor"`
	ComunaEmisor                  string                                   `bson:"comunaEmisor"`
	EmailEmisor                   string                                   `bson:"emailEmisor"`
	RutReceptor                   string                                   `bson:"rutReceptor"`
	RazonSocialReceptor           string                                   `bson:"razonSocialReceptor"`
	GiroReceptor                  string                                   `bson:"giroReceptor"`
	DireccionReceptor             string                                   `bson:"direccionReceptor"`
	ComunaReceptor                string                                   `bson:"comunaReceptor"`
	EmailReceptor                 string                                   `bson:"emailReceptor"`
	CertificadoBase64             string                                   `bson:"certificadoBase64"`
	ClaveCertificado              string                                   `bson:"claveCertificado"`
	ResolutionNumber              string                                   `bson:"resolutionNumber"`
	ResolutionDate                string                                   `bson:"resolutionDate"`
	ResolutionTicketNumber        string                                   `bson:"resolutionTicketNumber"`
	ResolutionTicketDate          string                                   `bson:"resolutionTicketDate"`
	TrackID                       string                                   `bson:"trackId,omitempty"`
	TrackIDReceivedAt             string                                   `bson:"trackIdReceivedAt,omitempty"`
	UploadStatus                  string                                   `bson:"uploadStatus,omitempty"`
	UploadStatusCheckedAt         string                                   `bson:"uploadStatusCheckedAt,omitempty"`
	SalesBookTrackID              string                                   `bson:"salesBookTrackId,omitempty"`
	SalesBookTrackIDReceivedAt    string                                   `bson:"salesBookTrackIdReceivedAt,omitempty"`
	SalesBookPeriod               string                                   `bson:"salesBookPeriod,omitempty"`
	SalesBookUploadStatus         string                                   `bson:"salesBookUploadStatus,omitempty"`
	SalesBookUploadStatusAt       string                                   `bson:"salesBookUploadStatusCheckedAt,omitempty"`
	EnvioXMLKey                   string                                   `bson:"envioXmlKey,omitempty"`
	EnvioXMLURL                   string                                   `bson:"envioXmlUrl,omitempty"`
	SalesBookXMLKey               string                                   `bson:"salesBookXmlKey,omitempty"`
	SalesBookXMLURL               string                                   `bson:"salesBookXmlUrl,omitempty"`
	PurchaseBookXMLKey            string                                   `bson:"purchaseBookXmlKey,omitempty"`
	PurchaseBookXMLURL            string                                   `bson:"purchaseBookXmlUrl,omitempty"`
	PurchaseBookTrackID           string                                   `bson:"purchaseBookTrackId,omitempty"`
	PurchaseBookTrackIDReceivedAt string                                   `bson:"purchaseBookTrackIdReceivedAt,omitempty"`
	PurchaseBookPeriod            string                                   `bson:"purchaseBookPeriod,omitempty"`
	PurchaseBookUploadStatus      string                                   `bson:"purchaseBookUploadStatus,omitempty"`
	PurchaseBookUploadStatusAt    string                                   `bson:"purchaseBookUploadStatusCheckedAt,omitempty"`
	Stage2EnvioXMLKey             string                                   `bson:"stage2EnvioXmlKey,omitempty"`
	Stage2EnvioXMLURL             string                                   `bson:"stage2EnvioXmlUrl,omitempty"`
	Stage2TrackID                 string                                   `bson:"stage2TrackId,omitempty"`
	Stage2TrackIDReceivedAt       string                                   `bson:"stage2TrackIdReceivedAt,omitempty"`
	Stage2UploadStatus            string                                   `bson:"stage2UploadStatus,omitempty"`
	Stage2UploadStatusCheckedAt   string                                   `bson:"stage2UploadStatusCheckedAt,omitempty"`
	Stage2DTE33XMLKey             string                                   `bson:"stage2Dte33XmlKey,omitempty"`
	Stage2DTE33XMLURL             string                                   `bson:"stage2Dte33XmlUrl,omitempty"`
	Stage2DTE61XMLKey             string                                   `bson:"stage2Dte61XmlKey,omitempty"`
	Stage2DTE61XMLURL             string                                   `bson:"stage2Dte61XmlUrl,omitempty"`
	Stage2DTE56XMLKey             string                                   `bson:"stage2Dte56XmlKey,omitempty"`
	Stage2DTE56XMLURL             string                                   `bson:"stage2Dte56XmlUrl,omitempty"`
	Stage3RecepcionDTEXMLKey      string                                   `bson:"stage3RecepcionDteXmlKey,omitempty"`
	Stage3RecepcionDTEXMLURL      string                                   `bson:"stage3RecepcionDteXmlUrl,omitempty"`
	Stage3RecepcionDTEXMLPath     string                                   `bson:"stage3RecepcionDteXmlPath,omitempty"`
	Stage3EnvioRecibosXMLKey      string                                   `bson:"stage3EnvioRecibosXmlKey,omitempty"`
	Stage3EnvioRecibosXMLURL      string                                   `bson:"stage3EnvioRecibosXmlUrl,omitempty"`
	Stage3EnvioRecibosXMLPath     string                                   `bson:"stage3EnvioRecibosXmlPath,omitempty"`
	Stage3ResultadoDTEXMLKey      string                                   `bson:"stage3ResultadoDteXmlKey,omitempty"`
	Stage3ResultadoDTEXMLURL      string                                   `bson:"stage3ResultadoDteXmlUrl,omitempty"`
	Stage3ResultadoDTEXMLPath     string                                   `bson:"stage3ResultadoDteXmlPath,omitempty"`
	CreatedAt                     string                                   `bson:"createdAt"`
}
