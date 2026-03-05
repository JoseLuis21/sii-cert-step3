package controllers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/JoseLuis21/sii-cert-step3/internal/container"
	domain_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/domain"
	helpers_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/helpers"
)

type Stage3Controller struct {
	container *container.Container
}

func NewStage3Controller(container *container.Container) *Stage3Controller {
	return &Stage3Controller{container: container}
}

func (c *Stage3Controller) Process(ctx context.Context, body []byte) (string, error) {
	var payload processMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("parse queue message: %w", err)
	}

	certificationID := strings.TrimSpace(payload.CertificationID)
	if certificationID == "" {
		return "", fmt.Errorf("certificationId is required")
	}

	certification, err := c.container.CertificationService.FindByID(ctx, certificationID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(certification.ExhangeDteBase64) == "" {
		return "", fmt.Errorf("exhangeDteBase64 is empty for certification %s", certificationID)
	}

	sourceXML, err := decodeMaybeBase64XML(certification.ExhangeDteBase64)
	if err != nil {
		return "", fmt.Errorf("decode exhangeDteBase64: %w", err)
	}
	exchangeData, err := parseStage3ExchangeData(sourceXML)
	if err != nil {
		return "", fmt.Errorf("parse exchange dte xml for stage 3: %w", err)
	}
	if len(exchangeData.DTEs) == 0 {
		return "", fmt.Errorf("exchange xml for stage 3 has no DTEs")
	}

	now := time.Now().Format("2006-01-02T15:04:05")
	recepcionXML := buildStage3RecepcionDTEXML(exchangeData, *certification, now)
	recibosXML, err := buildStage3EnvioRecibosXML(exchangeData, *certification, now)
	if err != nil {
		return "", fmt.Errorf("build stage 3 envio recibos xml: %w", err)
	}
	resultadoXML := buildStage3ResultadoDTEXML(exchangeData, *certification, now)

	signedRecepcion, err := helpers_sii.SignXMLSimpleWithPKCS12(recepcionXML, *certification, "Resultado")
	if err != nil {
		return "", fmt.Errorf("sign stage 3 recepcion dte: %w", err)
	}
	signedRecibos, err := helpers_sii.SignXMLSimpleWithPKCS12(recibosXML, *certification, "SetRecibos")
	if err != nil {
		return "", fmt.Errorf("sign stage 3 envio recibos: %w", err)
	}
	signedResultado, err := helpers_sii.SignXMLSimpleWithPKCS12(resultadoXML, *certification, "Resultado")
	if err != nil {
		return "", fmt.Errorf("sign stage 3 resultado dte: %w", err)
	}

	recepcionPath, err := saveStage3XMLFile(certificationID, "1_RecepcionDTE", signedRecepcion)
	if err != nil {
		return "", err
	}
	recibosPath, err := saveStage3XMLFile(certificationID, "2_EnvioRecibos", signedRecibos)
	if err != nil {
		return "", err
	}
	resultadoPath, err := saveStage3XMLFile(certificationID, "3_ResultadoDTE", signedResultado)
	if err != nil {
		return "", err
	}

	recepcionS3Key := buildXMLArtifactKey(certificationID, recepcionPath)
	recibosS3Key := buildXMLArtifactKey(certificationID, recibosPath)
	resultadoS3Key := buildXMLArtifactKey(certificationID, resultadoPath)

	if err := uploadFileToS3(ctx, c.container.S3, recepcionPath, recepcionS3Key, "application/xml; charset=ISO-8859-1"); err != nil {
		return "", fmt.Errorf("upload stage3 recepcion dte to s3: %w", err)
	}
	if err := uploadFileToS3(ctx, c.container.S3, recibosPath, recibosS3Key, "application/xml; charset=ISO-8859-1"); err != nil {
		return "", fmt.Errorf("upload stage3 envio recibos to s3: %w", err)
	}
	if err := uploadFileToS3(ctx, c.container.S3, resultadoPath, resultadoS3Key, "application/xml; charset=ISO-8859-1"); err != nil {
		return "", fmt.Errorf("upload stage3 resultado dte to s3: %w", err)
	}

	artifacts := domain_certification.Stage3XMLArtifacts{
		RecepcionDTEXMLKey:  recepcionS3Key,
		RecepcionDTEXMLURL:  c.container.Config.PublicXMLURL(recepcionS3Key),
		RecepcionDTEXMLPath: recepcionPath,
		EnvioRecibosXMLKey:  recibosS3Key,
		EnvioRecibosXMLURL:  c.container.Config.PublicXMLURL(recibosS3Key),
		EnvioRecibosXMLPath: recibosPath,
		ResultadoDTEXMLKey:  resultadoS3Key,
		ResultadoDTEXMLURL:  c.container.Config.PublicXMLURL(resultadoS3Key),
		ResultadoDTEXMLPath: resultadoPath,
	}
	if err := c.container.CertificationService.UpdateStage3XMLArtifacts(ctx, certificationID, artifacts); err != nil {
		return "", fmt.Errorf("update stage3 xml artifacts: %w", err)
	}
	if err := c.container.CertificationService.UpdateProcessingStatus(ctx, certificationID, "finish"); err != nil {
		return "", fmt.Errorf("update processing status to finish: %w", err)
	}

	c.emitEventAsync(certificationID, "xml_s3_uploaded", fmt.Sprintf("Etapa 3 generada y subida a S3: %s | %s | %s", recepcionS3Key, recibosS3Key, resultadoS3Key))
	return certification.ID.Hex(), nil
}

func (c *Stage3Controller) emitEventAsync(certificationID, eventType, message string) {
	go func() {
		eventCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := c.container.CertificationService.AppendEvent(eventCtx, certificationID, eventType, message); err != nil {
			slog.Error("append certification stage3 event", "certificationId", certificationID, "eventType", eventType, "err", err)
		}
	}()
}
