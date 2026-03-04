package services_certification

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	domain_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/domain"
	ports_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/ports"
	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
)

var objectIDRegex = regexp.MustCompile(`^[a-fA-F0-9]{24}$`)

type CertificationService struct {
	repository ports_certification.CertificationRepository
}

func NewCertificationService(repository ports_certification.CertificationRepository) ports_certification.BusinessService {
	return &CertificationService{repository: repository}
}

func (s *CertificationService) FindByID(ctx context.Context, certificationID string) (*domain_certification.Certification, error) {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return nil, err
	}

	certification, err := s.repository.FindByID(ctx, certificationID)
	if err != nil {
		return nil, err
	}
	return certification, nil
}

func (s *CertificationService) AppendEvent(ctx context.Context, certificationID string, eventType, message string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}

	eventType = strings.TrimSpace(eventType)
	if eventType == "" {
		return errors.New("event type is required")
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return errors.New("event message is required")
	}

	event := domain_certification.Event{
		Type:      eventType,
		Message:   message,
		CreatedAt: time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
	}

	return s.repository.AppendEvent(ctx, certificationID, event)
}

func (s *CertificationService) UpdateNumerations(ctx context.Context, certificationID string, numerations []domain_certification.Numeration) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	if len(numerations) == 0 {
		return errors.New("numerations are required")
	}
	return s.repository.UpdateNumerations(ctx, certificationID, numerations)
}

func (s *CertificationService) UpdateTrackID(ctx context.Context, certificationID, trackID string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return errors.New("trackId is required")
	}
	return s.repository.UpdateTrackID(ctx, certificationID, trackID)
}

func (s *CertificationService) UpdateTrackInfo(ctx context.Context, certificationID, trackID, receivedAt string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return errors.New("trackId is required")
	}
	receivedAt = strings.TrimSpace(receivedAt)
	if receivedAt == "" {
		return errors.New("receivedAt is required")
	}
	return s.repository.UpdateTrackInfo(ctx, certificationID, trackID, receivedAt)
}

func (s *CertificationService) UpdateUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}

	uploadStatus = strings.TrimSpace(uploadStatus)
	if uploadStatus == "" {
		return errors.New("uploadStatus is required")
	}
	checkedAt = strings.TrimSpace(checkedAt)
	if checkedAt == "" {
		return errors.New("checkedAt is required")
	}

	return s.repository.UpdateUploadStatus(ctx, certificationID, uploadStatus, checkedAt)
}

func (s *CertificationService) UpdateSalesBookTrackID(ctx context.Context, certificationID, trackID string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return errors.New("trackId is required")
	}
	return s.repository.UpdateSalesBookTrackID(ctx, certificationID, trackID)
}

func (s *CertificationService) UpdateSalesBookTrackInfo(ctx context.Context, certificationID, trackID, receivedAt, period string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return errors.New("trackId is required")
	}
	receivedAt = strings.TrimSpace(receivedAt)
	if receivedAt == "" {
		return errors.New("receivedAt is required")
	}
	period = strings.TrimSpace(period)
	if period == "" {
		return errors.New("period is required")
	}
	return s.repository.UpdateSalesBookTrackInfo(ctx, certificationID, trackID, receivedAt, period)
}

func (s *CertificationService) UpdateSalesBookUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}

	uploadStatus = strings.TrimSpace(uploadStatus)
	if uploadStatus == "" {
		return errors.New("uploadStatus is required")
	}
	checkedAt = strings.TrimSpace(checkedAt)
	if checkedAt == "" {
		return errors.New("checkedAt is required")
	}

	return s.repository.UpdateSalesBookUploadStatus(ctx, certificationID, uploadStatus, checkedAt)
}

func (s *CertificationService) UpdateSalesBookUploadStatusForTrack(ctx context.Context, certificationID, trackID, uploadStatus, checkedAt string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}

	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return errors.New("trackId is required")
	}
	uploadStatus = strings.TrimSpace(uploadStatus)
	if uploadStatus == "" {
		return errors.New("uploadStatus is required")
	}
	checkedAt = strings.TrimSpace(checkedAt)
	if checkedAt == "" {
		return errors.New("checkedAt is required")
	}

	return s.repository.UpdateSalesBookUploadStatusForTrack(ctx, certificationID, trackID, uploadStatus, checkedAt)
}

func (s *CertificationService) UpdateProcessingStatus(ctx context.Context, certificationID, processingStatus string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}

	processingStatus = strings.TrimSpace(processingStatus)
	if processingStatus == "" {
		return errors.New("processingStatus is required")
	}

	return s.repository.UpdateProcessingStatus(ctx, certificationID, processingStatus)
}

func (s *CertificationService) UpdateXMLArtifacts(ctx context.Context, certificationID, envioXMLKey, envioXMLURL, salesBookXMLKey, salesBookXMLURL string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}

	envioXMLKey = strings.TrimSpace(envioXMLKey)
	salesBookXMLKey = strings.TrimSpace(salesBookXMLKey)
	if envioXMLKey == "" && salesBookXMLKey == "" {
		return errors.New("at least one xml artifact key is required")
	}

	return s.repository.UpdateXMLArtifacts(
		ctx,
		certificationID,
		envioXMLKey,
		strings.TrimSpace(envioXMLURL),
		salesBookXMLKey,
		strings.TrimSpace(salesBookXMLURL),
	)
}

func (s *CertificationService) UpdatePurchaseBookXMLArtifact(ctx context.Context, certificationID, purchaseBookXMLKey, purchaseBookXMLURL string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}

	purchaseBookXMLKey = strings.TrimSpace(purchaseBookXMLKey)
	if purchaseBookXMLKey == "" {
		return errors.New("purchaseBookXMLKey is required")
	}

	return s.repository.UpdatePurchaseBookXMLArtifact(
		ctx,
		certificationID,
		purchaseBookXMLKey,
		strings.TrimSpace(purchaseBookXMLURL),
	)
}

func (s *CertificationService) UpdateStage2XMLArtifacts(ctx context.Context, certificationID string, artifacts domain_certification.Stage2XMLArtifacts) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}

	artifacts.EnvioXMLKey = strings.TrimSpace(artifacts.EnvioXMLKey)
	artifacts.EnvioXMLURL = strings.TrimSpace(artifacts.EnvioXMLURL)
	artifacts.DTE33XMLKey = strings.TrimSpace(artifacts.DTE33XMLKey)
	artifacts.DTE33XMLURL = strings.TrimSpace(artifacts.DTE33XMLURL)
	artifacts.DTE61XMLKey = strings.TrimSpace(artifacts.DTE61XMLKey)
	artifacts.DTE61XMLURL = strings.TrimSpace(artifacts.DTE61XMLURL)
	artifacts.DTE56XMLKey = strings.TrimSpace(artifacts.DTE56XMLKey)
	artifacts.DTE56XMLURL = strings.TrimSpace(artifacts.DTE56XMLURL)

	if artifacts.EnvioXMLKey == "" || artifacts.DTE33XMLKey == "" || artifacts.DTE61XMLKey == "" || artifacts.DTE56XMLKey == "" {
		return errors.New("stage2 xml artifact keys are required")
	}

	return s.repository.UpdateStage2XMLArtifacts(ctx, certificationID, artifacts)
}

func (s *CertificationService) UpdateStage3XMLArtifacts(ctx context.Context, certificationID string, artifacts domain_certification.Stage3XMLArtifacts) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	artifacts.RecepcionDTEXMLKey = strings.TrimSpace(artifacts.RecepcionDTEXMLKey)
	artifacts.RecepcionDTEXMLURL = strings.TrimSpace(artifacts.RecepcionDTEXMLURL)
	artifacts.RecepcionDTEXMLPath = strings.TrimSpace(artifacts.RecepcionDTEXMLPath)
	artifacts.EnvioRecibosXMLKey = strings.TrimSpace(artifacts.EnvioRecibosXMLKey)
	artifacts.EnvioRecibosXMLURL = strings.TrimSpace(artifacts.EnvioRecibosXMLURL)
	artifacts.EnvioRecibosXMLPath = strings.TrimSpace(artifacts.EnvioRecibosXMLPath)
	artifacts.ResultadoDTEXMLKey = strings.TrimSpace(artifacts.ResultadoDTEXMLKey)
	artifacts.ResultadoDTEXMLURL = strings.TrimSpace(artifacts.ResultadoDTEXMLURL)
	artifacts.ResultadoDTEXMLPath = strings.TrimSpace(artifacts.ResultadoDTEXMLPath)

	if artifacts.RecepcionDTEXMLKey == "" || artifacts.EnvioRecibosXMLKey == "" || artifacts.ResultadoDTEXMLKey == "" {
		return errors.New("stage3 xml artifact keys are required")
	}
	return s.repository.UpdateStage3XMLArtifacts(ctx, certificationID, artifacts)
}

func (s *CertificationService) UpdateStage2TrackInfo(ctx context.Context, certificationID, trackID, receivedAt string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return errors.New("trackId is required")
	}
	receivedAt = strings.TrimSpace(receivedAt)
	if receivedAt == "" {
		return errors.New("receivedAt is required")
	}
	return s.repository.UpdateStage2TrackInfo(ctx, certificationID, trackID, receivedAt)
}

func (s *CertificationService) UpdateStage2UploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	uploadStatus = strings.TrimSpace(uploadStatus)
	if uploadStatus == "" {
		return errors.New("uploadStatus is required")
	}
	checkedAt = strings.TrimSpace(checkedAt)
	if checkedAt == "" {
		return errors.New("checkedAt is required")
	}
	return s.repository.UpdateStage2UploadStatus(ctx, certificationID, uploadStatus, checkedAt)
}

func (s *CertificationService) UpdatePurchaseBookTrackInfo(ctx context.Context, certificationID, trackID, receivedAt, period string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return errors.New("trackId is required")
	}
	receivedAt = strings.TrimSpace(receivedAt)
	if receivedAt == "" {
		return errors.New("receivedAt is required")
	}
	period = strings.TrimSpace(period)
	if period == "" {
		return errors.New("period is required")
	}
	return s.repository.UpdatePurchaseBookTrackInfo(ctx, certificationID, trackID, receivedAt, period)
}

func (s *CertificationService) UpdatePurchaseBookUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}

	uploadStatus = strings.TrimSpace(uploadStatus)
	if uploadStatus == "" {
		return errors.New("uploadStatus is required")
	}
	checkedAt = strings.TrimSpace(checkedAt)
	if checkedAt == "" {
		return errors.New("checkedAt is required")
	}

	return s.repository.UpdatePurchaseBookUploadStatus(ctx, certificationID, uploadStatus, checkedAt)
}

func (s *CertificationService) UpdateParsedPayloads(
	ctx context.Context,
	certificationID string,
	parsedCases []domain_set_txt_parse.CasoCertificacion,
	parsedPurchaseBook []domain_set_txt_parse.PurchaseBookEntry,
) error {
	certificationID, err := validateCertificationID(certificationID)
	if err != nil {
		return err
	}
	if len(parsedCases) == 0 && len(parsedPurchaseBook) == 0 {
		return errors.New("at least one parsed payload is required")
	}
	return s.repository.UpdateParsedPayloads(ctx, certificationID, parsedCases, parsedPurchaseBook)
}

func validateCertificationID(certificationID string) (string, error) {
	certificationID = strings.TrimSpace(certificationID)
	if certificationID == "" {
		return "", errors.New("certificationId is required")
	}
	if !objectIDRegex.MatchString(certificationID) {
		return "", fmt.Errorf("invalid certificationId %q", certificationID)
	}
	return certificationID, nil
}
