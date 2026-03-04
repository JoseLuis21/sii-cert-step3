package controllers

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	domain_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/domain"
	helpers_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/helpers"
	"github.com/beevik/etree"
)

type processMessage struct {
	CertificationID string `json:"certificationId"`
	EnqueuedAt      string `json:"enqueuedAt"`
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
	rutResponde := stage3RutResponde(data, certification)

	var details strings.Builder
	for _, dte := range data.DTEs {
		status := 0
		glosa := "DTE Recibido OK"
		if helpers_sii.FormatRut(dte.RutRecep) != rutResponde {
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
		xmlEscape(rutResponde),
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
	rutResponde := stage3RutResponde(data, certification)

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
      </DocumentoRecibo>%s
    </Recibo>`,
			dte.TipoDTE, dte.Folio, dte.TipoDTE, dte.Folio, xmlEscape(dte.FchEmis), xmlEscape(dte.RutEmisor), xmlEscape(dte.RutRecep), dte.MntTotal, xmlEscape(helpers_sii.FormatRut(rutFirma)), tmst, signatureTemplate(fmt.Sprintf("LibreDTE_T%dF%d", dte.TipoDTE, dte.Folio))))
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
		xmlEscape(rutResponde),
		xmlEscape(helpers_sii.FormatRut(data.RutEmisor)),
		xmlEscape(strings.TrimSpace(certification.RazonSocialReceptor)),
		xmlEscape(strings.TrimSpace(certification.EmailReceptor)),
		tmst,
		recibos.String(),
		signatureTemplate("LibreDTE_SetDteRecibidos"),
	), nil
}

func buildStage3ResultadoDTEXML(data stage3ExchangeData, certification domain_certification.Certification, tmst string) string {
	rutResponde := stage3RutResponde(data, certification)

	var results strings.Builder
	for i, dte := range data.DTEs {
		status := 0
		glosa := "ACEPTADO OK"
		if helpers_sii.FormatRut(dte.RutRecep) != rutResponde {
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
		xmlEscape(rutResponde),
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

func stage3RutResponde(data stage3ExchangeData, certification domain_certification.Certification) string {
	if strings.TrimSpace(data.RutRecibe) != "" {
		return helpers_sii.FormatRut(data.RutRecibe)
	}
	return helpers_sii.FormatRut(certification.RutReceptor)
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
