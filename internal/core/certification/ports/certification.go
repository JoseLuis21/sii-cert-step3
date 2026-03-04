package ports_certification

import (
	"context"

	domain_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/domain"
	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
)

type CertificationRepository interface {
	FindByID(ctx context.Context, certificationID string) (*domain_certification.Certification, error)
	AppendEvent(ctx context.Context, certificationID string, event domain_certification.Event) error
	UpdateNumerations(ctx context.Context, certificationID string, numerations []domain_certification.Numeration) error
	UpdateTrackID(ctx context.Context, certificationID, trackID string) error
	UpdateTrackInfo(ctx context.Context, certificationID, trackID, receivedAt string) error
	UpdateUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error
	UpdateSalesBookTrackID(ctx context.Context, certificationID, trackID string) error
	UpdateSalesBookTrackInfo(ctx context.Context, certificationID, trackID, receivedAt, period string) error
	UpdateSalesBookUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error
	UpdateSalesBookUploadStatusForTrack(ctx context.Context, certificationID, trackID, uploadStatus, checkedAt string) error
	UpdateProcessingStatus(ctx context.Context, certificationID, processingStatus string) error
	UpdateXMLArtifacts(ctx context.Context, certificationID, envioXMLKey, envioXMLURL, salesBookXMLKey, salesBookXMLURL string) error
	UpdatePurchaseBookXMLArtifact(ctx context.Context, certificationID, purchaseBookXMLKey, purchaseBookXMLURL string) error
	UpdateStage2XMLArtifacts(ctx context.Context, certificationID string, artifacts domain_certification.Stage2XMLArtifacts) error
	UpdateStage3XMLArtifacts(ctx context.Context, certificationID string, artifacts domain_certification.Stage3XMLArtifacts) error
	UpdateStage2TrackInfo(ctx context.Context, certificationID, trackID, receivedAt string) error
	UpdateStage2UploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error
	UpdatePurchaseBookTrackInfo(ctx context.Context, certificationID, trackID, receivedAt, period string) error
	UpdatePurchaseBookUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error
	UpdateParsedPayloads(ctx context.Context, certificationID string, parsedCases []domain_set_txt_parse.CasoCertificacion, parsedPurchaseBook []domain_set_txt_parse.PurchaseBookEntry) error
}

type BusinessService interface {
	FindByID(ctx context.Context, certificationID string) (*domain_certification.Certification, error)
	AppendEvent(ctx context.Context, certificationID string, eventType, message string) error
	UpdateNumerations(ctx context.Context, certificationID string, numerations []domain_certification.Numeration) error
	UpdateTrackID(ctx context.Context, certificationID, trackID string) error
	UpdateTrackInfo(ctx context.Context, certificationID, trackID, receivedAt string) error
	UpdateUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error
	UpdateSalesBookTrackID(ctx context.Context, certificationID, trackID string) error
	UpdateSalesBookTrackInfo(ctx context.Context, certificationID, trackID, receivedAt, period string) error
	UpdateSalesBookUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error
	UpdateSalesBookUploadStatusForTrack(ctx context.Context, certificationID, trackID, uploadStatus, checkedAt string) error
	UpdateProcessingStatus(ctx context.Context, certificationID, processingStatus string) error
	UpdateXMLArtifacts(ctx context.Context, certificationID, envioXMLKey, envioXMLURL, salesBookXMLKey, salesBookXMLURL string) error
	UpdatePurchaseBookXMLArtifact(ctx context.Context, certificationID, purchaseBookXMLKey, purchaseBookXMLURL string) error
	UpdateStage2XMLArtifacts(ctx context.Context, certificationID string, artifacts domain_certification.Stage2XMLArtifacts) error
	UpdateStage3XMLArtifacts(ctx context.Context, certificationID string, artifacts domain_certification.Stage3XMLArtifacts) error
	UpdateStage2TrackInfo(ctx context.Context, certificationID, trackID, receivedAt string) error
	UpdateStage2UploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error
	UpdatePurchaseBookTrackInfo(ctx context.Context, certificationID, trackID, receivedAt, period string) error
	UpdatePurchaseBookUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error
	UpdateParsedPayloads(ctx context.Context, certificationID string, parsedCases []domain_set_txt_parse.CasoCertificacion, parsedPurchaseBook []domain_set_txt_parse.PurchaseBookEntry) error
}
