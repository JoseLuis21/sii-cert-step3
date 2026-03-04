package controllers

import (
	"context"
	"crypto/sha1"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JoseLuis21/sii-cert-step3/internal/container"
	domain_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/domain"
	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
	services_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/services"
	domain_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/domain"
	helpers_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/helpers"
	"github.com/beevik/etree"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

type DocumentController struct {
	container *container.Container
}

func NewDocumentController(container *container.Container) *DocumentController {
	return &DocumentController{container: container}
}

type processMessage struct {
	CertificationID string `json:"certificationId"`
	EnqueuedAt      string `json:"enqueuedAt"`
}

type salesBookTotals struct {
	TotDoc      int
	TotMntExe   int
	TotMntNeto  int
	TotMntIVA   int
	TotMntTotal int
}

//go:embed templates/etapa2_data.json
var etapa2DocumentsRaw []byte

type etapa2TemplateDocument struct {
	Encabezado struct {
		IdDoc struct {
			TipoDTE int `json:"TipoDTE"`
			Folio   int `json:"Folio"`
		} `json:"IdDoc"`
	} `json:"Encabezado"`
	Detalle []struct {
		NmbItem string `json:"NmbItem"`
		QtyItem int    `json:"QtyItem"`
		PrcItem int    `json:"PrcItem"`
	} `json:"Detalle"`
	Referencia *struct {
		TpoDocRef int    `json:"TpoDocRef"`
		FolioRef  int    `json:"FolioRef"`
		CodRef    int    `json:"CodRef"`
		RazonRef  string `json:"RazonRef"`
	} `json:"Referencia,omitempty"`
}

func (c *DocumentController) Process(ctx context.Context, body []byte) (string, error) {
	var payload processMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("parse queue message: %w", err)
	}

	certificationID := strings.TrimSpace(payload.CertificationID)
	if err := c.container.CertificationService.UpdateProcessingStatus(ctx, certificationID, "processing"); err != nil {
		slog.Warn("update certification processing status", "certificationId", certificationID, "status", "processing", "err", err)
	}
	c.emitEventAsync(certificationID, "processing_started", "Iniciando procesamiento de certificación")

	certification, err := c.container.CertificationService.FindByID(ctx, certificationID)
	if err != nil {
		return "", err
	}

	casos, err := c.container.SetTxtParseService.ProcessSetTxtFile(certification.SetSiiBase64)
	if err != nil {
		return "", err
	}

	parsedJSON, err := json.MarshalIndent(casos, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal parsed set txt: %w", err)
	}

	fmt.Println(string(parsedJSON))
	c.emitEventAsync(certificationID, "set_txt_parsed", "Archivo SET parseado exitosamente")

	casosByNumber := make(map[string]domain_set_txt_parse.CasoCertificacion, len(casos))
	for _, caso := range casos {
		casosByNumber[caso.Numero] = caso
	}

	folioAllocator := newNumerationAllocator(certification.Numerations)
	caseCAFByNumber := make(map[string]string, len(casos))
	for i := range casos {
		documentType, ok := mapCaseToDocumentType(casos[i].Documento)
		if !ok {
			continue
		}

		folio, err := folioAllocator.Allocate(documentType)
		if err != nil {
			slog.Error("failed to allocate folio", "caseNumber", casos[i].Numero, "documentType", documentType, "err", err)
			c.emitEventAsync(certificationID, "folio_allocation_error", fmt.Sprintf("Sin folios disponibles para caso %s (tipo %s)", casos[i].Numero, documentType))
			continue
		}
		casos[i].Folio = folio
		casosByNumber[casos[i].Numero] = casos[i]

		cafBase64, err := findCAFBase64(certification.Numerations, documentType, folio)
		if err != nil {
			slog.Error("failed to find caf for case", "caseNumber", casos[i].Numero, "documentType", documentType, "folio", folio, "err", err)
			c.emitEventAsync(certificationID, "caf_not_found", fmt.Sprintf("CAF no encontrado para caso %s (tipo %s, folio %d)", casos[i].Numero, documentType, folio))
			continue
		}
		caseCAFByNumber[casos[i].Numero] = cafBase64
	}

	signedDocuments := make([]helpers_sii.SignedDTEForEnvio, 0, len(casos))
	salesBookByDocType := make(map[int]*salesBookTotals)

	// Procesar casos y generar DTEs
	for _, caso := range casos {
		caso = enrichCaseWithReferenceItems(caso, casosByNumber)
		if caso.Folio == 0 {
			c.emitEventAsync(certificationID, "dte_build_error", fmt.Sprintf("Caso %s sin folio asignado", caso.Numero))
			continue
		}
		cafBase64, ok := caseCAFByNumber[caso.Numero]
		if !ok {
			c.emitEventAsync(certificationID, "caf_not_found", fmt.Sprintf("CAF no encontrado para caso %s", caso.Numero))
			continue
		}

		switch caso.Documento {
		case "FACTURA ELECTRONICA":
			dte, err := c.container.SiiService.BuildDte33(caso, *certification)
			if err != nil {
				slog.Error("failed to build DTE 33", "caseNumber", caso.Numero, "err", err)
				c.emitEventAsync(certificationID, "dte_build_error", fmt.Sprintf("Error procesando caso %s: %v", caso.Numero, err))
				continue
			}

			slog.Info("DTE 33 built successfully", "caseNumber", caso.Numero)
			c.emitEventAsync(certificationID, "dte_built", fmt.Sprintf("DTE 33 generado para caso %s", caso.Numero))
			addSalesBookTotals(
				salesBookByDocType,
				dte.Encabezado.IdDoc.TipoDTE,
				dte.Encabezado.Totales.MntExe,
				dte.Encabezado.Totales.MntNeto,
				dte.Encabezado.Totales.IVA,
				dte.Encabezado.Totales.MntTotal,
			)

			signed, err := buildSignedDTE33(dte, cafBase64, *certification)
			if err != nil {
				slog.Error("failed to sign DTE 33", "caseNumber", caso.Numero, "err", err)
				c.emitEventAsync(certificationID, "dte_sign_error", fmt.Sprintf("Error firmando caso %s: %v", caso.Numero, err))
				continue
			}
			c.emitEventAsync(certificationID, "dte_signed", fmt.Sprintf("DTE 33 firmado para caso %s", caso.Numero))
			signedDocuments = append(signedDocuments, signed)
		case "FACTURA NO AFECTA O EXENTA ELECTRONICA":
			dte, err := c.container.SiiService.BuildDte34(caso, *certification)
			if err != nil {
				slog.Error("failed to build DTE 34", "caseNumber", caso.Numero, "err", err)
				c.emitEventAsync(certificationID, "dte_build_error", fmt.Sprintf("Error procesando caso %s: %v", caso.Numero, err))
				continue
			}

			slog.Info("DTE 34 built successfully", "caseNumber", caso.Numero)
			c.emitEventAsync(certificationID, "dte_built", fmt.Sprintf("DTE 34 generado para caso %s", caso.Numero))
			addSalesBookTotals(
				salesBookByDocType,
				dte.Encabezado.IdDoc.TipoDTE,
				dte.Encabezado.Totales.MntExe,
				dte.Encabezado.Totales.MntNeto,
				dte.Encabezado.Totales.IVA,
				dte.Encabezado.Totales.MntTotal,
			)

			signed, err := buildSignedDTE34(dte, cafBase64, *certification)
			if err != nil {
				slog.Error("failed to sign DTE 34", "caseNumber", caso.Numero, "err", err)
				c.emitEventAsync(certificationID, "dte_sign_error", fmt.Sprintf("Error firmando caso %s: %v", caso.Numero, err))
				continue
			}
			c.emitEventAsync(certificationID, "dte_signed", fmt.Sprintf("DTE 34 firmado para caso %s", caso.Numero))
			signedDocuments = append(signedDocuments, signed)
		case "NOTA DE CREDITO ELECTRONICA":
			dte, err := c.container.SiiService.BuildDte61(caso, *certification)
			if err != nil {
				slog.Error("failed to build DTE 61", "caseNumber", caso.Numero, "err", err)
				c.emitEventAsync(certificationID, "dte_build_error", fmt.Sprintf("Error procesando caso %s: %v", caso.Numero, err))
				continue
			}

			slog.Info("DTE 61 built successfully", "caseNumber", caso.Numero)
			c.emitEventAsync(certificationID, "dte_built", fmt.Sprintf("DTE 61 generado para caso %s", caso.Numero))
			addSalesBookTotals(
				salesBookByDocType,
				dte.Encabezado.IdDoc.TipoDTE,
				dte.Encabezado.Totales.MntExe,
				dte.Encabezado.Totales.MntNeto,
				dte.Encabezado.Totales.IVA,
				dte.Encabezado.Totales.MntTotal,
			)

			signed, err := buildSignedDTE61(dte, cafBase64, *certification)
			if err != nil {
				slog.Error("failed to sign DTE 61", "caseNumber", caso.Numero, "err", err)
				c.emitEventAsync(certificationID, "dte_sign_error", fmt.Sprintf("Error firmando caso %s: %v", caso.Numero, err))
				continue
			}
			c.emitEventAsync(certificationID, "dte_signed", fmt.Sprintf("DTE 61 firmado para caso %s", caso.Numero))
			signedDocuments = append(signedDocuments, signed)
		case "NOTA DE DEBITO ELECTRONICA":
			dte, err := c.container.SiiService.BuildDte56(caso, *certification)
			if err != nil {
				slog.Error("failed to build DTE 56", "caseNumber", caso.Numero, "err", err)
				c.emitEventAsync(certificationID, "dte_build_error", fmt.Sprintf("Error procesando caso %s: %v", caso.Numero, err))
				continue
			}

			slog.Info("DTE 56 built successfully", "caseNumber", caso.Numero)
			c.emitEventAsync(certificationID, "dte_built", fmt.Sprintf("DTE 56 generado para caso %s", caso.Numero))
			addSalesBookTotals(
				salesBookByDocType,
				dte.Encabezado.IdDoc.TipoDTE,
				dte.Encabezado.Totales.MntExe,
				dte.Encabezado.Totales.MntNeto,
				dte.Encabezado.Totales.IVA,
				dte.Encabezado.Totales.MntTotal,
			)

			signed, err := buildSignedDTE56(dte, cafBase64, *certification)
			if err != nil {
				slog.Error("failed to sign DTE 56", "caseNumber", caso.Numero, "err", err)
				c.emitEventAsync(certificationID, "dte_sign_error", fmt.Sprintf("Error firmando caso %s: %v", caso.Numero, err))
				continue
			}
			c.emitEventAsync(certificationID, "dte_signed", fmt.Sprintf("DTE 56 firmado para caso %s", caso.Numero))
			signedDocuments = append(signedDocuments, signed)
		}
	}

	if err := c.container.CertificationService.UpdateNumerations(ctx, certificationID, folioAllocator.Numerations()); err != nil {
		return "", fmt.Errorf("update certification numerations: %w", err)
	}

	if len(signedDocuments) == 0 {
		return "", fmt.Errorf("no signed documents generated for certification %s", certificationID)
	}

	envioXML, err := helpers_sii.BuildAndSignEnvioDTEFromSignedDocuments(signedDocuments, domain_sii.RutReceptorSII, *certification)
	if err != nil {
		return "", fmt.Errorf("build and sign envio dte: %w", err)
	}
	if err := validateEnvioCaratulaSummary(envioXML); err != nil {
		c.emitEventAsync(certificationID, "envio_invalid_summary", fmt.Sprintf("Caratula/SubTotDTE inválida: %v", err))
		return "", fmt.Errorf("validate envio caratula summary: %w", err)
	}

	outputPath, err := saveEnvioXMLFile(certificationID, envioXML)
	if err != nil {
		return "", fmt.Errorf("save envio dte xml: %w", err)
	}
	slog.Info("EnvioDTE generated", "certificationId", certificationID, "path", outputPath)
	c.emitEventAsync(certificationID, "envio_generated", "EnvioDTE generado con todos los documentos firmados")

	envSII := "certification"
	rutLegalAgent, err := helpers_sii.GetRutLegalAgentFromCertificate(certification.CertificadoBase64, certification.ClaveCertificado)
	if err != nil {
		c.emitEventAsync(certificationID, "rut_legal_agent_error", fmt.Sprintf("Error obteniendo RUT representante legal: %v", err))
		return "", fmt.Errorf("get rut legal agent from certificate: %w", err)
	}

	salesBookPeriod := nextSalesBookPeriod(certification.SalesBookPeriod, certification.SalesBookTrackID)
	slog.Info("book flow", "book", "sales", "stage", "build_start", "certificationId", certificationID, "period", salesBookPeriod)
	salesBookXML, err := buildSalesBookXML(*certification, rutLegalAgent, salesBookPeriod, salesBookByDocType)
	if err != nil {
		slog.Error("book flow", "book", "sales", "stage", "build_error", "certificationId", certificationID, "period", salesBookPeriod, "err", err)
		c.emitEventAsync(certificationID, "sales_book_error", fmt.Sprintf("Error generando libro de ventas: %v", err))
		return "", fmt.Errorf("build sales book xml: %w", err)
	}

	salesBookPath, err := saveSalesBookXMLFile(certificationID, salesBookXML)
	if err != nil {
		slog.Error("book flow", "book", "sales", "stage", "save_error", "certificationId", certificationID, "period", salesBookPeriod, "err", err)
		c.emitEventAsync(certificationID, "sales_book_error", fmt.Sprintf("Error guardando libro de ventas: %v", err))
		return "", fmt.Errorf("save sales book xml: %w", err)
	}
	slog.Info("book flow", "book", "sales", "stage", "saved", "certificationId", certificationID, "period", salesBookPeriod, "path", salesBookPath)
	c.emitEventAsync(certificationID, "sales_book_generated", fmt.Sprintf("Libro de ventas generado: %s", salesBookPath))

	purchaseBookEntries, err := services_set_txt_parse.ParsePurchaseBookTXTFile(certification.SetSiiBase64)
	if err != nil {
		c.emitEventAsync(certificationID, "purchase_book_error", fmt.Sprintf("Error parseando libro de compras: %v", err))
		return "", fmt.Errorf("parse purchase book from set txt: %w", err)
	}
	if err := c.container.CertificationService.UpdateParsedPayloads(ctx, certificationID, casos, purchaseBookEntries); err != nil {
		return "", fmt.Errorf("update certification parsed payloads: %w", err)
	}
	c.emitEventAsync(certificationID, "parsed_payloads_saved", fmt.Sprintf("JSON parseados guardados. Casos=%d Compras=%d", len(casos), len(purchaseBookEntries)))

	purchaseBookXMLPath := ""
	purchaseBookXMLR2Key := ""
	purchaseBookXMLR2URL := ""
	purchaseBookPeriod := nextPurchaseBookPeriod(certification.PurchaseBookPeriod, certification.PurchaseBookTrackID)
	if len(purchaseBookEntries) > 0 {
		slog.Info("book flow", "book", "purchase", "stage", "build_start", "certificationId", certificationID, "period", purchaseBookPeriod, "entries", len(purchaseBookEntries))
		c.emitEventAsync(certificationID, "purchase_book_caratula_data", fmt.Sprintf("Caratula Libro Compras: RutEmisorLibro=%s RutEnvia=%s Periodo=%s TipoLibro=ESPECIAL TipoEnvio=TOTAL", helpers_sii.FormatRut(certification.RutEmisor), helpers_sii.FormatRut(rutLegalAgent), purchaseBookPeriod))

		purchaseBookXMLSigned, err := buildAndSignPurchaseBookXML(*certification, rutLegalAgent, purchaseBookPeriod, purchaseBookEntries)
		if err != nil {
			slog.Error("book flow", "book", "purchase", "stage", "xml_build_sign_error", "certificationId", certificationID, "period", purchaseBookPeriod, "err", err)
			c.emitEventAsync(certificationID, "purchase_book_error", fmt.Sprintf("Error generando/fimando XML libro de compras: %v", err))
			return "", fmt.Errorf("build and sign purchase book xml: %w", err)
		}
		purchaseBookXMLPath, err = savePurchaseBookXMLFile(certificationID, purchaseBookXMLSigned)
		if err != nil {
			slog.Error("book flow", "book", "purchase", "stage", "xml_save_error", "certificationId", certificationID, "period", purchaseBookPeriod, "err", err)
			c.emitEventAsync(certificationID, "purchase_book_error", fmt.Sprintf("Error guardando XML libro de compras: %v", err))
			return "", fmt.Errorf("save purchase book xml: %w", err)
		}
		slog.Info("book flow", "book", "purchase", "stage", "xml_saved", "certificationId", certificationID, "period", purchaseBookPeriod, "path", purchaseBookXMLPath)
		c.emitEventAsync(certificationID, "purchase_book_xml_generated", fmt.Sprintf("Libro de compras XML firmado (simple) generado: %s", purchaseBookXMLPath))
	} else {
		slog.Info("book flow", "book", "purchase", "stage", "skipped", "certificationId", certificationID, "reason", "no_entries")
		c.emitEventAsync(certificationID, "purchase_book_skipped", "Set sin sección de libro de compras, se omite XML de compras")
	}

	envioR2Key := buildXMLArtifactKey(certificationID, outputPath)
	salesBookR2Key := buildXMLArtifactKey(certificationID, salesBookPath)

	if err := uploadFileToR2(ctx, c.container.R2, outputPath, envioR2Key, "application/xml; charset=ISO-8859-1"); err != nil {
		c.emitEventAsync(certificationID, "xml_r2_upload_error", fmt.Sprintf("Error subiendo EnvioDTE a R2: %v", err))
		return "", fmt.Errorf("upload envio xml to r2: %w", err)
	}
	if err := uploadFileToR2(ctx, c.container.R2, salesBookPath, salesBookR2Key, "application/xml; charset=ISO-8859-1"); err != nil {
		c.emitEventAsync(certificationID, "xml_r2_upload_error", fmt.Sprintf("Error subiendo libro de ventas a R2: %v", err))
		return "", fmt.Errorf("upload sales book xml to r2: %w", err)
	}
	if purchaseBookXMLPath != "" {
		purchaseBookXMLR2Key = buildXMLArtifactKey(certificationID, purchaseBookXMLPath)
		if err := uploadFileToR2(ctx, c.container.R2, purchaseBookXMLPath, purchaseBookXMLR2Key, "application/xml; charset=ISO-8859-1"); err != nil {
			c.emitEventAsync(certificationID, "purchase_book_r2_upload_error", fmt.Sprintf("Error subiendo XML libro de compras a R2: %v", err))
			return "", fmt.Errorf("upload purchase book xml to r2: %w", err)
		}
	}

	envioR2URL := c.container.Config.PublicXMLURL(envioR2Key)
	salesBookR2URL := c.container.Config.PublicXMLURL(salesBookR2Key)
	if purchaseBookXMLR2Key != "" {
		purchaseBookXMLR2URL = c.container.Config.PublicXMLURL(purchaseBookXMLR2Key)
	}
	if err := c.container.CertificationService.UpdateXMLArtifacts(ctx, certificationID, envioR2Key, envioR2URL, salesBookR2Key, salesBookR2URL); err != nil {
		return "", fmt.Errorf("update certification xml artifacts: %w", err)
	}
	if purchaseBookXMLR2Key != "" {
		if err := c.container.CertificationService.UpdatePurchaseBookXMLArtifact(ctx, certificationID, purchaseBookXMLR2Key, purchaseBookXMLR2URL); err != nil {
			return "", fmt.Errorf("update certification purchase book xml artifact: %w", err)
		}
	}
	if purchaseBookXMLR2Key != "" {
		c.emitEventAsync(certificationID, "xml_r2_uploaded", fmt.Sprintf("Artefactos subidos a R2. Envio=%s LibroVentas=%s LibroComprasXML=%s", envioR2Key, salesBookR2Key, purchaseBookXMLR2Key))
	} else {
		c.emitEventAsync(certificationID, "xml_r2_uploaded", fmt.Sprintf("Artefactos subidos a R2. Envio=%s LibroVentas=%s", envioR2Key, salesBookR2Key))
	}

	token, err := helpers_sii.GetSIIToken(certification.CertificadoBase64, certification.ClaveCertificado, envSII, c.container.Config.ShouldUseInsecureTLS(envSII))
	if err != nil {
		c.emitEventAsync(certificationID, "sii_token_error", fmt.Sprintf("Error obteniendo token SII: %v", err))
		return "", fmt.Errorf("get sii token: %w", err)
	}

	extraParams := helpers_sii.SetExtraParams(certification.RutEmisor, rutLegalAgent)
	c.emitEventAsync(certificationID, "sii_upload_started", "Enviando EnvioDTE al SII")
	uploadResponse, err := uploadEnvioToSIIWithRetry(extraParams, outputPath, token, envSII, c.container.Config.ShouldUseInsecureTLS(envSII))
	if err != nil {
		c.emitEventAsync(certificationID, "sii_upload_error", fmt.Sprintf("Error enviando EnvioDTE al SII: %v", err))
		return "", fmt.Errorf("upload envio dte to sii: %w", err)
	}

	siiResponse := helpers_sii.GetResponseDataFromSIIResponse(string(uploadResponse))
	if siiResponse.Fault != nil {
		c.emitEventAsync(certificationID, "sii_response_error", fmt.Sprintf("Respuesta SII con error: %s", siiResponse.Fault.Message))
		return "", fmt.Errorf("sii response fault: %s", siiResponse.Fault.Message)
	}
	if strings.TrimSpace(siiResponse.TrackID) == "" {
		c.emitEventAsync(certificationID, "sii_trackid_missing", "Respuesta SII sin TrackID")
		return "", fmt.Errorf("sii response without trackId")
	}

	trackReceivedAt := resolveTrackReceivedAt(siiResponse.ReceptionDate)
	if err := c.container.CertificationService.UpdateTrackInfo(ctx, certificationID, siiResponse.TrackID, trackReceivedAt); err != nil {
		return "", fmt.Errorf("update certification track info: %w", err)
	}
	c.emitEventAsync(certificationID, "sii_upload_success", fmt.Sprintf("EnvioDTE enviado al SII. TrackID: %s Fecha: %s", siiResponse.TrackID, trackReceivedAt))
	c.emitEventAsync(certificationID, "sii_status_waiting", fmt.Sprintf("Esperando 30s antes de consultar estado SII para trackId %s", siiResponse.TrackID))

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(30 * time.Second):
	}
	c.emitEventAsync(certificationID, "sii_status_query_started", fmt.Sprintf("Consultando estado SII para trackId %s", siiResponse.TrackID))

	uploadStatusRaw, err := helpers_sii.QueryUploadStatus(certification.RutEmisor, siiResponse.TrackID, token, envSII, c.container.Config.ShouldUseInsecureTLS(envSII))
	if err != nil {
		c.emitEventAsync(certificationID, "sii_status_query_error", fmt.Sprintf("Error consultando estado por trackId %s: %v", siiResponse.TrackID, err))
		return certification.ID.Hex(), nil
	}

	uploadStatus, uploadSummary := helpers_sii.ParseQueryUploadStatus(uploadStatusRaw)
	c.emitEventAsync(certificationID, "sii_status_response", fmt.Sprintf("Respuesta de estado SII para trackId %s: %s", siiResponse.TrackID, uploadSummary))
	checkedAt := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	if err := c.container.CertificationService.UpdateUploadStatus(ctx, certificationID, uploadStatus, checkedAt); err != nil {
		return "", fmt.Errorf("update certification upload status: %w", err)
	}
	c.emitEventAsync(certificationID, "sii_status_checked", fmt.Sprintf("Estado consulta trackId %s: %s", siiResponse.TrackID, uploadSummary))

	c.emitEventAsync(certificationID, "sales_book_upload_started", "Enviando Libro de Ventas al SII")
	slog.Info("book flow", "book", "sales", "stage", "upload_start", "certificationId", certificationID, "period", salesBookPeriod, "path", salesBookPath)
	salesBookUploadResponse, err := uploadEnvioToSIIWithRetry(extraParams, salesBookPath, token, envSII, c.container.Config.ShouldUseInsecureTLS(envSII))
	if err != nil {
		slog.Error("book flow", "book", "sales", "stage", "upload_error", "certificationId", certificationID, "period", salesBookPeriod, "err", err)
		c.emitEventAsync(certificationID, "sales_book_upload_error", fmt.Sprintf("Error enviando Libro de Ventas al SII: %v", err))
		return "", fmt.Errorf("upload sales book to sii: %w", err)
	}

	salesBookSIIResponse := helpers_sii.GetResponseDataFromSIIResponse(string(salesBookUploadResponse))
	if salesBookSIIResponse.Fault != nil {
		slog.Error("book flow", "book", "sales", "stage", "upload_fault", "certificationId", certificationID, "period", salesBookPeriod, "fault", salesBookSIIResponse.Fault.Message)
		c.emitEventAsync(certificationID, "sales_book_response_error", fmt.Sprintf("Respuesta SII libro con error: %s", salesBookSIIResponse.Fault.Message))
		return "", fmt.Errorf("sales book sii response fault: %s", salesBookSIIResponse.Fault.Message)
	}
	if strings.TrimSpace(salesBookSIIResponse.TrackID) == "" {
		c.emitEventAsync(certificationID, "sales_book_trackid_missing", "Respuesta SII libro sin TrackID")
		return "", fmt.Errorf("sales book sii response without trackId")
	}

	salesBookTrackReceivedAt := resolveTrackReceivedAt(salesBookSIIResponse.ReceptionDate)
	if err := c.container.CertificationService.UpdateSalesBookTrackInfo(ctx, certificationID, salesBookSIIResponse.TrackID, salesBookTrackReceivedAt, salesBookPeriod); err != nil {
		return "", fmt.Errorf("update certification sales book track info: %w", err)
	}
	if err := c.container.CertificationService.UpdateSalesBookUploadStatusForTrack(ctx, certificationID, salesBookSIIResponse.TrackID, "PENDING", time.Now().UTC().Format("2006-01-02T15:04:05.000Z")); err != nil {
		return "", fmt.Errorf("set sales book status pending: %w", err)
	}
	c.emitEventAsync(certificationID, "sales_book_upload_success", fmt.Sprintf("Libro de Ventas enviado al SII. TrackID: %s Fecha: %s Periodo: %s", salesBookSIIResponse.TrackID, salesBookTrackReceivedAt, salesBookPeriod))
	slog.Info("book flow", "book", "sales", "stage", "upload_success", "certificationId", certificationID, "period", salesBookPeriod, "trackId", salesBookSIIResponse.TrackID)
	c.emitEventAsync(certificationID, "sales_book_status_waiting", fmt.Sprintf("Esperando 30s antes de consultar estado del libro para trackId %s", salesBookSIIResponse.TrackID))

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(30 * time.Second):
	}
	c.emitEventAsync(certificationID, "sales_book_status_query_started", fmt.Sprintf("Consultando estado del libro para trackId %s", salesBookSIIResponse.TrackID))
	slog.Info("book flow", "book", "sales", "stage", "status_query", "certificationId", certificationID, "period", salesBookPeriod, "trackId", salesBookSIIResponse.TrackID)

	salesBookStatusRaw, err := helpers_sii.QueryUploadStatus(certification.RutEmisor, salesBookSIIResponse.TrackID, token, envSII, c.container.Config.ShouldUseInsecureTLS(envSII))
	if err != nil {
		_ = c.container.CertificationService.UpdateSalesBookUploadStatusForTrack(ctx, certificationID, salesBookSIIResponse.TrackID, "QUERY_ERROR", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
		c.emitEventAsync(certificationID, "sales_book_status_query_error", fmt.Sprintf("Error consultando estado del libro trackId %s: %v", salesBookSIIResponse.TrackID, err))
	} else {
		salesBookStatus, salesBookStatusSummary := helpers_sii.ParseQueryUploadStatus(salesBookStatusRaw)
		c.emitEventAsync(certificationID, "sales_book_status_response", fmt.Sprintf("Respuesta estado libro trackId %s: %s", salesBookSIIResponse.TrackID, salesBookStatusSummary))
		salesBookCheckedAt := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
		if err := c.container.CertificationService.UpdateSalesBookUploadStatusForTrack(ctx, certificationID, salesBookSIIResponse.TrackID, salesBookStatus, salesBookCheckedAt); err != nil {
			return "", fmt.Errorf("update certification sales book upload status: %w", err)
		}
		c.emitEventAsync(certificationID, "sales_book_status_checked", fmt.Sprintf("Estado libro trackId %s: %s", salesBookSIIResponse.TrackID, salesBookStatusSummary))
	}

	if purchaseBookXMLPath != "" {
		c.emitEventAsync(certificationID, "purchase_book_upload_started", "Enviando Libro de Compras al SII")
		slog.Info("book flow", "book", "purchase", "stage", "upload_start", "certificationId", certificationID, "period", purchaseBookPeriod, "path", purchaseBookXMLPath)
		purchaseBookUploadResponse, err := uploadEnvioToSIIWithRetry(extraParams, purchaseBookXMLPath, token, envSII, c.container.Config.ShouldUseInsecureTLS(envSII))
		if err != nil {
			slog.Error("book flow", "book", "purchase", "stage", "upload_error", "certificationId", certificationID, "period", purchaseBookPeriod, "err", err)
			c.emitEventAsync(certificationID, "purchase_book_upload_error", fmt.Sprintf("Error enviando Libro de Compras al SII: %v", err))
			return "", fmt.Errorf("upload purchase book to sii: %w", err)
		}

		purchaseBookSIIResponse := helpers_sii.GetResponseDataFromSIIResponse(string(purchaseBookUploadResponse))
		if purchaseBookSIIResponse.Fault != nil {
			slog.Error("book flow", "book", "purchase", "stage", "upload_fault", "certificationId", certificationID, "period", purchaseBookPeriod, "fault", purchaseBookSIIResponse.Fault.Message)
			c.emitEventAsync(certificationID, "purchase_book_response_error", fmt.Sprintf("Respuesta SII libro compras con error: %s", purchaseBookSIIResponse.Fault.Message))
			return "", fmt.Errorf("purchase book sii response fault: %s", purchaseBookSIIResponse.Fault.Message)
		}
		if strings.TrimSpace(purchaseBookSIIResponse.TrackID) == "" {
			c.emitEventAsync(certificationID, "purchase_book_trackid_missing", "Respuesta SII libro compras sin TrackID")
			return "", fmt.Errorf("purchase book sii response without trackId")
		}

		purchaseBookTrackReceivedAt := resolveTrackReceivedAt(purchaseBookSIIResponse.ReceptionDate)
		if err := c.container.CertificationService.UpdatePurchaseBookTrackInfo(ctx, certificationID, purchaseBookSIIResponse.TrackID, purchaseBookTrackReceivedAt, purchaseBookPeriod); err != nil {
			return "", fmt.Errorf("update certification purchase book track info: %w", err)
		}
		if err := c.container.CertificationService.UpdatePurchaseBookUploadStatus(ctx, certificationID, "PENDING", time.Now().UTC().Format("2006-01-02T15:04:05.000Z")); err != nil {
			return "", fmt.Errorf("set purchase book status pending: %w", err)
		}
		c.emitEventAsync(certificationID, "purchase_book_upload_success", fmt.Sprintf("Libro de Compras enviado al SII. TrackID: %s Fecha: %s Periodo: %s", purchaseBookSIIResponse.TrackID, purchaseBookTrackReceivedAt, purchaseBookPeriod))
		slog.Info("book flow", "book", "purchase", "stage", "upload_success", "certificationId", certificationID, "period", purchaseBookPeriod, "trackId", purchaseBookSIIResponse.TrackID)
		c.emitEventAsync(certificationID, "purchase_book_status_waiting", fmt.Sprintf("Esperando 30s antes de consultar estado del libro de compras para trackId %s", purchaseBookSIIResponse.TrackID))

		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(30 * time.Second):
		}
		c.emitEventAsync(certificationID, "purchase_book_status_query_started", fmt.Sprintf("Consultando estado del libro de compras para trackId %s", purchaseBookSIIResponse.TrackID))
		slog.Info("book flow", "book", "purchase", "stage", "status_query", "certificationId", certificationID, "period", purchaseBookPeriod, "trackId", purchaseBookSIIResponse.TrackID)

		purchaseBookStatusRaw, err := helpers_sii.QueryUploadStatus(certification.RutEmisor, purchaseBookSIIResponse.TrackID, token, envSII, c.container.Config.ShouldUseInsecureTLS(envSII))
		if err != nil {
			_ = c.container.CertificationService.UpdatePurchaseBookUploadStatus(ctx, certificationID, "QUERY_ERROR", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
			c.emitEventAsync(certificationID, "purchase_book_status_query_error", fmt.Sprintf("Error consultando estado del libro de compras trackId %s: %v", purchaseBookSIIResponse.TrackID, err))
		} else {
			purchaseBookStatus, purchaseBookStatusSummary := helpers_sii.ParseQueryUploadStatus(purchaseBookStatusRaw)
			c.emitEventAsync(certificationID, "purchase_book_status_response", fmt.Sprintf("Respuesta estado libro compras trackId %s: %s", purchaseBookSIIResponse.TrackID, purchaseBookStatusSummary))
			purchaseBookCheckedAt := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
			if err := c.container.CertificationService.UpdatePurchaseBookUploadStatus(ctx, certificationID, purchaseBookStatus, purchaseBookCheckedAt); err != nil {
				return "", fmt.Errorf("update certification purchase book upload status: %w", err)
			}
			c.emitEventAsync(certificationID, "purchase_book_status_checked", fmt.Sprintf("Estado libro compras trackId %s: %s", purchaseBookSIIResponse.TrackID, purchaseBookStatusSummary))
		}
	}

	stage2Certification, err := c.container.CertificationService.FindByID(ctx, certificationID)
	if err != nil {
		return "", fmt.Errorf("reload certification before stage 2: %w", err)
	}
	if err := c.generateEtapa2Documents(ctx, certificationID, *stage2Certification, extraParams, token, envSII); err != nil {
		c.emitEventAsync(certificationID, "stage_2_error", fmt.Sprintf("Error generando documentos etapa 2: %v", err))
		return "", fmt.Errorf("generate stage 2 documents: %w", err)
	}

	if strings.TrimSpace(stage2Certification.ExhangeDteBase64) != "" {
		if err := c.generateEtapa3Documents(certificationID, *stage2Certification); err != nil {
			c.emitEventAsync(certificationID, "stage_3_error", fmt.Sprintf("Error generando documentos etapa 3: %v", err))
			return "", fmt.Errorf("generate stage 3 documents: %w", err)
		}
	}

	if err := c.container.CertificationService.UpdateProcessingStatus(ctx, certificationID, "finish"); err != nil {
		return "", fmt.Errorf("update certification processing status finish: %w", err)
	}
	c.emitEventAsync(certificationID, "processing_finished", "Procesamiento finalizado correctamente")

	return certification.ID.Hex(), nil
}

func (c *DocumentController) generateEtapa2Documents(
	ctx context.Context,
	certificationID string,
	certification domain_certification.Certification,
	extraParams map[string]string,
	token string,
	envSII string,
) error {
	templates, err := loadEtapa2TemplateDocuments()
	if err != nil {
		return err
	}
	if len(templates) == 0 {
		return errors.New("stage 2 template is empty")
	}

	signedDocuments := make([]helpers_sii.SignedDTEForEnvio, 0, len(templates))
	signedByType := make(map[int]string, len(templates))
	allocatedFoliosByType := make(map[int]int, len(templates))
	folioAllocator := newNumerationAllocator(certification.Numerations)
	now := time.Now()
	for _, template := range templates {
		documentType := strconv.Itoa(template.Encabezado.IdDoc.TipoDTE)
		folio, err := folioAllocator.Allocate(documentType)
		if err != nil {
			return fmt.Errorf("allocate folio for stage 2 dte type %s: %w", documentType, err)
		}
		allocatedFoliosByType[template.Encabezado.IdDoc.TipoDTE] = folio

		caso, err := buildEtapa2Case(template, folio, allocatedFoliosByType)
		if err != nil {
			return err
		}

		cafBase64, err := findCAFBase64(certification.Numerations, documentType, folio)
		if err != nil {
			return fmt.Errorf("find caf for stage 2 doc type %s folio %d: %w", documentType, folio, err)
		}

		switch template.Encabezado.IdDoc.TipoDTE {
		case 33:
			dte, err := c.container.SiiService.BuildDte33(caso, certification)
			if err != nil {
				return fmt.Errorf("build stage 2 DTE 33 folio %d: %w", folio, err)
			}
			dte.Referencia = nil
			signed, err := buildSignedDTE33(dte, cafBase64, certification)
			if err != nil {
				return fmt.Errorf("sign stage 2 DTE 33 folio %d: %w", folio, err)
			}
			signedDocuments = append(signedDocuments, signed)
			signedByType[33] = signed.XML
		case 61:
			dte, err := c.container.SiiService.BuildDte61(caso, certification)
			if err != nil {
				return fmt.Errorf("build stage 2 DTE 61 folio %d: %w", folio, err)
			}
			if template.Referencia == nil {
				return fmt.Errorf("stage 2 DTE 61 folio %d without reference", folio)
			}
			refType, ok := expectedStage2ReferenceType(template.Encabezado.IdDoc.TipoDTE)
			if !ok {
				return fmt.Errorf("unsupported stage 2 reference type for dte %d", template.Encabezado.IdDoc.TipoDTE)
			}
			dte.Referencia = []domain_sii.Referencia{{
				NroLinRef: 1,
				TpoDocRef: strconv.Itoa(refType),
				FolioRef:  strconv.Itoa(caso.ReferenciaFolio),
				FchRef:    now.Format("2006-01-02"),
				CodRef:    template.Referencia.CodRef,
				RazonRef:  strings.TrimSpace(template.Referencia.RazonRef),
			}}
			signed, err := buildSignedDTE61(dte, cafBase64, certification)
			if err != nil {
				return fmt.Errorf("sign stage 2 DTE 61 folio %d: %w", folio, err)
			}
			signedDocuments = append(signedDocuments, signed)
			signedByType[61] = signed.XML
		case 56:
			dte, err := c.container.SiiService.BuildDte56(caso, certification)
			if err != nil {
				return fmt.Errorf("build stage 2 DTE 56 folio %d: %w", folio, err)
			}
			if template.Referencia == nil {
				return fmt.Errorf("stage 2 DTE 56 folio %d without reference", folio)
			}
			refType, ok := expectedStage2ReferenceType(template.Encabezado.IdDoc.TipoDTE)
			if !ok {
				return fmt.Errorf("unsupported stage 2 reference type for dte %d", template.Encabezado.IdDoc.TipoDTE)
			}
			dte.Referencia = []domain_sii.Referencia{{
				NroLinRef: 1,
				TpoDocRef: strconv.Itoa(refType),
				FolioRef:  strconv.Itoa(caso.ReferenciaFolio),
				FchRef:    now.Format("2006-01-02"),
				CodRef:    template.Referencia.CodRef,
				RazonRef:  strings.TrimSpace(template.Referencia.RazonRef),
			}}
			signed, err := buildSignedDTE56(dte, cafBase64, certification)
			if err != nil {
				return fmt.Errorf("sign stage 2 DTE 56 folio %d: %w", folio, err)
			}
			signedDocuments = append(signedDocuments, signed)
			signedByType[56] = signed.XML
		default:
			return fmt.Errorf("unsupported stage 2 DTE type: %d", template.Encabezado.IdDoc.TipoDTE)
		}
	}
	if err := c.container.CertificationService.UpdateNumerations(ctx, certificationID, folioAllocator.Numerations()); err != nil {
		return fmt.Errorf("update certification numerations for stage 2: %w", err)
	}

	envioXML, err := helpers_sii.BuildAndSignEnvioDTEFromSignedDocuments(signedDocuments, domain_sii.RutReceptorSII, certification)
	if err != nil {
		return fmt.Errorf("build and sign stage 2 envio dte: %w", err)
	}
	if err := validateEnvioCaratulaSummary(envioXML); err != nil {
		return fmt.Errorf("validate stage 2 envio caratula summary: %w", err)
	}

	stage2Path, err := saveEtapa2EnvioXMLFile(certificationID, envioXML)
	if err != nil {
		return fmt.Errorf("save stage 2 envio xml: %w", err)
	}

	stage2EnvioR2Key := buildXMLArtifactKey(certificationID, stage2Path)
	if err := uploadFileToR2(ctx, c.container.R2, stage2Path, stage2EnvioR2Key, "application/xml; charset=ISO-8859-1"); err != nil {
		return fmt.Errorf("upload stage 2 envio xml to r2: %w", err)
	}

	folio33 := allocatedFoliosByType[33]
	folio61 := allocatedFoliosByType[61]
	folio56 := allocatedFoliosByType[56]
	if folio33 <= 0 || folio61 <= 0 || folio56 <= 0 {
		return errors.New("stage 2 folios are invalid")
	}
	if strings.TrimSpace(signedByType[33]) == "" || strings.TrimSpace(signedByType[61]) == "" || strings.TrimSpace(signedByType[56]) == "" {
		return errors.New("stage 2 signed dte xml is incomplete")
	}

	dte33Path, err := saveEtapa2DTEXMLFile(certificationID, 33, folio33, signedByType[33])
	if err != nil {
		return fmt.Errorf("save stage 2 dte 33 xml: %w", err)
	}
	dte61Path, err := saveEtapa2DTEXMLFile(certificationID, 61, folio61, signedByType[61])
	if err != nil {
		return fmt.Errorf("save stage 2 dte 61 xml: %w", err)
	}
	dte56Path, err := saveEtapa2DTEXMLFile(certificationID, 56, folio56, signedByType[56])
	if err != nil {
		return fmt.Errorf("save stage 2 dte 56 xml: %w", err)
	}

	dte33R2Key := buildXMLArtifactKey(certificationID, dte33Path)
	dte61R2Key := buildXMLArtifactKey(certificationID, dte61Path)
	dte56R2Key := buildXMLArtifactKey(certificationID, dte56Path)

	if err := uploadFileToR2(ctx, c.container.R2, dte33Path, dte33R2Key, "application/xml; charset=ISO-8859-1"); err != nil {
		return fmt.Errorf("upload stage 2 dte 33 xml to r2: %w", err)
	}
	if err := uploadFileToR2(ctx, c.container.R2, dte61Path, dte61R2Key, "application/xml; charset=ISO-8859-1"); err != nil {
		return fmt.Errorf("upload stage 2 dte 61 xml to r2: %w", err)
	}
	if err := uploadFileToR2(ctx, c.container.R2, dte56Path, dte56R2Key, "application/xml; charset=ISO-8859-1"); err != nil {
		return fmt.Errorf("upload stage 2 dte 56 xml to r2: %w", err)
	}

	artifacts := domain_certification.Stage2XMLArtifacts{
		EnvioXMLKey: stage2EnvioR2Key,
		EnvioXMLURL: c.container.Config.PublicXMLURL(stage2EnvioR2Key),
		DTE33XMLKey: dte33R2Key,
		DTE33XMLURL: c.container.Config.PublicXMLURL(dte33R2Key),
		DTE61XMLKey: dte61R2Key,
		DTE61XMLURL: c.container.Config.PublicXMLURL(dte61R2Key),
		DTE56XMLKey: dte56R2Key,
		DTE56XMLURL: c.container.Config.PublicXMLURL(dte56R2Key),
	}
	if err := c.container.CertificationService.UpdateStage2XMLArtifacts(ctx, certificationID, artifacts); err != nil {
		return fmt.Errorf("update stage 2 xml artifacts: %w", err)
	}

	c.emitEventAsync(certificationID, "stage_2_generated", fmt.Sprintf("EnvioDTE etapa 2 generado y subido a R2: %s", stage2EnvioR2Key))
	c.emitEventAsync(certificationID, "stage_2_sii_upload_started", "Enviando EnvioDTE etapa 2 al SII")

	stage2UploadResponse, err := uploadEnvioToSIIWithRetry(extraParams, stage2Path, token, envSII, c.container.Config.ShouldUseInsecureTLS(envSII))
	if err != nil {
		c.emitEventAsync(certificationID, "stage_2_sii_upload_error", fmt.Sprintf("Error enviando EnvioDTE etapa 2 al SII: %v", err))
		return fmt.Errorf("upload stage 2 envio dte to sii: %w", err)
	}

	stage2SIIResponse := helpers_sii.GetResponseDataFromSIIResponse(string(stage2UploadResponse))
	if stage2SIIResponse.Fault != nil {
		c.emitEventAsync(certificationID, "stage_2_sii_response_error", fmt.Sprintf("Respuesta SII etapa 2 con error: %s", stage2SIIResponse.Fault.Message))
		return fmt.Errorf("stage 2 sii response fault: %s", stage2SIIResponse.Fault.Message)
	}
	if strings.TrimSpace(stage2SIIResponse.TrackID) == "" {
		c.emitEventAsync(certificationID, "stage_2_trackid_missing", "Respuesta SII etapa 2 sin TrackID")
		return fmt.Errorf("stage 2 sii response without trackId")
	}

	stage2TrackReceivedAt := resolveTrackReceivedAt(stage2SIIResponse.ReceptionDate)
	if err := c.container.CertificationService.UpdateStage2TrackInfo(ctx, certificationID, stage2SIIResponse.TrackID, stage2TrackReceivedAt); err != nil {
		return fmt.Errorf("update stage 2 track info: %w", err)
	}
	c.emitEventAsync(certificationID, "stage_2_sii_upload_success", fmt.Sprintf("EnvioDTE etapa 2 enviado al SII. TrackID: %s Fecha: %s", stage2SIIResponse.TrackID, stage2TrackReceivedAt))
	c.emitEventAsync(certificationID, "stage_2_status_waiting", fmt.Sprintf("Esperando 30s antes de consultar estado SII para trackId %s", stage2SIIResponse.TrackID))

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(30 * time.Second):
	}
	c.emitEventAsync(certificationID, "stage_2_status_query_started", fmt.Sprintf("Consultando estado SII etapa 2 para trackId %s", stage2SIIResponse.TrackID))

	stage2StatusRaw, err := helpers_sii.QueryUploadStatus(certification.RutEmisor, stage2SIIResponse.TrackID, token, envSII, c.container.Config.ShouldUseInsecureTLS(envSII))
	if err != nil {
		_ = c.container.CertificationService.UpdateStage2UploadStatus(ctx, certificationID, "QUERY_ERROR", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
		c.emitEventAsync(certificationID, "stage_2_status_query_error", fmt.Sprintf("Error consultando estado etapa 2 trackId %s: %v", stage2SIIResponse.TrackID, err))
		return nil
	}

	stage2Status, stage2Summary := helpers_sii.ParseQueryUploadStatus(stage2StatusRaw)
	c.emitEventAsync(certificationID, "stage_2_status_response", fmt.Sprintf("Respuesta estado etapa 2 trackId %s: %s", stage2SIIResponse.TrackID, stage2Summary))
	stage2CheckedAt := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	if err := c.container.CertificationService.UpdateStage2UploadStatus(ctx, certificationID, stage2Status, stage2CheckedAt); err != nil {
		return fmt.Errorf("update stage 2 upload status: %w", err)
	}
	c.emitEventAsync(certificationID, "stage_2_status_checked", fmt.Sprintf("Estado etapa 2 trackId %s: %s", stage2SIIResponse.TrackID, stage2Summary))
	return nil
}

func loadEtapa2TemplateDocuments() ([]etapa2TemplateDocument, error) {
	var docs []etapa2TemplateDocument
	if err := json.Unmarshal(etapa2DocumentsRaw, &docs); err != nil {
		return nil, fmt.Errorf("parse stage 2 template documents: %w", err)
	}
	return docs, nil
}

func buildEtapa2Case(template etapa2TemplateDocument, folio int, allocatedFoliosByType map[int]int) (domain_set_txt_parse.CasoCertificacion, error) {
	documento, ok := stage2DocumentNameByType(template.Encabezado.IdDoc.TipoDTE)
	if !ok {
		return domain_set_txt_parse.CasoCertificacion{}, fmt.Errorf("unsupported stage 2 DTE type: %d", template.Encabezado.IdDoc.TipoDTE)
	}

	items := make([]domain_set_txt_parse.ItemCertificacion, 0, len(template.Detalle))
	for _, detail := range template.Detalle {
		price := detail.PrcItem
		items = append(items, domain_set_txt_parse.ItemCertificacion{
			Nombre:         strings.TrimSpace(detail.NmbItem),
			Cantidad:       detail.QtyItem,
			PrecioUnitario: &price,
		})
	}

	caso := domain_set_txt_parse.CasoCertificacion{
		Numero:    fmt.Sprintf("ETAPA2-%d-%d", template.Encabezado.IdDoc.TipoDTE, folio),
		Folio:     folio,
		Documento: documento,
		Items:     items,
	}

	if template.Referencia != nil {
		refType, ok := expectedStage2ReferenceType(template.Encabezado.IdDoc.TipoDTE)
		if !ok {
			return domain_set_txt_parse.CasoCertificacion{}, fmt.Errorf("unsupported stage 2 reference DTE type for doc %d", template.Encabezado.IdDoc.TipoDTE)
		}
		refDocName, ok := stage2ReferenceDocumentNameByType(refType)
		if !ok {
			return domain_set_txt_parse.CasoCertificacion{}, fmt.Errorf("unsupported stage 2 reference DTE type: %d", refType)
		}
		referenceFolio, exists := allocatedFoliosByType[refType]
		if !exists || referenceFolio <= 0 {
			return domain_set_txt_parse.CasoCertificacion{}, fmt.Errorf("missing allocated reference folio for doc type %d", refType)
		}
		caso.Referencia = refDocName
		caso.ReferenciaFolio = referenceFolio
		caso.RazonReferencia = strings.TrimSpace(template.Referencia.RazonRef)
	}

	return caso, nil
}

func stage2DocumentNameByType(documentType int) (string, bool) {
	switch documentType {
	case 33:
		return "FACTURA ELECTRONICA", true
	case 61:
		return "NOTA DE CREDITO ELECTRONICA", true
	case 56:
		return "NOTA DE DEBITO ELECTRONICA", true
	default:
		return "", false
	}
}

func stage2ReferenceDocumentNameByType(documentType int) (string, bool) {
	switch documentType {
	case 33:
		return "FACTURA ELECTRONICA", true
	case 34:
		return "FACTURA NO AFECTA O EXENTA ELECTRONICA", true
	case 56:
		return "NOTA DE DEBITO ELECTRONICA", true
	case 61:
		return "NOTA DE CREDITO ELECTRONICA", true
	default:
		return "", false
	}
}

func expectedStage2ReferenceType(documentType int) (int, bool) {
	switch documentType {
	case 61:
		return 33, true
	case 56:
		return 61, true
	default:
		return 0, false
	}
}

type stage3DTEInfo struct {
	TipoDTE   int
	Folio     int
	FchEmis   string
	RutEmisor string
	RutRecep  string
	MntTotal  int
}

type stage3ExchangeData struct {
	SetID      string
	RutEmisor  string
	RutRecibe  string
	Digest     string
	SourceName string
	DTEs       []stage3DTEInfo
}

func (c *DocumentController) generateEtapa3Documents(certificationID string, certification domain_certification.Certification) error {
	sourceXML, err := decodeMaybeBase64XML(certification.ExhangeDteBase64)
	if err != nil {
		return fmt.Errorf("decode exhangeDteBase64: %w", err)
	}
	exchangeData, err := parseStage3ExchangeData(sourceXML)
	if err != nil {
		return fmt.Errorf("parse exchange dte xml for stage 3: %w", err)
	}
	if len(exchangeData.DTEs) == 0 {
		return errors.New("exchange xml for stage 3 has no DTEs")
	}

	now := time.Now().Format("2006-01-02T15:04:05")
	recepcionXML := buildStage3RecepcionDTEXML(exchangeData, certification, now)
	recibosXML, err := buildStage3EnvioRecibosXML(exchangeData, certification, now)
	if err != nil {
		return fmt.Errorf("build stage 3 envio recibos xml: %w", err)
	}
	resultadoXML := buildStage3ResultadoDTEXML(exchangeData, certification, now)

	signedRecepcion, err := helpers_sii.SignXMLSimpleWithPKCS12(recepcionXML, certification, "Resultado")
	if err != nil {
		return fmt.Errorf("sign stage 3 recepcion dte: %w", err)
	}
	signedRecibos, err := helpers_sii.SignXMLSimpleWithPKCS12(recibosXML, certification, "SetRecibos")
	if err != nil {
		return fmt.Errorf("sign stage 3 envio recibos: %w", err)
	}
	signedResultado, err := helpers_sii.SignXMLSimpleWithPKCS12(resultadoXML, certification, "Resultado")
	if err != nil {
		return fmt.Errorf("sign stage 3 resultado dte: %w", err)
	}

	recepcionPath, err := saveStage3XMLFile(certificationID, "1_RecepcionDTE", signedRecepcion)
	if err != nil {
		return err
	}
	recibosPath, err := saveStage3XMLFile(certificationID, "2_EnvioRecibos", signedRecibos)
	if err != nil {
		return err
	}
	resultadoPath, err := saveStage3XMLFile(certificationID, "3_ResultadoDTE", signedResultado)
	if err != nil {
		return err
	}

	c.emitEventAsync(certificationID, "stage_3_generated", fmt.Sprintf("Etapa 3 generada: %s | %s | %s", recepcionPath, recibosPath, resultadoPath))
	return nil
}

func decodeMaybeBase64XML(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("empty xml payload")
	}
	if strings.HasPrefix(trimmed, "<") {
		return trimmed, nil
	}

	decoded, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return "", err
		}
	}
	return strings.TrimSpace(string(decoded)), nil
}

func parseStage3ExchangeData(sourceXML string) (stage3ExchangeData, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromString(sourceXML); err != nil {
		return stage3ExchangeData{}, err
	}

	data := stage3ExchangeData{
		SetID:      "SetDoc",
		SourceName: "ENVIO_DTE.xml",
	}

	if setDTE := doc.FindElement(".//SetDTE"); setDTE != nil {
		if id := strings.TrimSpace(setDTE.SelectAttrValue("ID", "")); id != "" {
			data.SetID = id
		}
	}
	if rutEmisor := doc.FindElement(".//SetDTE/Caratula/RutEmisor"); rutEmisor != nil {
		data.RutEmisor = strings.TrimSpace(rutEmisor.Text())
	}
	if rutReceptor := doc.FindElement(".//SetDTE/Caratula/RutReceptor"); rutReceptor != nil {
		data.RutRecibe = strings.TrimSpace(rutReceptor.Text())
	}

	sum := sha1.Sum([]byte(sourceXML))
	data.Digest = base64.StdEncoding.EncodeToString(sum[:])

	documentos := doc.FindElements(".//DTE/Documento")
	dtes := make([]stage3DTEInfo, 0, len(documentos))
	for _, documento := range documentos {
		tipo, err := parseIntElement(documento, ".//Encabezado/IdDoc/TipoDTE")
		if err != nil {
			return stage3ExchangeData{}, err
		}
		folio, err := parseIntElement(documento, ".//Encabezado/IdDoc/Folio")
		if err != nil {
			return stage3ExchangeData{}, err
		}
		mntTotal, err := parseIntElement(documento, ".//Encabezado/Totales/MntTotal")
		if err != nil {
			return stage3ExchangeData{}, err
		}

		fchEmis := strings.TrimSpace(elementText(documento, ".//Encabezado/IdDoc/FchEmis"))
		rutEmisor := strings.TrimSpace(elementText(documento, ".//Encabezado/Emisor/RUTEmisor"))
		rutRecep := strings.TrimSpace(elementText(documento, ".//Encabezado/Receptor/RUTRecep"))

		dtes = append(dtes, stage3DTEInfo{
			TipoDTE:   tipo,
			Folio:     folio,
			FchEmis:   fchEmis,
			RutEmisor: rutEmisor,
			RutRecep:  rutRecep,
			MntTotal:  mntTotal,
		})
	}
	data.DTEs = dtes

	return data, nil
}

func buildStage3RecepcionDTEXML(data stage3ExchangeData, certification domain_certification.Certification, tmst string) string {
	var details strings.Builder
	for _, dte := range data.DTEs {
		status := 0
		glosa := "DTE Recibido OK"
		if helpers_sii.FormatRut(dte.RutRecep) != helpers_sii.FormatRut(certification.RutReceptor) {
			status = 3
			glosa = "DTE No Recibido - Error en RUT Receptor"
		}
		details.WriteString(fmt.Sprintf(`
      <RecepcionDTE>
        <TipoDTE>%d</TipoDTE>
        <Folio>%d</Folio>
        <FchEmis>%s</FchEmis>
        <RUTEmisor>%s</RUTEmisor>
        <RUTRecep>%s</RUTRecep>
        <MntTotal>%d</MntTotal>
        <EstadoRecepDTE>%d</EstadoRecepDTE>
        <RecepDTEGlosa>%s</RecepDTEGlosa>
      </RecepcionDTE>`,
			dte.TipoDTE, dte.Folio, xmlEscape(dte.FchEmis), xmlEscape(dte.RutEmisor), xmlEscape(dte.RutRecep), dte.MntTotal, status, xmlEscape(glosa)))
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="ISO-8859-1"?>
<RespuestaDTE xmlns="http://www.sii.cl/SiiDte" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.sii.cl/SiiDte RespuestaEnvioDTE_v10.xsd" version="1.0">
  <Resultado ID="LibreDTE_ResultadoEnvio">
    <Caratula version="1.0">
      <RutResponde>%s</RutResponde>
      <RutRecibe>%s</RutRecibe>
      <IdRespuesta>1</IdRespuesta>
      <NroDetalles>%d</NroDetalles>
      <NmbContacto>%s</NmbContacto>
      <MailContacto>%s</MailContacto>
      <TmstFirmaResp>%s</TmstFirmaResp>
    </Caratula>
    <RecepcionEnvio>
      <NmbEnvio>%s</NmbEnvio>
      <FchRecep>%s</FchRecep>
      <CodEnvio>1</CodEnvio>
      <EnvioDTEID>%s</EnvioDTEID>
      <Digest>%s</Digest>
      <RutEmisor>%s</RutEmisor>
      <RutReceptor>%s</RutReceptor>
      <EstadoRecepEnv>0</EstadoRecepEnv>
      <RecepEnvGlosa>Envio Recibido Conforme</RecepEnvGlosa>
      <NroDTE>%d</NroDTE>%s
    </RecepcionEnvio>
  </Resultado>
  %s
</RespuestaDTE>`,
		xmlEscape(helpers_sii.FormatRut(certification.RutReceptor)),
		xmlEscape(helpers_sii.FormatRut(data.RutEmisor)),
		len(data.DTEs),
		xmlEscape(strings.TrimSpace(certification.RazonSocialReceptor)),
		xmlEscape(strings.TrimSpace(certification.EmailReceptor)),
		tmst,
		xmlEscape(data.SourceName),
		tmst,
		xmlEscape(data.SetID),
		xmlEscape(data.Digest),
		xmlEscape(helpers_sii.FormatRut(data.RutEmisor)),
		xmlEscape(helpers_sii.FormatRut(data.RutRecibe)),
		len(data.DTEs),
		details.String(),
		signatureTemplate("LibreDTE_ResultadoEnvio"),
	)
}

func buildStage3EnvioRecibosXML(data stage3ExchangeData, certification domain_certification.Certification, tmst string) (string, error) {
	rutFirma, err := helpers_sii.GetRutLegalAgentFromCertificate(certification.CertificadoBase64, certification.ClaveCertificado)
	if err != nil {
		return "", fmt.Errorf("get rut legal agent from certificate: %w", err)
	}

	var recibos strings.Builder
	for _, dte := range data.DTEs {
		recibos.WriteString(fmt.Sprintf(`
    <Recibo version="1.0">
      <DocumentoRecibo ID="LibreDTE_T%dF%d">
        <TipoDoc>%d</TipoDoc>
        <Folio>%d</Folio>
        <FchEmis>%s</FchEmis>
        <RUTEmisor>%s</RUTEmisor>
        <RUTRecep>%s</RUTRecep>
        <MntTotal>%d</MntTotal>
        <Recinto>Oficina central</Recinto>
        <RutFirma>%s</RutFirma>
        <Declaracion>El acuse de recibo que se declara en este acto, de acuerdo a lo dispuesto en la letra b) del Art. 4, y la letra c) del Art. 5 de la Ley 19.983, acredita que la entrega de mercaderias o servicio(s) prestado(s) ha(n) sido recibido(s).</Declaracion>
        <TmstFirmaRecibo>%s</TmstFirmaRecibo>
      </DocumentoRecibo>
    </Recibo>`,
			dte.TipoDTE, dte.Folio, dte.TipoDTE, dte.Folio, xmlEscape(dte.FchEmis), xmlEscape(dte.RutEmisor), xmlEscape(dte.RutRecep), dte.MntTotal, xmlEscape(helpers_sii.FormatRut(rutFirma)), tmst))
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="ISO-8859-1"?>
<EnvioRecibos xmlns="http://www.sii.cl/SiiDte" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.sii.cl/SiiDte EnvioRecibos_v10.xsd" version="1.0">
  <SetRecibos ID="LibreDTE_SetDteRecibidos">
    <Caratula version="1.0">
      <RutResponde>%s</RutResponde>
      <RutRecibe>%s</RutRecibe>
      <NmbContacto>%s</NmbContacto>
      <MailContacto>%s</MailContacto>
      <TmstFirmaEnv>%s</TmstFirmaEnv>
    </Caratula>%s
  </SetRecibos>
  %s
</EnvioRecibos>`,
		xmlEscape(helpers_sii.FormatRut(certification.RutReceptor)),
		xmlEscape(helpers_sii.FormatRut(data.RutEmisor)),
		xmlEscape(strings.TrimSpace(certification.RazonSocialReceptor)),
		xmlEscape(strings.TrimSpace(certification.EmailReceptor)),
		tmst,
		recibos.String(),
		signatureTemplate("LibreDTE_SetDteRecibidos"),
	), nil
}

func buildStage3ResultadoDTEXML(data stage3ExchangeData, certification domain_certification.Certification, tmst string) string {
	var results strings.Builder
	for i, dte := range data.DTEs {
		status := 0
		glosa := "ACEPTADO OK"
		if helpers_sii.FormatRut(dte.RutRecep) != helpers_sii.FormatRut(certification.RutReceptor) {
			status = 2
			glosa = "RECHAZADO"
		}
		results.WriteString(fmt.Sprintf(`
    <ResultadoDTE>
      <TipoDTE>%d</TipoDTE>
      <Folio>%d</Folio>
      <FchEmis>%s</FchEmis>
      <RUTEmisor>%s</RUTEmisor>
      <RUTRecep>%s</RUTRecep>
      <MntTotal>%d</MntTotal>
      <CodEnvio>%d</CodEnvio>
      <EstadoDTE>%d</EstadoDTE>
      <EstadoDTEGlosa>%s</EstadoDTEGlosa>
    </ResultadoDTE>`,
			dte.TipoDTE, dte.Folio, xmlEscape(dte.FchEmis), xmlEscape(dte.RutEmisor), xmlEscape(dte.RutRecep), dte.MntTotal, i+1, status, xmlEscape(glosa)))
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="ISO-8859-1"?>
<RespuestaDTE xmlns="http://www.sii.cl/SiiDte" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.sii.cl/SiiDte RespuestaEnvioDTE_v10.xsd" version="1.0">
  <Resultado ID="LibreDTE_ResultadoEnvio">
    <Caratula version="1.0">
      <RutResponde>%s</RutResponde>
      <RutRecibe>%s</RutRecibe>
      <IdRespuesta>1</IdRespuesta>
      <NroDetalles>%d</NroDetalles>
      <NmbContacto>%s</NmbContacto>
      <MailContacto>%s</MailContacto>
      <TmstFirmaResp>%s</TmstFirmaResp>
    </Caratula>%s
  </Resultado>
  %s
</RespuestaDTE>`,
		xmlEscape(helpers_sii.FormatRut(certification.RutReceptor)),
		xmlEscape(helpers_sii.FormatRut(data.RutEmisor)),
		len(data.DTEs),
		xmlEscape(strings.TrimSpace(certification.RazonSocialReceptor)),
		xmlEscape(strings.TrimSpace(certification.EmailReceptor)),
		tmst,
		results.String(),
		signatureTemplate("LibreDTE_ResultadoEnvio"),
	)
}

func signatureTemplate(uri string) string {
	return fmt.Sprintf(`<Signature xmlns="http://www.w3.org/2000/09/xmldsig#">
    <SignedInfo>
      <CanonicalizationMethod Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/>
      <SignatureMethod Algorithm="http://www.w3.org/2000/09/xmldsig#rsa-sha1"/>
      <Reference URI="#%s">
        <Transforms>
          <Transform Algorithm="http://www.w3.org/2000/09/xmldsig#enveloped-signature"/>
        </Transforms>
        <DigestMethod Algorithm="http://www.w3.org/2000/09/xmldsig#sha1"/>
        <DigestValue></DigestValue>
      </Reference>
    </SignedInfo>
    <SignatureValue></SignatureValue>
    <KeyInfo>
      <KeyValue></KeyValue>
      <X509Data>
        <X509Certificate></X509Certificate>
      </X509Data>
    </KeyInfo>
  </Signature>`, xmlEscape(uri))
}

func parseIntElement(parent *etree.Element, path string) (int, error) {
	raw := strings.TrimSpace(elementText(parent, path))
	if raw == "" {
		return 0, fmt.Errorf("missing numeric element for path %s", path)
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("parse int for path %s: %w", path, err)
	}
	return n, nil
}

func elementText(parent *etree.Element, path string) string {
	if parent == nil {
		return ""
	}
	if elem := parent.FindElement(path); elem != nil {
		return elem.Text()
	}
	return ""
}

func xmlEscape(value string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(value))
	return b.String()
}

func enrichCaseWithReferenceItems(
	caso domain_set_txt_parse.CasoCertificacion,
	casosByNumber map[string]domain_set_txt_parse.CasoCertificacion,
) domain_set_txt_parse.CasoCertificacion {
	if caso.ReferenciaCaso == "" {
		return caso
	}

	refCaso, ok := casosByNumber[caso.ReferenciaCaso]
	if !ok {
		return caso
	}

	if len(caso.Items) == 0 {
		if isAnulacionReason(caso.RazonReferencia) && len(refCaso.Items) > 0 {
			caso.Items = cloneItems(refCaso.Items)
		}
		if refCaso.Folio > 0 {
			caso.ReferenciaFolio = refCaso.Folio
		}
		return caso
	}

	refByName := make(map[string]domain_set_txt_parse.ItemCertificacion, len(refCaso.Items))
	for _, item := range refCaso.Items {
		refByName[normalizeItemName(item.Nombre)] = item
	}

	for i := range caso.Items {
		key := normalizeItemName(caso.Items[i].Nombre)
		refItem, exists := refByName[key]
		if !exists {
			continue
		}
		if caso.Items[i].PrecioUnitario == nil && refItem.PrecioUnitario != nil {
			price := *refItem.PrecioUnitario
			caso.Items[i].PrecioUnitario = &price
		}
		if caso.Items[i].DescuentoItem == nil && refItem.DescuentoItem != nil {
			discount := *refItem.DescuentoItem
			caso.Items[i].DescuentoItem = &discount
		}
		if caso.Items[i].UnidadMedida == "" {
			caso.Items[i].UnidadMedida = refItem.UnidadMedida
		}
		if isModificaMontoReason(caso.RazonReferencia) {
			caso.Items[i].Cantidad = refItem.Cantidad
		}
	}
	if refCaso.Folio > 0 {
		caso.ReferenciaFolio = refCaso.Folio
	}

	return caso
}

func cloneItems(items []domain_set_txt_parse.ItemCertificacion) []domain_set_txt_parse.ItemCertificacion {
	out := make([]domain_set_txt_parse.ItemCertificacion, 0, len(items))
	for _, item := range items {
		copyItem := item
		if item.PrecioUnitario != nil {
			price := *item.PrecioUnitario
			copyItem.PrecioUnitario = &price
		}
		if item.DescuentoItem != nil {
			discount := *item.DescuentoItem
			copyItem.DescuentoItem = &discount
		}
		out = append(out, copyItem)
	}
	return out
}

func isAnulacionReason(reason string) bool {
	return strings.Contains(strings.ToUpper(strings.TrimSpace(reason)), "ANULA")
}

func isModificaMontoReason(reason string) bool {
	upper := strings.ToUpper(strings.TrimSpace(reason))
	return strings.Contains(upper, "MODIFICA MONTO") || strings.Contains(upper, "MODIFICA")
}

func normalizeItemName(name string) string {
	return strings.ToUpper(strings.Join(strings.Fields(strings.TrimSpace(name)), " "))
}

func mapCaseToDocumentType(document string) (string, bool) {
	switch document {
	case "FACTURA ELECTRONICA":
		return "33", true
	case "FACTURA NO AFECTA O EXENTA ELECTRONICA":
		return "34", true
	case "NOTA DE CREDITO ELECTRONICA":
		return "61", true
	case "NOTA DE DEBITO ELECTRONICA":
		return "56", true
	default:
		return "", false
	}
}

type numerationAllocator struct {
	numerations []domain_certification.Numeration
}

func newNumerationAllocator(numerations []domain_certification.Numeration) *numerationAllocator {
	copied := make([]domain_certification.Numeration, len(numerations))
	copy(copied, numerations)
	return &numerationAllocator{numerations: copied}
}

func (a *numerationAllocator) Numerations() []domain_certification.Numeration {
	return slices.Clone(a.numerations)
}

func (a *numerationAllocator) Allocate(documentType string) (int, error) {
	for i := range a.numerations {
		n := &a.numerations[i]
		if strings.TrimSpace(n.DocumentType) != strings.TrimSpace(documentType) {
			continue
		}

		next := nextNumber(*n)
		if next > n.EndNumber {
			continue
		}
		if next < n.StartNumber {
			next = n.StartNumber
		}

		n.LastUsedNumber = next
		n.NextNumber = next + 1
		return next, nil
	}

	return 0, fmt.Errorf("no available folio range for document type %s", documentType)
}

func nextNumber(n domain_certification.Numeration) int {
	switch {
	case n.NextNumber > 0:
		return n.NextNumber
	case n.LastUsedNumber >= n.StartNumber:
		return n.LastUsedNumber + 1
	default:
		return n.StartNumber
	}
}

func (c *DocumentController) emitEventAsync(certificationID, eventType, message string) {
	go func() {
		eventCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := c.container.CertificationService.AppendEvent(eventCtx, certificationID, eventType, message); err != nil {
			slog.Error("append certification event", "certificationId", certificationID, "eventType", eventType, "err", err)
		}
	}()
}

func findCAFBase64(numerations []domain_certification.Numeration, documentType string, folio int) (string, error) {
	for _, n := range numerations {
		if strings.TrimSpace(n.DocumentType) != strings.TrimSpace(documentType) {
			continue
		}
		if folio >= n.StartNumber && folio <= n.EndNumber {
			if strings.TrimSpace(n.NumerationBase64) == "" {
				return "", fmt.Errorf("caf base64 empty for type %s range [%d-%d]", documentType, n.StartNumber, n.EndNumber)
			}
			return n.NumerationBase64, nil
		}
	}
	return "", fmt.Errorf("caf not found for type %s and folio %d", documentType, folio)
}

func buildSignedDTE33(dte domain_sii.Dte33, cafBase64 string, certification domain_certification.Certification) (helpers_sii.SignedDTEForEnvio, error) {
	rawXML, err := xml.Marshal(dte)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("marshal DTE 33: %w", err)
	}

	xmlWithTED, err := helpers_sii.DocumentToXml(
		string(rawXML),
		dte.Encabezado.IdDoc.Folio,
		dte.Encabezado.IdDoc.TermPagoGlosa,
		dte.Encabezado.Receptor.DirRecep,
		float64(dte.Encabezado.Totales.MntNeto),
		float64(dte.Encabezado.Totales.IVA),
		dte.Detalle,
		dte.DscRcgGlobal,
		cafBase64,
		dte.Encabezado.Emisor.RUTEmisor,
		dte.Encabezado.IdDoc.TipoDTE,
		dte.Encabezado.IdDoc.FchEmis,
		dte.Encabezado.Receptor.RUTRecep,
		dte.Encabezado.Receptor.RznSocRecep,
		dte.Encabezado.Totales.MntTotal,
		firstItemName(dte.Detalle),
	)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("build dte33 xml with ted: %w", err)
	}

	signed, err := helpers_sii.DocumentXmlSignatureOnly(xmlWithTED, certification)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("sign dte33 xml: %w", err)
	}

	return helpers_sii.SignedDTEForEnvio{TipoDTE: dte.Encabezado.IdDoc.TipoDTE, XML: signed}, nil
}

func buildSignedDTE34(dte domain_sii.Dte34, cafBase64 string, certification domain_certification.Certification) (helpers_sii.SignedDTEForEnvio, error) {
	rawXML, err := xml.Marshal(dte)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("marshal DTE 34: %w", err)
	}

	xmlWithTED, err := helpers_sii.DocumentToXml(
		string(rawXML),
		dte.Encabezado.IdDoc.Folio,
		dte.Encabezado.IdDoc.TermPagoGlosa,
		dte.Encabezado.Receptor.DirRecep,
		float64(dte.Encabezado.Totales.MntNeto),
		float64(dte.Encabezado.Totales.IVA),
		dte.Detalle,
		dte.DscRcgGlobal,
		cafBase64,
		dte.Encabezado.Emisor.RUTEmisor,
		dte.Encabezado.IdDoc.TipoDTE,
		dte.Encabezado.IdDoc.FchEmis,
		dte.Encabezado.Receptor.RUTRecep,
		dte.Encabezado.Receptor.RznSocRecep,
		dte.Encabezado.Totales.MntTotal,
		firstItemName(dte.Detalle),
	)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("build dte34 xml with ted: %w", err)
	}

	signed, err := helpers_sii.DocumentXmlSignatureOnly(xmlWithTED, certification)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("sign dte34 xml: %w", err)
	}

	return helpers_sii.SignedDTEForEnvio{TipoDTE: dte.Encabezado.IdDoc.TipoDTE, XML: signed}, nil
}

func buildSignedDTE61(dte domain_sii.Dte61, cafBase64 string, certification domain_certification.Certification) (helpers_sii.SignedDTEForEnvio, error) {
	rawXML, err := xml.Marshal(dte)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("marshal DTE 61: %w", err)
	}

	xmlWithTED, err := helpers_sii.DocumentToXml(
		string(rawXML),
		dte.Encabezado.IdDoc.Folio,
		dte.Encabezado.IdDoc.TermPagoGlosa,
		dte.Encabezado.Receptor.DirRecep,
		float64(dte.Encabezado.Totales.MntNeto),
		float64(dte.Encabezado.Totales.IVA),
		dte.Detalle,
		dte.DscRcgGlobal,
		cafBase64,
		dte.Encabezado.Emisor.RUTEmisor,
		dte.Encabezado.IdDoc.TipoDTE,
		dte.Encabezado.IdDoc.FchEmis,
		dte.Encabezado.Receptor.RUTRecep,
		dte.Encabezado.Receptor.RznSocRecep,
		dte.Encabezado.Totales.MntTotal,
		firstItemName(dte.Detalle),
	)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("build dte61 xml with ted: %w", err)
	}

	signed, err := helpers_sii.DocumentXmlSignatureOnly(xmlWithTED, certification)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("sign dte61 xml: %w", err)
	}

	return helpers_sii.SignedDTEForEnvio{TipoDTE: dte.Encabezado.IdDoc.TipoDTE, XML: signed}, nil
}

func buildSignedDTE56(dte domain_sii.Dte56, cafBase64 string, certification domain_certification.Certification) (helpers_sii.SignedDTEForEnvio, error) {
	rawXML, err := xml.Marshal(dte)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("marshal DTE 56: %w", err)
	}

	xmlWithTED, err := helpers_sii.DocumentToXml(
		string(rawXML),
		dte.Encabezado.IdDoc.Folio,
		dte.Encabezado.IdDoc.TermPagoGlosa,
		dte.Encabezado.Receptor.DirRecep,
		float64(dte.Encabezado.Totales.MntNeto),
		float64(dte.Encabezado.Totales.IVA),
		dte.Detalle,
		dte.DscRcgGlobal,
		cafBase64,
		dte.Encabezado.Emisor.RUTEmisor,
		dte.Encabezado.IdDoc.TipoDTE,
		dte.Encabezado.IdDoc.FchEmis,
		dte.Encabezado.Receptor.RUTRecep,
		dte.Encabezado.Receptor.RznSocRecep,
		dte.Encabezado.Totales.MntTotal,
		firstItemName(dte.Detalle),
	)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("build dte56 xml with ted: %w", err)
	}

	signed, err := helpers_sii.DocumentXmlSignatureOnly(xmlWithTED, certification)
	if err != nil {
		return helpers_sii.SignedDTEForEnvio{}, fmt.Errorf("sign dte56 xml: %w", err)
	}

	return helpers_sii.SignedDTEForEnvio{TipoDTE: dte.Encabezado.IdDoc.TipoDTE, XML: signed}, nil
}

func firstItemName(detalle []domain_sii.Detalle) string {
	for _, det := range detalle {
		if strings.TrimSpace(det.NmbItem) != "" {
			return det.NmbItem
		}
	}
	return "ITEM"
}

func addSalesBookTotals(
	summary map[int]*salesBookTotals,
	docType int,
	mntExe int,
	mntNeto int,
	mntIVA int,
	mntTotal int,
) {
	entry, ok := summary[docType]
	if !ok {
		entry = &salesBookTotals{}
		summary[docType] = entry
	}
	entry.TotDoc++
	entry.TotMntExe += mntExe
	entry.TotMntNeto += mntNeto
	entry.TotMntIVA += mntIVA
	entry.TotMntTotal += mntTotal
}

func buildSalesBookXML(
	certification domain_certification.Certification,
	rutLegalAgent string,
	periodoTributario string,
	summary map[int]*salesBookTotals,
) (string, error) {
	if len(summary) == 0 {
		return "", errors.New("sales book summary is empty")
	}

	const (
		tipoOperacion = "VENTA"
		tipoLibro     = "ESPECIAL"
		tipoEnvio     = "TOTAL"
	)
	fechaResolucion := strings.TrimSpace(certification.ResolutionDate)
	if fechaResolucion == "" {
		return "", errors.New("sales book requires certification.resolutionDate")
	}
	nroResolucion := strings.TrimSpace(certification.ResolutionNumber)
	if nroResolucion == "" {
		return "", errors.New("sales book requires certification.resolutionNumber")
	}
	folioNotificacion := strings.TrimSpace(certification.ResolutionTicketNumber)
	if folioNotificacion == "" {
		folioNotificacion = nroResolucion
	}
	folioNotificacionInt, err := strconv.Atoi(folioNotificacion)
	if err != nil {
		return "", fmt.Errorf("sales book invalid folioNotificacion %q: %w", folioNotificacion, err)
	}
	if folioNotificacionInt < 1 {
		slog.Warn("book flow", "book", "sales", "stage", "folio_notificacion_fallback", "raw", folioNotificacion, "fallback", 1)
		folioNotificacionInt = 1
	}

	rutSinGuion := strings.ReplaceAll(strings.TrimSpace(certification.RutEmisor), "-", "")
	libroID := fmt.Sprintf("LibreDTE_LIBRO_VENTA_%s_%s_%d", rutSinGuion, strings.ReplaceAll(periodoTributario, "-", ""), time.Now().Unix())

	docTypes := make([]int, 0, len(summary))
	for docType := range summary {
		docTypes = append(docTypes, docType)
	}
	slices.Sort(docTypes)

	totalesPeriodo := make([]string, 0, len(docTypes))
	for _, docType := range docTypes {
		t := summary[docType]
		totalesPeriodo = append(totalesPeriodo, fmt.Sprintf(
			`<TotalesPeriodo><TpoDoc>%d</TpoDoc><TotDoc>%d</TotDoc><TotMntExe>%d</TotMntExe><TotMntNeto>%d</TotMntNeto><TotMntIVA>%d</TotMntIVA><TotMntTotal>%d</TotMntTotal></TotalesPeriodo>`,
			docType,
			t.TotDoc,
			t.TotMntExe,
			t.TotMntNeto,
			t.TotMntIVA,
			t.TotMntTotal,
		))
	}

	tmstFirma := time.Now().Format("2006-01-02T15:04:05")
	libro := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<LibroCompraVenta xmlns="http://www.sii.cl/SiiDte" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.sii.cl/SiiDte LibroCV_v10.xsd" version="1.0">
  <EnvioLibro ID="%s">
    <Caratula>
      <RutEmisorLibro>%s</RutEmisorLibro>
      <RutEnvia>%s</RutEnvia>
      <PeriodoTributario>%s</PeriodoTributario>
      <FchResol>%s</FchResol>
      <NroResol>%s</NroResol>
      <TipoOperacion>%s</TipoOperacion>
      <TipoLibro>%s</TipoLibro>
      <TipoEnvio>%s</TipoEnvio>
      <FolioNotificacion>%d</FolioNotificacion>
    </Caratula>
    <ResumenPeriodo>
      %s
    </ResumenPeriodo>
    <TmstFirma>%s</TmstFirma>
  </EnvioLibro>
  <Signature xmlns="http://www.w3.org/2000/09/xmldsig#">
    <SignedInfo>
      <CanonicalizationMethod Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/>
      <SignatureMethod Algorithm="http://www.w3.org/2000/09/xmldsig#rsa-sha1"/>
      <Reference URI="#%s">
        <Transforms>
          <Transform Algorithm="http://www.w3.org/2000/09/xmldsig#enveloped-signature"/>
        </Transforms>
        <DigestMethod Algorithm="http://www.w3.org/2000/09/xmldsig#sha1"/>
        <DigestValue></DigestValue>
      </Reference>
    </SignedInfo>
    <SignatureValue></SignatureValue>
    <KeyInfo>
      <KeyValue></KeyValue>
      <X509Data>
        <X509Certificate></X509Certificate>
      </X509Data>
    </KeyInfo>
  </Signature>
</LibroCompraVenta>`,
		libroID,
		helpers_sii.FormatRut(certification.RutEmisor),
		helpers_sii.FormatRut(rutLegalAgent),
		periodoTributario,
		fechaResolucion,
		nroResolucion,
		tipoOperacion,
		tipoLibro,
		tipoEnvio,
		folioNotificacionInt,
		strings.Join(totalesPeriodo, ""),
		tmstFirma,
		libroID,
	)

	libroUTF8, err := helpers_sii.ForceUTF8(libro)
	if err != nil {
		return "", fmt.Errorf("normalize sales book xml UTF-8: %w", err)
	}
	signedXML, err := helpers_sii.SignXMLSimpleWithPKCS12(libroUTF8, certification, "EnvioLibro")
	if err != nil {
		return "", fmt.Errorf("sign sales book xml: %w", err)
	}
	return signedXML, nil
}

func buildAndSignPurchaseBookXML(
	certification domain_certification.Certification,
	rutLegalAgent string,
	periodoTributario string,
	entries []domain_set_txt_parse.PurchaseBookEntry,
) (string, error) {
	if len(entries) == 0 {
		return "", errors.New("purchase book entries are empty")
	}

	const (
		tipoOperacion = "COMPRA"
		tipoLibro     = "ESPECIAL"
		tipoEnvio     = "TOTAL"
	)
	fechaResolucion := strings.TrimSpace(certification.ResolutionDate)
	if fechaResolucion == "" {
		return "", errors.New("purchase book requires certification.resolutionDate")
	}
	nroResolucion := strings.TrimSpace(certification.ResolutionNumber)
	if nroResolucion == "" {
		return "", errors.New("purchase book requires certification.resolutionNumber")
	}
	folioNotificacion := strings.TrimSpace(certification.ResolutionTicketNumber)
	if folioNotificacion == "" {
		folioNotificacion = nroResolucion
	}
	folioNotificacionInt, err := strconv.Atoi(folioNotificacion)
	if err != nil {
		return "", fmt.Errorf("purchase book invalid folioNotificacion %q: %w", folioNotificacion, err)
	}
	if folioNotificacionInt < 1 {
		slog.Warn("book flow", "book", "purchase", "stage", "folio_notificacion_fallback", "raw", folioNotificacion, "fallback", 1)
		folioNotificacionInt = 1
	}
	periodoTributario = strings.TrimSpace(periodoTributario)
	if periodoTributario == "" {
		periodoTributario = "2000-01"
	}

	rutSinGuion := strings.ReplaceAll(strings.TrimSpace(certification.RutEmisor), "-", "")
	libroID := fmt.Sprintf("LibreDTE_LIBRO_COMPRA_%s_%s_%d", rutSinGuion, strings.ReplaceAll(periodoTributario, "-", ""), time.Now().Unix())

	type summaryTotals struct {
		TotDoc      int
		TotMntExe   int
		TotMntNeto  int
		TotMntIVA   int
		TotMntTotal int

		TotIVAUsoComun     int
		FctProp            float64
		HasFctProp         bool
		TotCredIVAUsoComun int

		TotOpIVANoRec4  int
		TotMntIVANoRec4 int

		TotMntImp15    int
		TotIVARetTotal int
	}
	summaryByDoc := make(map[string]*summaryTotals)
	detalles := make([]string, 0, len(entries))

	for _, entry := range entries {
		docCode := purchaseDocTypeToCSVCode(entry.TipoDocumento)
		if strings.TrimSpace(docCode) == "" {
			continue
		}

		iva := int(math.Round(float64(entry.MontoNeto) * 0.19))
		mntIVA := iva
		mntTotal := entry.MontoExento + entry.MontoNeto + iva
		extra := ""
		hasUsoComun := false
		ivaUsoComun := 0
		credIVAUsoComun := 0
		fctProp := 0.0

		if entry.CodIVAnoRec == "4" {
			mntIVA = 0
			mntTotal = entry.MontoExento + entry.MontoNeto + iva
			extra = fmt.Sprintf(`<IVANoRec><CodIVANoRec>4</CodIVANoRec><MntIVANoRec>%d</MntIVANoRec></IVANoRec>`, iva)
		}
		if entry.CodOtroImp == "15" {
			extra += fmt.Sprintf(`<OtrosImp><CodImp>15</CodImp><TasaImp>19</TasaImp><MntImp>%d</MntImp></OtrosImp><IVARetTotal>%d</IVARetTotal>`, iva, iva)
			mntTotal = entry.MontoExento + entry.MontoNeto
		}
		if strings.TrimSpace(entry.FactorUsoComun) != "" {
			rawFactor := strings.TrimSpace(strings.ReplaceAll(entry.FactorUsoComun, ",", "."))
			factor, parseErr := strconv.ParseFloat(rawFactor, 64)
			if parseErr != nil {
				return "", fmt.Errorf("invalid factor uso comun %q for doc %s folio %s: %w", entry.FactorUsoComun, docCode, strings.TrimSpace(entry.Folio), parseErr)
			}
			ivaUsoComun = iva
			credIVAUsoComun = int(math.Round(float64(iva) * (factor / 100.0)))
			fctProp = factor / 100.0
			hasUsoComun = true
			mntIVA = 0
			mntTotal = entry.MontoExento + entry.MontoNeto + iva
			extra += fmt.Sprintf(`<IVAUsoComun>%d</IVAUsoComun>`, ivaUsoComun)
		}

		mntExeXML := ""
		if entry.MontoExento > 0 {
			mntExeXML = fmt.Sprintf("<MntExe>%d</MntExe>", entry.MontoExento)
		}

		detalles = append(detalles, fmt.Sprintf(
			`<Detalle><TpoDoc>%s</TpoDoc><NroDoc>%s</NroDoc><TpoImp>1</TpoImp><TasaImp>19</TasaImp><FchDoc>2000-01-01</FchDoc><RUTDoc>76192083-9</RUTDoc>%s<MntNeto>%d</MntNeto><MntIVA>%d</MntIVA>%s<MntTotal>%d</MntTotal></Detalle>`,
			docCode,
			strings.TrimSpace(entry.Folio),
			mntExeXML,
			entry.MontoNeto,
			mntIVA,
			extra,
			mntTotal,
		))

		summaryRow, ok := summaryByDoc[docCode]
		if !ok {
			summaryRow = &summaryTotals{}
			summaryByDoc[docCode] = summaryRow
		}
		summaryRow.TotDoc++
		summaryRow.TotMntExe += entry.MontoExento
		summaryRow.TotMntNeto += entry.MontoNeto
		summaryRow.TotMntIVA += mntIVA
		summaryRow.TotMntTotal += mntTotal
		if hasUsoComun {
			summaryRow.TotIVAUsoComun += ivaUsoComun
			summaryRow.TotCredIVAUsoComun += credIVAUsoComun
			if !summaryRow.HasFctProp {
				summaryRow.FctProp = fctProp
				summaryRow.HasFctProp = true
			}
		}
		if entry.CodIVAnoRec == "4" {
			summaryRow.TotOpIVANoRec4++
			summaryRow.TotMntIVANoRec4 += iva
		}
		if entry.CodOtroImp == "15" {
			summaryRow.TotMntImp15 += iva
			summaryRow.TotIVARetTotal += iva
		}
	}

	docCodes := make([]string, 0, len(summaryByDoc))
	for code := range summaryByDoc {
		docCodes = append(docCodes, code)
	}
	slices.Sort(docCodes)

	resumen := make([]string, 0, len(docCodes))
	for _, code := range docCodes {
		r := summaryByDoc[code]
		extraSummary := ""
		if r.TotIVAUsoComun > 0 {
			extraSummary += fmt.Sprintf(`<TotIVAUsoComun>%d</TotIVAUsoComun>`, r.TotIVAUsoComun)
			if r.HasFctProp {
				extraSummary += fmt.Sprintf(`<FctProp>%.4g</FctProp>`, r.FctProp)
			}
			extraSummary += fmt.Sprintf(`<TotCredIVAUsoComun>%d</TotCredIVAUsoComun>`, r.TotCredIVAUsoComun)
		}
		if r.TotOpIVANoRec4 > 0 {
			extraSummary += fmt.Sprintf(`<TotIVANoRec><CodIVANoRec>4</CodIVANoRec><TotOpIVANoRec>%d</TotOpIVANoRec><TotMntIVANoRec>%d</TotMntIVANoRec></TotIVANoRec>`, r.TotOpIVANoRec4, r.TotMntIVANoRec4)
		}
		if r.TotMntImp15 > 0 {
			extraSummary += fmt.Sprintf(`<TotOtrosImp><CodImp>15</CodImp><TotMntImp>%d</TotMntImp></TotOtrosImp>`, r.TotMntImp15)
		}
		if r.TotIVARetTotal > 0 {
			extraSummary += fmt.Sprintf(`<TotIVARetTotal>%d</TotIVARetTotal>`, r.TotIVARetTotal)
		}
		resumen = append(resumen, fmt.Sprintf(
			`<TotalesPeriodo><TpoDoc>%s</TpoDoc><TotDoc>%d</TotDoc><TotMntExe>%d</TotMntExe><TotMntNeto>%d</TotMntNeto><TotMntIVA>%d</TotMntIVA>%s<TotMntTotal>%d</TotMntTotal></TotalesPeriodo>`,
			code, r.TotDoc, r.TotMntExe, r.TotMntNeto, r.TotMntIVA, extraSummary, r.TotMntTotal,
		))
	}

	tmstFirma := time.Now().Format("2006-01-02T15:04:05")
	xmlToSign := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<LibroCompraVenta xmlns="http://www.sii.cl/SiiDte" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.sii.cl/SiiDte LibroCV_v10.xsd" version="1.0">
  <EnvioLibro ID="%s">
    <Caratula>
      <RutEmisorLibro>%s</RutEmisorLibro>
      <RutEnvia>%s</RutEnvia>
      <PeriodoTributario>%s</PeriodoTributario>
      <FchResol>%s</FchResol>
      <NroResol>%s</NroResol>
      <TipoOperacion>%s</TipoOperacion>
      <TipoLibro>%s</TipoLibro>
      <TipoEnvio>%s</TipoEnvio>
      <FolioNotificacion>%d</FolioNotificacion>
    </Caratula>
    <ResumenPeriodo>%s</ResumenPeriodo>
    %s
    <TmstFirma>%s</TmstFirma>
  </EnvioLibro>
  <Signature xmlns="http://www.w3.org/2000/09/xmldsig#">
    <SignedInfo>
      <CanonicalizationMethod Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/>
      <SignatureMethod Algorithm="http://www.w3.org/2000/09/xmldsig#rsa-sha1"/>
      <Reference URI="#%s">
        <Transforms>
          <Transform Algorithm="http://www.w3.org/2000/09/xmldsig#enveloped-signature"/>
        </Transforms>
        <DigestMethod Algorithm="http://www.w3.org/2000/09/xmldsig#sha1"/>
        <DigestValue></DigestValue>
      </Reference>
    </SignedInfo>
    <SignatureValue></SignatureValue>
    <KeyInfo>
      <KeyValue></KeyValue>
      <X509Data>
        <X509Certificate></X509Certificate>
      </X509Data>
    </KeyInfo>
  </Signature>
</LibroCompraVenta>`,
		libroID,
		helpers_sii.FormatRut(certification.RutEmisor),
		helpers_sii.FormatRut(rutLegalAgent),
		periodoTributario,
		fechaResolucion,
		nroResolucion,
		tipoOperacion,
		tipoLibro,
		tipoEnvio,
		folioNotificacionInt,
		strings.Join(resumen, ""),
		strings.Join(detalles, ""),
		tmstFirma,
		libroID,
	)

	libroUTF8, err := helpers_sii.ForceUTF8(xmlToSign)
	if err != nil {
		return "", fmt.Errorf("normalize purchase book xml UTF-8: %w", err)
	}
	signedXML, err := helpers_sii.SignXMLSimpleWithPKCS12(libroUTF8, certification, "EnvioLibro")
	if err != nil {
		return "", fmt.Errorf("sign purchase book xml: %w", err)
	}
	return signedXML, nil
}

func saveEnvioXMLFile(certificationID, xmlContent string) (string, error) {
	xmlDir := "xmls"
	if err := os.MkdirAll(xmlDir, 0755); err != nil {
		return "", fmt.Errorf("create xmls directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	fileName := fmt.Sprintf("envio_%s_%s.xml", certificationID, timestamp)
	filePath := filepath.Join(xmlDir, fileName)

	if err := os.WriteFile(filePath, []byte(xmlContent), 0644); err != nil {
		return "", fmt.Errorf("write XML file: %w", err)
	}

	return filePath, nil
}

func saveSalesBookXMLFile(certificationID, xmlContent string) (string, error) {
	xmlDir := "xmls"
	if err := os.MkdirAll(xmlDir, 0755); err != nil {
		return "", fmt.Errorf("create xmls directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	fileName := fmt.Sprintf("libro_ventas_%s_%s.xml", certificationID, timestamp)
	filePath := filepath.Join(xmlDir, fileName)

	if err := os.WriteFile(filePath, []byte(xmlContent), 0644); err != nil {
		return "", fmt.Errorf("write sales book XML file: %w", err)
	}

	return filePath, nil
}

func savePurchaseBookXMLFile(certificationID, xmlContent string) (string, error) {
	xmlDir := "xmls"
	if err := os.MkdirAll(xmlDir, 0755); err != nil {
		return "", fmt.Errorf("create xmls directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	fileName := fmt.Sprintf("libro_compras_%s_%s.xml", certificationID, timestamp)
	filePath := filepath.Join(xmlDir, fileName)

	if err := os.WriteFile(filePath, []byte(xmlContent), 0644); err != nil {
		return "", fmt.Errorf("write purchase book XML file: %w", err)
	}

	return filePath, nil
}

func saveEtapa2EnvioXMLFile(certificationID, xmlContent string) (string, error) {
	xmlDir := "xmls"
	if err := os.MkdirAll(xmlDir, 0755); err != nil {
		return "", fmt.Errorf("create xmls directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	fileName := fmt.Sprintf("envio_etapa2_%s_%s.xml", certificationID, timestamp)
	filePath := filepath.Join(xmlDir, fileName)

	if err := os.WriteFile(filePath, []byte(xmlContent), 0644); err != nil {
		return "", fmt.Errorf("write stage 2 XML file: %w", err)
	}

	return filePath, nil
}

func saveEtapa2DTEXMLFile(certificationID string, documentType, folio int, xmlContent string) (string, error) {
	xmlDir := "xmls"
	if err := os.MkdirAll(xmlDir, 0755); err != nil {
		return "", fmt.Errorf("create xmls directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	fileName := fmt.Sprintf("dte_etapa2_t%d_f%d_%s_%s.xml", documentType, folio, certificationID, timestamp)
	filePath := filepath.Join(xmlDir, fileName)

	if err := os.WriteFile(filePath, []byte(xmlContent), 0644); err != nil {
		return "", fmt.Errorf("write stage 2 dte XML file: %w", err)
	}

	return filePath, nil
}

func saveStage3XMLFile(certificationID, prefix, xmlContent string) (string, error) {
	xmlDir := "xmls"
	if err := os.MkdirAll(xmlDir, 0755); err != nil {
		return "", fmt.Errorf("create xmls directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	fileName := fmt.Sprintf("%s_%s_%s.xml", prefix, certificationID, timestamp)
	filePath := filepath.Join(xmlDir, fileName)

	if err := os.WriteFile(filePath, []byte(xmlContent), 0644); err != nil {
		return "", fmt.Errorf("write stage 3 XML file: %w", err)
	}

	return filePath, nil
}

func buildXMLArtifactKey(certificationID, localPath string) string {
	fileName := filepath.Base(localPath)
	return fmt.Sprintf("certifications/%s/%s", certificationID, fileName)
}

func purchaseDocTypeToCSVCode(tipo string) string {
	switch strings.ToUpper(strings.TrimSpace(tipo)) {
	case "FACTURA":
		return "30"
	case "FACTURA ELECTRONICA":
		return "33"
	case "FACTURA DE COMPRA ELECTRONICA":
		return "46"
	case "NOTA DE CREDITO":
		return "60"
	case "NOTA DE DEBITO":
		return "61"
	default:
		return ""
	}
}

func nextSalesBookPeriod(previousPeriod string, previousTrackID string) string {
	previousPeriod = strings.TrimSpace(previousPeriod)
	if previousPeriod == "" {
		if strings.TrimSpace(previousTrackID) != "" {
			return "1980-02"
		}
		return "1980-01"
	}

	parts := strings.Split(previousPeriod, "-")
	if len(parts) != 2 || parts[0] != "1980" {
		if strings.TrimSpace(previousTrackID) != "" {
			return "1980-02"
		}
		return "1980-01"
	}

	month, err := strconv.Atoi(parts[1])
	if err != nil || month < 1 || month > 12 {
		if strings.TrimSpace(previousTrackID) != "" {
			return "1980-02"
		}
		return "1980-01"
	}
	next := month + 1
	if next > 12 {
		next = 12
	}
	return fmt.Sprintf("1980-%02d", next)
}

func nextPurchaseBookPeriod(previousPeriod string, previousTrackID string) string {
	previousPeriod = strings.TrimSpace(previousPeriod)
	if previousPeriod == "" {
		if strings.TrimSpace(previousTrackID) != "" {
			return "2000-02"
		}
		return "2000-01"
	}

	parts := strings.Split(previousPeriod, "-")
	if len(parts) != 2 || parts[0] != "2000" {
		if strings.TrimSpace(previousTrackID) != "" {
			return "2000-02"
		}
		return "2000-01"
	}

	month, err := strconv.Atoi(parts[1])
	if err != nil || month < 1 || month > 12 {
		if strings.TrimSpace(previousTrackID) != "" {
			return "2000-02"
		}
		return "2000-01"
	}
	next := month + 1
	if next > 12 {
		next = 12
	}
	return fmt.Sprintf("2000-%02d", next)
}

func uploadFileToR2(ctx context.Context, r2Client interface {
	UploadFile(ctx context.Context, key string, body io.Reader, contentType string) error
}, localPath, objectKey, contentType string) error {
	file, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open local file %s: %w", localPath, err)
	}
	defer file.Close()

	if err := r2Client.UploadFile(ctx, objectKey, file, contentType); err != nil {
		return fmt.Errorf("upload %s to r2 key %s: %w", localPath, objectKey, err)
	}
	return nil
}

func uploadEnvioToSIIWithRetry(params map[string]string, xmlPath string, token string, env string, insecureTLS bool) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		response, err := helpers_sii.UploadEnvioDTEToSII(params, xmlPath, token, env, insecureTLS)
		if err == nil {
			return response, nil
		}
		lastErr = err

		errText := strings.ToLower(err.Error())
		retryable := strings.Contains(errText, "eof") ||
			strings.Contains(errText, "timeout") ||
			strings.Contains(errText, "connection reset") ||
			strings.Contains(errText, "broken pipe") ||
			strings.Contains(errText, "tls handshake") ||
			strings.Contains(errText, "dispatch upload request")
		if !retryable || attempt == 3 {
			break
		}

		time.Sleep(time.Duration(attempt*3) * time.Second)
	}

	return nil, fmt.Errorf("upload to sii after retries: %w", lastErr)
}

func resolveTrackReceivedAt(receptionDate string) string {
	receptionDate = strings.TrimSpace(receptionDate)
	if receptionDate == "" {
		return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}

	// Common SII datetime layouts observed in XML/HTML responses.
	layouts := []string{
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		time.RFC3339,
		"2006-01-02",
	}

	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, receptionDate); err == nil {
			return parsed.UTC().Format("2006-01-02T15:04:05.000Z")
		}
	}

	// Keep raw value if SII returns a custom format we do not recognize.
	return receptionDate
}

func validateEnvioCaratulaSummary(envioXML string) error {
	decoder := xml.NewDecoder(strings.NewReader(envioXML))
	decoder.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(strings.TrimSpace(charset)) {
		case "iso-8859-1", "iso8859-1", "latin1", "latin-1":
			return transform.NewReader(input, charmap.ISO8859_1.NewDecoder()), nil
		case "windows-1252", "cp1252":
			return transform.NewReader(input, charmap.Windows1252.NewDecoder()), nil
		default:
			return nil, fmt.Errorf("unsupported xml charset: %s", charset)
		}
	}

	inCaratula := false
	inSubTot := false
	inIdDoc := false
	currentSubType := 0
	carTotals := make(map[int]int)
	actualTotals := make(map[int]int)

	for {
		token, err := decoder.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("decode envio xml: %w", err)
		}

		switch t := token.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Caratula":
				inCaratula = true
			case "SubTotDTE":
				if inCaratula {
					inSubTot = true
					currentSubType = 0
				}
			case "IdDoc":
				if !inCaratula {
					inIdDoc = true
				}
			case "TpoDTE":
				if inSubTot {
					var raw string
					if err := decoder.DecodeElement(&raw, &t); err != nil {
						return fmt.Errorf("decode caratula TpoDTE: %w", err)
					}
					tipo, convErr := strconv.Atoi(strings.TrimSpace(raw))
					if convErr != nil {
						return fmt.Errorf("invalid caratula TpoDTE %q: %w", raw, convErr)
					}
					currentSubType = tipo
					continue
				}
			case "NroDTE":
				if inSubTot {
					var raw string
					if err := decoder.DecodeElement(&raw, &t); err != nil {
						return fmt.Errorf("decode caratula NroDTE: %w", err)
					}
					total, convErr := strconv.Atoi(strings.TrimSpace(raw))
					if convErr != nil {
						return fmt.Errorf("invalid caratula NroDTE %q: %w", raw, convErr)
					}
					if currentSubType == 0 {
						return fmt.Errorf("NroDTE without TpoDTE in caratula")
					}
					carTotals[currentSubType] = total
					continue
				}
			case "TipoDTE":
				if inIdDoc {
					var raw string
					if err := decoder.DecodeElement(&raw, &t); err != nil {
						return fmt.Errorf("decode documento TipoDTE: %w", err)
					}
					tipo, convErr := strconv.Atoi(strings.TrimSpace(raw))
					if convErr != nil {
						return fmt.Errorf("invalid documento TipoDTE %q: %w", raw, convErr)
					}
					actualTotals[tipo]++
					continue
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "SubTotDTE":
				inSubTot = false
				currentSubType = 0
			case "Caratula":
				inCaratula = false
			case "IdDoc":
				inIdDoc = false
			}
		}
	}

	if len(carTotals) == 0 {
		return fmt.Errorf("caratula without SubTotDTE")
	}

	for tipo, total := range actualTotals {
		if carTotals[tipo] != total {
			return fmt.Errorf("type %d summary mismatch: caratula=%d actual=%d", tipo, carTotals[tipo], total)
		}
	}
	for tipo, total := range carTotals {
		if actualTotals[tipo] != total {
			return fmt.Errorf("type %d summary mismatch: caratula=%d actual=%d", tipo, total, actualTotals[tipo])
		}
	}

	return nil
}
