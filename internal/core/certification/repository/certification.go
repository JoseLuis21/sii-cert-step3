package repository_certification

import (
	"context"
	"errors"
	"fmt"

	domain_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/domain"
	ports_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/ports"
	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
	"github.com/JoseLuis21/sii-cert-step3/internal/libraries/mongodb"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type CertificationRepositoryMongo struct {
	collection *mongo.Collection
}

func NewCertificationRepository(client *mongodb.MongoDBClient) ports_certification.CertificationRepository {
	return &CertificationRepositoryMongo{
		collection: client.Database.Collection("certifications"),
	}
}

func (r *CertificationRepositoryMongo) FindByID(ctx context.Context, certificationID string) (*domain_certification.Certification, error) {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return nil, fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	var certification domain_certification.Certification
	if err := r.collection.FindOne(ctx, bson.M{"_id": objectID}).Decode(&certification); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, domain_certification.ErrCertificationNotFound
		}
		return nil, fmt.Errorf("find certification %q: %w", certificationID, err)
	}

	return &certification, nil
}

func (r *CertificationRepositoryMongo) AppendEvent(ctx context.Context, certificationID string, event domain_certification.Event) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$push": bson.M{"events": event}},
	)
	if err != nil {
		return fmt.Errorf("append event to certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}

	return nil
}

func (r *CertificationRepositoryMongo) UpdateNumerations(ctx context.Context, certificationID string, numerations []domain_certification.Numeration) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{"numerations": numerations}},
	)
	if err != nil {
		return fmt.Errorf("update numerations for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}

	return nil
}

func (r *CertificationRepositoryMongo) UpdateTrackID(ctx context.Context, certificationID, trackID string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{"trackId": trackID}},
	)
	if err != nil {
		return fmt.Errorf("update trackId for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateTrackInfo(ctx context.Context, certificationID, trackID, receivedAt string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{
			"trackId":           trackID,
			"trackIdReceivedAt": receivedAt,
		}},
	)
	if err != nil {
		return fmt.Errorf("update track info for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{
			"uploadStatus":          uploadStatus,
			"uploadStatusCheckedAt": checkedAt,
		}},
	)
	if err != nil {
		return fmt.Errorf("update upload status for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateSalesBookTrackID(ctx context.Context, certificationID, trackID string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{"salesBookTrackId": trackID}},
	)
	if err != nil {
		return fmt.Errorf("update sales book trackId for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateSalesBookTrackInfo(ctx context.Context, certificationID, trackID, receivedAt, period string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{
			"salesBookTrackId":           trackID,
			"salesBookTrackIdReceivedAt": receivedAt,
			"salesBookPeriod":            period,
		}},
	)
	if err != nil {
		return fmt.Errorf("update sales book track info for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateSalesBookUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{
			"salesBookUploadStatus":          uploadStatus,
			"salesBookUploadStatusCheckedAt": checkedAt,
		}},
	)
	if err != nil {
		return fmt.Errorf("update sales book upload status for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateSalesBookUploadStatusForTrack(ctx context.Context, certificationID, trackID, uploadStatus, checkedAt string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{
			"_id":              objectID,
			"salesBookTrackId": trackID,
		},
		bson.M{"$set": bson.M{
			"salesBookUploadStatus":          uploadStatus,
			"salesBookUploadStatusCheckedAt": checkedAt,
		}},
	)
	if err != nil {
		return fmt.Errorf("update sales book upload status for track for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		// If the track changed meanwhile, skip stale update without failing the flow.
		return nil
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateProcessingStatus(ctx context.Context, certificationID, processingStatus string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{"processingStatus": processingStatus}},
	)
	if err != nil {
		return fmt.Errorf("update processing status for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateXMLArtifacts(ctx context.Context, certificationID, envioXMLKey, envioXMLURL, salesBookXMLKey, salesBookXMLURL string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	set := bson.M{}
	if envioXMLKey != "" {
		set["envioXmlKey"] = envioXMLKey
	}
	if envioXMLURL != "" {
		set["envioXmlUrl"] = envioXMLURL
	}
	if salesBookXMLKey != "" {
		set["salesBookXmlKey"] = salesBookXMLKey
	}
	if salesBookXMLURL != "" {
		set["salesBookXmlUrl"] = salesBookXMLURL
	}
	if len(set) == 0 {
		return errors.New("xml artifacts update is empty")
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": set},
	)
	if err != nil {
		return fmt.Errorf("update xml artifacts for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdatePurchaseBookXMLArtifact(ctx context.Context, certificationID, purchaseBookXMLKey, purchaseBookXMLURL string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	set := bson.M{
		"purchaseBookXmlKey": purchaseBookXMLKey,
	}
	if purchaseBookXMLURL != "" {
		set["purchaseBookXmlUrl"] = purchaseBookXMLURL
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": set},
	)
	if err != nil {
		return fmt.Errorf("update purchase book xml artifact for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateStage2XMLArtifacts(ctx context.Context, certificationID string, artifacts domain_certification.Stage2XMLArtifacts) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	set := bson.M{
		"stage2EnvioXmlKey": artifacts.EnvioXMLKey,
		"stage2Dte33XmlKey": artifacts.DTE33XMLKey,
		"stage2Dte61XmlKey": artifacts.DTE61XMLKey,
		"stage2Dte56XmlKey": artifacts.DTE56XMLKey,
	}
	if artifacts.EnvioXMLURL != "" {
		set["stage2EnvioXmlUrl"] = artifacts.EnvioXMLURL
	}
	if artifacts.DTE33XMLURL != "" {
		set["stage2Dte33XmlUrl"] = artifacts.DTE33XMLURL
	}
	if artifacts.DTE61XMLURL != "" {
		set["stage2Dte61XmlUrl"] = artifacts.DTE61XMLURL
	}
	if artifacts.DTE56XMLURL != "" {
		set["stage2Dte56XmlUrl"] = artifacts.DTE56XMLURL
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": set},
	)
	if err != nil {
		return fmt.Errorf("update stage 2 xml artifacts for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateStage3XMLArtifacts(ctx context.Context, certificationID string, artifacts domain_certification.Stage3XMLArtifacts) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	set := bson.M{
		"stage3RecepcionDteXmlKey": artifacts.RecepcionDTEXMLKey,
		"stage3EnvioRecibosXmlKey": artifacts.EnvioRecibosXMLKey,
		"stage3ResultadoDteXmlKey": artifacts.ResultadoDTEXMLKey,
	}
	if artifacts.RecepcionDTEXMLPath != "" {
		set["stage3RecepcionDteXmlPath"] = artifacts.RecepcionDTEXMLPath
	}
	if artifacts.RecepcionDTEXMLURL != "" {
		set["stage3RecepcionDteXmlUrl"] = artifacts.RecepcionDTEXMLURL
	}
	if artifacts.EnvioRecibosXMLPath != "" {
		set["stage3EnvioRecibosXmlPath"] = artifacts.EnvioRecibosXMLPath
	}
	if artifacts.EnvioRecibosXMLURL != "" {
		set["stage3EnvioRecibosXmlUrl"] = artifacts.EnvioRecibosXMLURL
	}
	if artifacts.ResultadoDTEXMLPath != "" {
		set["stage3ResultadoDteXmlPath"] = artifacts.ResultadoDTEXMLPath
	}
	if artifacts.ResultadoDTEXMLURL != "" {
		set["stage3ResultadoDteXmlUrl"] = artifacts.ResultadoDTEXMLURL
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": set},
	)
	if err != nil {
		return fmt.Errorf("update stage 3 xml artifacts for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateStage2TrackInfo(ctx context.Context, certificationID, trackID, receivedAt string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{
			"stage2TrackId":           trackID,
			"stage2TrackIdReceivedAt": receivedAt,
		}},
	)
	if err != nil {
		return fmt.Errorf("update stage 2 track info for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateStage2UploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{
			"stage2UploadStatus":          uploadStatus,
			"stage2UploadStatusCheckedAt": checkedAt,
		}},
	)
	if err != nil {
		return fmt.Errorf("update stage 2 upload status for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdatePurchaseBookTrackInfo(ctx context.Context, certificationID, trackID, receivedAt, period string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{
			"purchaseBookTrackId":           trackID,
			"purchaseBookTrackIdReceivedAt": receivedAt,
			"purchaseBookPeriod":            period,
		}},
	)
	if err != nil {
		return fmt.Errorf("update purchase book track info for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdatePurchaseBookUploadStatus(ctx context.Context, certificationID, uploadStatus, checkedAt string) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": bson.M{
			"purchaseBookUploadStatus":          uploadStatus,
			"purchaseBookUploadStatusCheckedAt": checkedAt,
		}},
	)
	if err != nil {
		return fmt.Errorf("update purchase book upload status for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}

func (r *CertificationRepositoryMongo) UpdateParsedPayloads(
	ctx context.Context,
	certificationID string,
	parsedCases []domain_set_txt_parse.CasoCertificacion,
	parsedPurchaseBook []domain_set_txt_parse.PurchaseBookEntry,
) error {
	objectID, err := primitive.ObjectIDFromHex(certificationID)
	if err != nil {
		return fmt.Errorf("parse certificationId %q: %w", certificationID, err)
	}

	set := bson.M{}
	if len(parsedCases) > 0 {
		set["parsedCases"] = parsedCases
	}
	if len(parsedPurchaseBook) > 0 {
		set["parsedPurchaseBook"] = parsedPurchaseBook
	}
	if len(set) == 0 {
		return errors.New("parsed payloads update is empty")
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": objectID},
		bson.M{"$set": set},
	)
	if err != nil {
		return fmt.Errorf("update parsed payloads for certification %q: %w", certificationID, err)
	}
	if result.MatchedCount == 0 {
		return domain_certification.ErrCertificationNotFound
	}
	return nil
}
