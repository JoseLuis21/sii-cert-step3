package helpers_sii

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"log"
	"log/slog"
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	domain_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/domain"
	domain_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/domain"
	"github.com/beevik/etree"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

type SignedDTEForEnvio struct {
	TipoDTE int
	XML     string
}

// EnsureTedStructure crea la estructura TED en el documento si no existe
func EnsureTedStructure(docXML *etree.Document) *etree.Document {
	// Buscar si ya existe TED
	tedElem := docXML.FindElement(".//Documento//TED")
	if tedElem == nil {
		// Crear la estructura TED
		documento := docXML.FindElement(".//Documento")
		if documento != nil {
			ted := etree.NewElement("TED")
			dd := etree.NewElement("DD")
			dd.AddChild(etree.NewElement("RE"))
			dd.AddChild(etree.NewElement("TD"))
			dd.AddChild(etree.NewElement("F"))
			dd.AddChild(etree.NewElement("FE"))
			dd.AddChild(etree.NewElement("RR"))
			dd.AddChild(etree.NewElement("RSR"))
			dd.AddChild(etree.NewElement("MNT"))
			dd.AddChild(etree.NewElement("IT1"))
			dd.AddChild(etree.NewElement("TSTED"))
			ted.AddChild(dd)
			ted.AddChild(etree.NewElement("FRMT"))
			documento.AddChild(ted)
		}
	}
	return docXML
}

func RemoveNodes(xml *etree.Document, path string) *etree.Document {
	for _, e := range xml.FindElements(path) {
		if len(e.ChildElements()) == 0 {
			e.Parent().RemoveChildAt(e.Index())
		}
	}
	return xml
}

func SetNode(xml *etree.Document, path string, value string) *etree.Document {
	elem := xml.FindElement(path)
	if elem != nil {
		xml.FindElement(path).SetText(value)
	}
	return xml
}

func FormatRut(rut string) string {
	rut = strings.ToUpper(rut)
	rut = strings.ReplaceAll(rut, ".", "")

	// Si no tiene guion, agregarlo antes del último carácter
	if !strings.Contains(rut, "-") && len(rut) > 1 {
		rut = rut[:len(rut)-1] + "-" + rut[len(rut)-1:]
	}

	return rut
}

// updateXMLDeclaration updates the XML declaration to specify ISO-8859-1 encoding
func UpdateXMLDeclaration(xmlContent string) string {
	// Replace existing declaration or add new one
	if strings.HasPrefix(xmlContent, "<?xml") {
		// Find the end of the declaration
		endIdx := strings.Index(xmlContent, "?>")
		if endIdx != -1 {
			// Replace with new declaration
			return `<?xml version="1.0" encoding="ISO-8859-1"?>` + xmlContent[endIdx+2:]
		}
	}
	// If no declaration found, add one
	return `<?xml version="1.0" encoding="ISO-8859-1"?>` + xmlContent
}

func runXMLSecSignWithFallback(outputPath, keyPath, certPath, idAttrNode, nodeXPath, inputPath string) error {
	baseArgs := []string{
		"--sign",
		"--lax-key-search",
		"--enabled-key-data", "key-value,x509",
		"--privkey-pem", fmt.Sprintf("%s,%s", keyPath, certPath),
	}
	if idAttrNode != "" {
		baseArgs = append(baseArgs, "--id-attr:ID", idAttrNode)
	}
	if nodeXPath != "" {
		baseArgs = append(baseArgs, "--node-xpath", nodeXPath)
	}

	modernArgs := append([]string{}, baseArgs...)
	modernArgs = append(modernArgs,
		"--crypto", "openssl",
		"--output", outputPath,
		inputPath,
	)

	legacyArgs := append([]string{}, baseArgs...)
	legacyArgs = append(legacyArgs, "--output", outputPath, inputPath)

	attempts := []struct {
		name string
		args []string
	}{
		{name: "modern", args: modernArgs},
		{name: "legacy", args: legacyArgs},
	}

	var attemptErrors []string
	for _, attempt := range attempts {
		var stderr bytes.Buffer
		cmd := exec.Command("xmlsec1", attempt.args...)
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil {
			return nil
		}
		errText := strings.TrimSpace(stderr.String())
		if errText == "" {
			errText = "no stderr output"
		}
		attemptErrors = append(attemptErrors, fmt.Sprintf("%s=%s", attempt.name, errText))
	}

	return fmt.Errorf("error signing XML with xmlsec1 (%s)", strings.Join(attemptErrors, " | "))
}

func runOpenSSLCommand(args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.Command("openssl", args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errText := strings.TrimSpace(stderr.String())
		if errText == "" {
			errText = err.Error()
		}
		return fmt.Errorf("openssl %s: %s", strings.Join(args, " "), errText)
	}
	return nil
}

func runOpenSSLPKCS12WithLegacyFallback(baseArgs []string) error {
	withLegacy := append(append([]string{}, baseArgs...), "-legacy")
	if err := runOpenSSLCommand(withLegacy...); err == nil {
		return nil
	}
	return runOpenSSLCommand(baseArgs...)
}

func xmlLocalName(tag string) string {
	if idx := strings.Index(tag, ":"); idx >= 0 && idx < len(tag)-1 {
		return tag[idx+1:]
	}
	return tag
}

func signXMLAllSignatureTemplatesWithFallback(inputPath, outputPath, keyPath, certPath, defaultIDAttrNode string) error {
	rawXML, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("read xml before signing: %w", err)
	}

	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(rawXML); err != nil {
		return fmt.Errorf("parse xml before signing: %w", err)
	}

	signatures := doc.FindElements("//*[local-name()='Signature']")
	if len(signatures) == 0 {
		return runXMLSecSignWithFallback(outputPath, keyPath, certPath, strings.TrimSpace(defaultIDAttrNode), "", inputPath)
	}

	currentInput := inputPath
	for i, sig := range signatures {
		idAttrNode := strings.TrimSpace(defaultIDAttrNode)
		nodeXPath := ""

		reference := sig.FindElement(".//*[local-name()='Reference']")
		referenceID := ""
		if reference != nil {
			referenceID = strings.TrimPrefix(strings.TrimSpace(reference.SelectAttrValue("URI", "")), "#")
		}
		if referenceID != "" {
			nodeXPath = fmt.Sprintf("//*[local-name()='Signature' and ./*[local-name()='SignedInfo']/*[local-name()='Reference' and @URI='#%s']]", referenceID)
			target := doc.FindElement(fmt.Sprintf("//*[@ID='%s']", referenceID))
			if target != nil {
				if local := strings.TrimSpace(xmlLocalName(target.Tag)); local != "" {
					idAttrNode = local
				}
			}
		}

		stepOutput := outputPath
		if i < len(signatures)-1 {
			stepOutput = filepath.Join(filepath.Dir(outputPath), fmt.Sprintf("signed-step-%d.xml", i+1))
		}

		if err := runXMLSecSignWithFallback(stepOutput, keyPath, certPath, idAttrNode, nodeXPath, currentInput); err != nil {
			return fmt.Errorf("sign signature %d/%d: %w", i+1, len(signatures), err)
		}
		currentInput = stepOutput
	}

	return nil
}

// AddSignatureNodes agrega los nodos de firma XML necesarios
func AddSignatureNodes(prefix string, uri string) *etree.Element {
	// Signature Nodes
	elemSignature := etree.NewElement(prefix+"Signature").CreateAttr("xmlns", "http://www.w3.org/2000/09/xmldsig#").Element()
	elemSignedInfo := etree.NewElement("SignedInfo").Copy()
	elemCanonicalization := etree.NewElement("CanonicalizationMethod").CreateAttr("Algorithm", "http://www.w3.org/TR/2001/REC-xml-c14n-20010315").Element()
	elemSignatureMethod := etree.NewElement("SignatureMethod").CreateAttr("Algorithm", "http://www.w3.org/2000/09/xmldsig#rsa-sha1").Element()
	elemReference := etree.NewElement("Reference").CreateAttr("URI", "#"+uri).Element()
	elemTransforms := etree.NewElement("Transforms").Copy()
	elemTransform := etree.NewElement("Transform").CreateAttr("Algorithm", "http://www.w3.org/TR/2001/REC-xml-c14n-20010315").Element()
	elemDigestMethod := etree.NewElement("DigestMethod").CreateAttr("Algorithm", "http://www.w3.org/2000/09/xmldsig#sha1").Element()
	elemDigestValue := etree.NewElement("DigestValue").Copy()
	elemSignatureValue := etree.NewElement("SignatureValue").Copy()
	elemKeyInfo := etree.NewElement("KeyInfo").Copy()
	elemKeyValue := etree.NewElement("KeyValue").Copy()
	elemX509Data := etree.NewElement("X509Data").Copy()
	elemX509Certificate := etree.NewElement("X509Certificate").Copy()
	// Reference Section
	elemTransforms.AddChild(elemTransform)
	elemReference.AddChild(elemTransforms)
	elemReference.AddChild(elemDigestMethod)
	elemReference.AddChild(elemDigestValue)
	// X509Data Section
	elemKeyInfo.AddChild(elemKeyValue)
	elemKeyInfo.AddChild(elemX509Data)
	elemX509Data.AddChild(elemX509Certificate)
	// Signature Section
	elemSignedInfo.AddChild(elemCanonicalization)
	elemSignedInfo.AddChild(elemSignatureMethod)
	elemSignedInfo.AddChild(elemReference)
	elemSignature.AddChild(elemSignedInfo)
	elemSignature.AddChild(elemSignatureValue)
	elemSignature.AddChild(elemKeyInfo)
	return elemSignature
}

// ForceUTF8 forces a string to be valid UTF-8, recoding from Latin1/Windows-1252 if necessary
func ForceUTF8(s string) (string, error) {
	if utf8.ValidString(s) {
		return s, nil
	}
	// Si viene “infectado” con bytes latin1/cp1252, recodifica a UTF-8
	b := []byte(s)

	// prueba primero Windows-1252 (ese byte 145 es típico)
	out, err := charmap.Windows1252.NewDecoder().Bytes(b)
	if err == nil && utf8.Valid(out) {
		return string(out), nil
	}

	// fallback ISO-8859-1
	out, err = charmap.ISO8859_1.NewDecoder().Bytes(b)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(out) {
		return "", fmt.Errorf("still not valid UTF-8 after recode")
	}
	return string(out), nil
}

// Expresión regular para buscar Signature con o sin prefijo dsig:
var reEnvSig = regexp.MustCompile(`(?s)<(?:dsig:)?Signature[^>]*xmlns="http://www\.w3\.org/2000/09/xmldsig#"[^>]*>.*?</(?:dsig:)?Signature>`)

// Extrae la ÚLTIMA firma del EnvioDTE (la del SetDTE, no la del DTE interno)
func ExtractFirstEnvSignatureBlock(s string) (string, error) {
	matches := reEnvSig.FindAllString(s, -1)
	if len(matches) == 0 {
		return "", fmt.Errorf("Signature block not found in EnvioDTE")
	}
	// Retornar la última firma (la del SetDTE)
	return matches[len(matches)-1], nil
}

// Reemplaza la ÚLTIMA firma (la del SetDTE) con la firma procesada
func ReplaceFirstEnvSignatureBlock(original string, signedSig string) (string, error) {
	matches := reEnvSig.FindAllStringIndex(original, -1)
	if len(matches) == 0 {
		return "", fmt.Errorf("original Signature placeholder not found in EnvioDTE")
	}
	// Reemplazar solo la última firma (la del SetDTE)
	lastMatch := matches[len(matches)-1]
	return original[:lastMatch[0]] + signedSig + original[lastMatch[1]:], nil
}

// ConvertEncoding converts data between two character encodings
func ConvertEncoding(data []byte, fromEncoding, toEncoding *charmap.Charmap) ([]byte, error) {
	var t transform.Transformer
	if fromEncoding == nil {
		// UTF-8 input
		t = toEncoding.NewEncoder()
	} else if toEncoding == nil {
		// UTF-8 output
		t = fromEncoding.NewDecoder()
	} else {
		// Non-UTF-8 conversions
		t = transform.Chain(
			fromEncoding.NewDecoder(),
			toEncoding.NewEncoder(),
		)
	}
	reader := transform.NewReader(bytes.NewReader(data), t)
	return io.ReadAll(reader)
}

// Parametros para la caratula
func SetExtraParams(issuerCode string, legalAgentCode string) map[string]string {
	rutCompany := strings.Split(issuerCode, "-")
	rutSender := strings.Split(legalAgentCode, "-")
	return map[string]string{
		"rutSender":  rutSender[0],
		"dvSender":   rutSender[1],
		"rutCompany": rutCompany[0],
		"dvCompany":  rutCompany[1],
	}
}

var reSig = regexp.MustCompile(`(?s)<Signature\s+xmlns="http://www\.w3\.org/2000/09/xmldsig#">.*?</Signature>`)

func ExtractFirstSignatureBlock(s string) (string, error) {
	m := reSig.FindString(s)
	if m == "" {
		return "", fmt.Errorf("Signature block not found")
	}
	return m, nil
}

func ReplaceFirstSignatureBlock(original string, signedSig string) (string, error) {
	if !reSig.MatchString(original) {
		return "", fmt.Errorf("original Signature placeholder not found")
	}
	return reSig.ReplaceAllString(original, signedSig), nil
}

// Crea el documento base DTE para el xml con datos individuales.
func DocumentToXml(
	docString string,
	folio int,
	termPagoGlosa string,
	dirRecep string,
	mntNeto float64,
	iva float64,
	detalle []domain_sii.Detalle,
	dscRcgGlobal []domain_sii.DscRcgGlobal,
	cafBase64 string,
	rutEmisor string,
	tipoDTE int,
	fchEmis string,
	rutRecep string,
	rznSocRecep string,
	mntTotal int,
	nmbItem string,
) (string, error) {
	docXML := etree.NewDocument()
	docXML.CreateProcInst("xml", `version="1.0" encoding="ISO-8859-1"`)
	docXML.ReadFromString(docString)
	docXML.FindElement(".//Documento").CreateAttr("ID", ("DTE" + strconv.Itoa(folio)))

	// Asegurar que existe la estructura TED
	docXML = EnsureTedStructure(docXML)

	docXML = RemoveNodes(docXML, ".//DscRcgGlobal")
	docXML = RemoveNodes(docXML, ".//Referencia")
	docXML = RemoveNodes(docXML, ".//SubTotInfo")
	if tipoDTE != 39 && tipoDTE != 41 {
		docXML = SetNode(docXML, ".//Documento//Encabezado//IdDoc//TermPagoGlosa", strings.ReplaceAll(termPagoGlosa, "'", ""))
	}
	docXML = SetNode(docXML, ".//Documento//Encabezado//Receptor//DirRecep", strings.ReplaceAll(dirRecep, "'", ""))
	docXML = SetNode(docXML, ".//Documento//Encabezado//Totales//MntNeto", strconv.Itoa(int(math.Round(mntNeto))))
	docXML = SetNode(docXML, ".//Documento//Encabezado//Totales//IVA", strconv.Itoa(int(math.Round(iva))))

	// Detalle
	if qtyItem := docXML.FindElement(".//Documento//Detalle//QtyItem"); qtyItem != nil {
		for index, e := range docXML.FindElements(".//Documento//Detalle//QtyItem") {
			e.SetText(fmt.Sprintf("%.6f", detalle[index].QtyItem))
		}
	}
	if prcItem := docXML.FindElement(".//Documento//Detalle//PrcItem"); prcItem != nil {
		for index, e := range docXML.FindElements(".//Documento//Detalle//PrcItem") {
			e.SetText(fmt.Sprintf("%.6f", detalle[index].PrcItem))
		}
	}
	// DscRcgGlobal
	if valorDr := docXML.FindElement(".//Documento//DscRcgGlobal//ValorDR"); valorDr != nil {
		for index, e := range docXML.FindElements(".//Documento//DscRcgGlobal//ValorDR") {
			e.SetText(strconv.Itoa(int(math.Round(dscRcgGlobal[index].ValorDR))))
		}
	}

	tmstFirma := time.Now().Format("2006-01-02T15:04:05")
	docXML.FindElement(".//Documento//TmstFirma").SetText(tmstFirma)

	elemSignature := AddSignatureNodes("", "DTE"+strconv.Itoa(folio))
	docXML.AddChild(elemSignature)
	docXML.IndentTabs()

	// Crear el nodo DTE sin namespace (hereda del EnvioDTE padre)
	elemDTE := etree.NewElement("DTE")
	elemDTE.CreateAttr("version", "1.0")
	for _, e := range docXML.FindElements(".//Documento") {
		elemDTE.InsertChildAt(e.Index()+2, e.Copy())
	}
	for _, e := range docXML.FindElements(".//Signature") {
		elemDTE.InsertChildAt(e.Index(), e.Copy())
	}

	docFinalXML := etree.NewDocument()
	docFinalXML.SetRoot(elemDTE)

	docString, err := CreateTedSafeXMLString(
		docFinalXML,
		rutEmisor,
		tipoDTE,
		folio,
		fchEmis,
		rutRecep,
		rznSocRecep,
		mntTotal,
		nmbItem,
		cafBase64,
	)
	if err != nil {
		log.Println("error in stamp.Create: ", err.Error())
		return "", err
	}

	return docString, nil
}

// DocumentXmlSignatureOnly firma solo el DTE (Documento) y retorna el XML firmado sin sobre EnvioDTE/EnvioBOLETA.
func DocumentXmlSignatureOnly(docString string, cpnModel domain_certification.Certification) (string, error) {
	// Create temporary directory for signing operations
	tmpDir, err := os.MkdirTemp("", "dte-sign-only-*")
	if err != nil {
		slog.Error(fmt.Sprintf("error creating temp directory: %v", err))
		return "", fmt.Errorf("error creating temp directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// Certificate / key paths
	pfxPath := filepath.Join(tmpDir, "cert.pfx")
	certLeafRawPath := filepath.Join(tmpDir, "cert_leaf_raw.pem")
	certLeafPath := filepath.Join(tmpDir, "cert_leaf.pem")
	keyPemPath := filepath.Join(tmpDir, "key.pem")
	keyRsaPath := filepath.Join(tmpDir, "key_rsa.pem")

	// XML paths
	xmlPath := filepath.Join(tmpDir, "document.xml")
	xmlSignedPath := filepath.Join(tmpDir, "signed.xml")

	// Decode certificate from base64
	certBytes, err := base64.StdEncoding.DecodeString(cpnModel.CertificadoBase64)
	if err != nil {
		slog.Error(fmt.Sprintf("error decoding certificate from base64: %v", err))
		return "", fmt.Errorf("error decoding certificate from base64: %w", err)
	}

	// Write certificate to file
	if err := os.WriteFile(pfxPath, certBytes, 0600); err != nil {
		slog.Error(fmt.Sprintf("error writing certificate file: %v", err))
		return "", fmt.Errorf("error writing certificate file: %w", err)
	}

	// xmlsec1 expects UTF-8 with proper encoding declaration
	docStringForSigning := strings.Replace(docString, `encoding="ISO-8859-1"`, `encoding="UTF-8"`, 1)
	docStringForSigning, err = ForceUTF8(docStringForSigning)
	if err != nil {
		return "", fmt.Errorf("docString not UTF-8 before xmlsec: %w", err)
	}
	if err := os.WriteFile(xmlPath, []byte(docStringForSigning), 0644); err != nil {
		slog.Error(fmt.Sprintf("error writing XML document: %v", err))
		return "", fmt.Errorf("error writing XML document: %w", err)
	}

	certPassword := cpnModel.ClaveCertificado

	// Extract leaf certificate only (no CA chain)
	cmd := exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-clcerts", "-nokeys",
		"-out", certLeafRawPath,
		"-passin", fmt.Sprintf("pass:%s", certPassword),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error extracting leaf cert: %v", err))
		return "", fmt.Errorf("error extracting leaf cert: %w", err)
	}

	// Normalize cert to clean PEM without Bag Attributes.
	cmd = exec.Command("openssl", "x509",
		"-in", certLeafRawPath,
		"-out", certLeafPath,
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error normalizing leaf cert: %v", err))
		return "", fmt.Errorf("error normalizing leaf cert: %w", err)
	}

	// Extract private key only (no certs)
	cmd = exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-nocerts", "-nodes",
		"-out", keyPemPath,
		"-passin", fmt.Sprintf("pass:%s", certPassword),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error extracting private key: %v", err))
		return "", fmt.Errorf("error extracting private key: %w", err)
	}

	// Convert to traditional RSA private key (some xmlsec builds are picky)
	cmd = exec.Command("openssl", "pkey",
		"-in", keyPemPath,
		"-traditional",
		"-out", keyRsaPath,
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error converting key to traditional RSA: %v", err))
		return "", fmt.Errorf("error converting key to traditional RSA: %w", err)
	}

	// Sign DTE (Documento) only
	if err := runXMLSecSignWithFallback(
		xmlSignedPath,
		keyRsaPath,
		certLeafPath,
		"Documento",
		"/*[local-name()='DTE']/*[local-name()='Signature']",
		xmlPath,
	); err != nil {
		slog.Error(fmt.Sprintf("error signing XML with xmlsec1: %v", err))
		return "", err
	}

	// Read signed DTE XML
	signedXmlBytes, err := os.ReadFile(xmlSignedPath)
	if err != nil {
		slog.Error(fmt.Sprintf("error reading signed XML: %v", err))
		return "", fmt.Errorf("error reading signed XML: %w", err)
	}

	signedDteXML := string(signedXmlBytes)
	sigBlock, err := ExtractFirstSignatureBlock(signedDteXML)
	if err != nil {
		return "", fmt.Errorf("extract Signature block: %w", err)
	}

	// Inject xmlsec-generated signature into original XML (preserves CAF/TED structure)
	docStringForSigning, err = ReplaceFirstSignatureBlock(docStringForSigning, sigBlock)
	if err != nil {
		return "", fmt.Errorf("replace Signature block: %w", err)
	}

	finalXmlBytes, err := ConvertEncoding([]byte(docStringForSigning), nil, charmap.ISO8859_1)
	if err != nil {
		return "", fmt.Errorf("encode signed DTE XML to ISO-8859-1: %w", err)
	}

	return UpdateXMLDeclaration(string(finalXmlBytes)), nil
}

// BuildAndSignEnvioDTEFromSignedDocuments arma y firma un solo EnvioDTE con multiples DTE ya firmados.
func BuildAndSignEnvioDTEFromSignedDocuments(
	signedDocuments []SignedDTEForEnvio,
	rutReceptor string,
	cpnModel domain_certification.Certification,
) (string, error) {
	if len(signedDocuments) == 0 {
		return "", fmt.Errorf("signed documents list is empty")
	}

	rutLegalAgent, err := GetRutLegalAgentFromCertificate(cpnModel.CertificadoBase64, cpnModel.ClaveCertificado)
	if err != nil {
		return "", fmt.Errorf("get rut legal agent from certificate: %w", err)
	}

	typeOrder := make([]int, 0, len(signedDocuments))
	typeTotals := make(map[int]int, len(signedDocuments))
	dtes := make([]string, 0, len(signedDocuments))

	for _, doc := range signedDocuments {
		if _, exists := typeTotals[doc.TipoDTE]; !exists {
			typeOrder = append(typeOrder, doc.TipoDTE)
		}
		typeTotals[doc.TipoDTE]++

		dteClean := strings.TrimSpace(doc.XML)
		dteClean = strings.TrimPrefix(dteClean, "\uFEFF")
		if strings.HasPrefix(dteClean, "<?xml") {
			if end := strings.Index(dteClean, "?>"); end != -1 {
				dteClean = strings.TrimSpace(dteClean[end+2:])
			}
		}

		// Cada DTE firmado viene en ISO-8859-1. Para firmar SetDTE con xmlsec,
		// el sobre temporal debe ser UTF-8 válido.
		dteUTF8Bytes, convErr := ConvertEncoding([]byte(dteClean), charmap.ISO8859_1, nil)
		if convErr != nil {
			return "", fmt.Errorf("convert signed DTE to UTF-8 for tipo %d: %w", doc.TipoDTE, convErr)
		}
		dteUTF8, convErr := ForceUTF8(string(dteUTF8Bytes))
		if convErr != nil {
			return "", fmt.Errorf("normalize signed DTE UTF-8 for tipo %d: %w", doc.TipoDTE, convErr)
		}

		dtes = append(dtes, dteUTF8)
	}

	subTotals := make([]string, 0, len(typeOrder))
	for _, tipo := range typeOrder {
		subTotals = append(subTotals, fmt.Sprintf(
			`<SubTotDTE><TpoDTE>%d</TpoDTE><NroDTE>%d</NroDTE></SubTotDTE>`,
			tipo,
			typeTotals[tipo],
		))
	}

	tmstFirmaEnv := time.Now().Format("2006-01-02T15:04:05")
	envio := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<EnvioDTE xmlns:envio="http://www.sii.cl/SiiDte" xmlns:dsig="http://www.w3.org/2000/09/xmldsig#" xmlns="http://www.sii.cl/SiiDte" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.sii.cl/SiiDte EnvioDTE_v10.xsd" version="1.0"><SetDTE ID="DTE_SetDoc"><Caratula version="1.0"><RutEmisor>%s</RutEmisor><RutEnvia>%s</RutEnvia><RutReceptor>%s</RutReceptor><FchResol>%s</FchResol><NroResol>%s</NroResol><TmstFirmaEnv>%s</TmstFirmaEnv>%s</Caratula>%s</SetDTE><Signature xmlns="http://www.w3.org/2000/09/xmldsig#"><SignedInfo><CanonicalizationMethod Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/><SignatureMethod Algorithm="http://www.w3.org/2000/09/xmldsig#rsa-sha1"/><Reference URI="#DTE_SetDoc"><Transforms><Transform Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/></Transforms><DigestMethod Algorithm="http://www.w3.org/2000/09/xmldsig#sha1"/><DigestValue/></Reference></SignedInfo><SignatureValue/><KeyInfo><KeyValue/><X509Data><X509Certificate/></X509Data></KeyInfo></Signature></EnvioDTE>`,
		FormatRut(cpnModel.RutEmisor),
		rutLegalAgent,
		FormatRut(rutReceptor),
		cpnModel.ResolutionDate,
		cpnModel.ResolutionNumber,
		tmstFirmaEnv,
		strings.Join(subTotals, ""),
		strings.Join(dtes, ""),
	)
	envio, err = ForceUTF8(envio)
	if err != nil {
		return "", fmt.Errorf("normalize envio XML UTF-8 before signing: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "envio-set-sign-*")
	if err != nil {
		return "", fmt.Errorf("error creating temp directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	pfxPath := filepath.Join(tmpDir, "cert.pfx")
	certLeafRawPath := filepath.Join(tmpDir, "cert_leaf_raw.pem")
	certLeafPath := filepath.Join(tmpDir, "cert_leaf.pem")
	keyPemPath := filepath.Join(tmpDir, "key.pem")
	keyRsaPath := filepath.Join(tmpDir, "key_rsa.pem")
	xmlPath := filepath.Join(tmpDir, "envio-dte.xml")
	xmlSignedPath := filepath.Join(tmpDir, "envio-dte-signed.xml")

	certBytes, err := base64.StdEncoding.DecodeString(cpnModel.CertificadoBase64)
	if err != nil {
		return "", fmt.Errorf("error decoding certificate from base64: %w", err)
	}
	if err := os.WriteFile(pfxPath, certBytes, 0600); err != nil {
		return "", fmt.Errorf("error writing certificate file: %w", err)
	}

	cmd := exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-clcerts", "-nokeys",
		"-out", certLeafRawPath,
		"-passin", fmt.Sprintf("pass:%s", cpnModel.ClaveCertificado),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("error extracting leaf cert: %w", err)
	}
	cmd = exec.Command("openssl", "x509",
		"-in", certLeafRawPath,
		"-out", certLeafPath,
	)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("error normalizing leaf cert: %w", err)
	}
	cmd = exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-nocerts", "-nodes",
		"-out", keyPemPath,
		"-passin", fmt.Sprintf("pass:%s", cpnModel.ClaveCertificado),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("error extracting private key: %w", err)
	}
	cmd = exec.Command("openssl", "pkey",
		"-in", keyPemPath,
		"-traditional",
		"-out", keyRsaPath,
	)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("error converting key to traditional RSA: %w", err)
	}

	if err := os.WriteFile(xmlPath, []byte(envio), 0644); err != nil {
		return "", fmt.Errorf("error writing envelope XML: %w", err)
	}

	if err := runXMLSecSignWithFallback(
		xmlSignedPath,
		keyRsaPath,
		certLeafPath,
		"SetDTE",
		"/*[local-name()='EnvioDTE']/*[local-name()='Signature']",
		xmlPath,
	); err != nil {
		return "", err
	}

	signedXmlBytes, err := os.ReadFile(xmlSignedPath)
	if err != nil {
		return "", fmt.Errorf("error reading signed envelope XML: %w", err)
	}

	envSigBlock, err := ExtractFirstEnvSignatureBlock(string(signedXmlBytes))
	if err != nil {
		return "", fmt.Errorf("extract EnvioDTE dsig:Signature: %w", err)
	}

	envio, err = ReplaceFirstEnvSignatureBlock(envio, envSigBlock)
	if err != nil {
		return "", fmt.Errorf("replace EnvioDTE dsig:Signature: %w", err)
	}

	finalXmlBytes, err := ConvertEncoding([]byte(envio), nil, charmap.ISO8859_1)
	if err != nil {
		return "", fmt.Errorf("encode final XML to ISO-8859-1: %w", err)
	}

	return UpdateXMLDeclaration(string(finalXmlBytes)), nil
}

func soapRequest(url string, body []byte, insecureTLS bool) ([]byte, error) {
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: insecureTLS, MinVersion: tls.VersionTLS12},
		},
	}

	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create soap request: %w", err)
	}
	req.Header.Set("Content-Type", "text/xml;charset=UTF-8")
	req.Header.Set("Accept", "application/xml")
	req.Header.Set("SOAPAction", "")
	req.Header.Set("Connection", "close")

	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dispatch soap request: %w", err)
	}
	defer res.Body.Close()

	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("read soap response: %w", err)
	}
	return data, nil
}

func signSeedXML(seedXML string, certBase64 string, password string) (string, error) {
	tmpDir, err := os.MkdirTemp("", "seed-sign-*")
	if err != nil {
		return "", fmt.Errorf("create temp directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	pfxPath := filepath.Join(tmpDir, "cert.pfx")
	certLeafRawPath := filepath.Join(tmpDir, "cert_leaf_raw.pem")
	certLeafPath := filepath.Join(tmpDir, "cert_leaf.pem")
	keyPemPath := filepath.Join(tmpDir, "key.pem")
	keyRsaPath := filepath.Join(tmpDir, "key_rsa.pem")
	xmlPath := filepath.Join(tmpDir, "seed.xml")
	xmlSignedPath := filepath.Join(tmpDir, "seed-signed.xml")

	certBytes, err := base64.StdEncoding.DecodeString(certBase64)
	if err != nil {
		return "", fmt.Errorf("decode certificate: %w", err)
	}
	if err := os.WriteFile(pfxPath, certBytes, 0600); err != nil {
		return "", fmt.Errorf("write certificate: %w", err)
	}

	cmd := exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-clcerts", "-nokeys",
		"-out", certLeafRawPath,
		"-passin", fmt.Sprintf("pass:%s", password),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("extract leaf cert: %w", err)
	}
	cmd = exec.Command("openssl", "x509", "-in", certLeafRawPath, "-out", certLeafPath)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("normalize leaf cert: %w", err)
	}
	cmd = exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-nocerts", "-nodes",
		"-out", keyPemPath,
		"-passin", fmt.Sprintf("pass:%s", password),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("extract private key: %w", err)
	}
	cmd = exec.Command("openssl", "pkey", "-in", keyPemPath, "-traditional", "-out", keyRsaPath)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("convert private key: %w", err)
	}

	seedXML, err = ForceUTF8(seedXML)
	if err != nil {
		return "", fmt.Errorf("normalize seed XML UTF-8: %w", err)
	}
	if err := os.WriteFile(xmlPath, []byte(seedXML), 0644); err != nil {
		return "", fmt.Errorf("write seed XML: %w", err)
	}

	if err := runXMLSecSignWithFallback(xmlSignedPath, keyRsaPath, certLeafPath, "", "", xmlPath); err != nil {
		return "", err
	}

	signedBytes, err := os.ReadFile(xmlSignedPath)
	if err != nil {
		return "", fmt.Errorf("read signed seed XML: %w", err)
	}
	return string(signedBytes), nil
}

func extractXMLNodeText(xmlPayload string, path string) (string, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromString(strings.TrimSpace(xmlPayload)); err != nil {
		return "", fmt.Errorf("parse xml payload: %w", err)
	}
	elem := doc.FindElement(path)
	if elem == nil {
		return "", fmt.Errorf("xml path not found: %s", path)
	}
	return strings.TrimSpace(elem.Text()), nil
}

func GetSIIToken(certBase64 string, password string, env string, insecureTLS bool) (string, error) {
	seedURL := domain_sii.SeedURLCert
	tokenURL := domain_sii.TokenURLCert
	if strings.EqualFold(strings.TrimSpace(env), "production") {
		seedURL = domain_sii.SeedURLProd
		tokenURL = domain_sii.TokenURLProd
	}

	seedResponse, err := soapRequest(seedURL, []byte(strings.TrimSpace(domain_sii.SeedTemplate)), insecureTLS)
	if err != nil {
		return "", err
	}

	var seedPayload domain_sii.Seed
	if err := xml.Unmarshal(seedResponse, &seedPayload); err != nil {
		return "", fmt.Errorf("unmarshal seed response: %w", err)
	}
	semilla, err := extractXMLNodeText(seedPayload.Body.GetSeedResponse.GetSeedReturn, ".//SEMILLA")
	if err != nil {
		return "", err
	}

	pszXML := strings.Replace(domain_sii.PszXML, "@seed", semilla, 1)
	pszSigned, err := signSeedXML(pszXML, certBase64, password)
	if err != nil {
		return "", fmt.Errorf("sign seed XML: %w", err)
	}

	tokenEnvelope := strings.Replace(domain_sii.TokenTemplate, "@pszXML", pszSigned, 1)
	tokenResponse, err := soapRequest(tokenURL, []byte(strings.TrimSpace(tokenEnvelope)), insecureTLS)
	if err != nil {
		return "", err
	}

	var tokenPayload domain_sii.Token
	if err := xml.Unmarshal(tokenResponse, &tokenPayload); err != nil {
		return "", fmt.Errorf("unmarshal token response: %w", err)
	}
	token, err := extractXMLNodeText(tokenPayload.Body.GetTokenResponse.GetTokenReturn, ".//TOKEN")
	if err != nil {
		glosa, glosaErr := extractXMLNodeText(tokenPayload.Body.GetTokenResponse.GetTokenReturn, ".//GLOSA")
		if glosaErr == nil && glosa != "" {
			return "", fmt.Errorf("sii token error: %s", glosa)
		}
		return "", err
	}
	return token, nil
}

func CreateXMLFormFile(w *multipart.Writer, filename string) (io.Writer, error) {
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, "archivo", filename))
	h.Set("Content-Type", "text/xml")
	return w.CreatePart(h)
}

func UploadEnvioDTEToSII(params map[string]string, xmlPath string, token string, env string, insecureTLS bool) ([]byte, error) {
	url := domain_sii.UploadURLCert

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, val := range params {
		if err := writer.WriteField(key, val); err != nil {
			return nil, fmt.Errorf("write form field %s: %w", key, err)
		}
	}

	file, err := os.Open(xmlPath)
	if err != nil {
		return nil, fmt.Errorf("open envio xml: %w", err)
	}
	defer file.Close()

	xmlFile, err := CreateXMLFormFile(writer, filepath.Base(xmlPath))
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(xmlFile, file); err != nil {
		return nil, fmt.Errorf("copy xml file to multipart: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("close multipart writer: %w", err)
	}

	bodyBytes := body.Bytes()
	contentType := writer.FormDataContentType()

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		transport := &http.Transport{
			TLSClientConfig:       &tls.Config{InsecureSkipVerify: insecureTLS, MinVersion: tls.VersionTLS12},
			ForceAttemptHTTP2:     false,
			DisableKeepAlives:     true,
			DisableCompression:    true,
			TLSHandshakeTimeout:   30 * time.Second,
			ResponseHeaderTimeout: 90 * time.Second,
			ExpectContinueTimeout: 0,
			IdleConnTimeout:       1 * time.Second,
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: -1,
			}).DialContext,
		}

		client := &http.Client{
			Timeout: 120 * time.Second,
			Transport: transport,
		}

		req, err := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("create upload request: %w", err)
		}
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Cookie", "TOKEN="+token)
		req.Header.Set("User-Agent", "Mozilla/4.0 ( compatible; PROG 1.0; Windows NT)")
		req.Header.Set("Accept", "application/xml,text/xml;q=0.9,*/*;q=0.8")
		req.Header.Set("Connection", "close")
		req.ContentLength = int64(len(bodyBytes))
		req.Close = true

		res, err := client.Do(req)
		if err != nil {
			transport.CloseIdleConnections()
			lastErr = err
			errText := strings.ToLower(err.Error())
			if strings.Contains(errText, "eof") ||
				strings.Contains(errText, "connection reset") ||
				strings.Contains(errText, "broken pipe") ||
				strings.Contains(errText, "timeout") ||
				strings.Contains(errText, "tls handshake timeout") {
				if attempt < 3 {
					time.Sleep(time.Duration(attempt*2) * time.Second)
					continue
				}
			}
			return nil, fmt.Errorf("dispatch upload request: %w", err)
		}

		data, readErr := io.ReadAll(res.Body)
		_ = res.Body.Close()
		transport.CloseIdleConnections()
		if readErr != nil {
			lastErr = readErr
			if attempt < 3 {
				time.Sleep(time.Duration(attempt*2) * time.Second)
				continue
			}
			return nil, fmt.Errorf("read upload response: %w", readErr)
		}

		if res.StatusCode >= 400 {
			lastErr = fmt.Errorf("sii upload http status %d body=%s", res.StatusCode, strings.TrimSpace(string(data)))
			if attempt < 3 && res.StatusCode >= 500 {
				time.Sleep(time.Duration(attempt*2) * time.Second)
				continue
			}
			return nil, lastErr
		}

		return data, nil
	}

	return nil, fmt.Errorf("dispatch upload request after retries: %w", lastErr)
}

func QueryUploadStatus(companyCode string, trackID string, token string, env string, insecureTLS bool) (string, error) {
	url := domain_sii.QueryUploadURLCert
	if strings.EqualFold(strings.TrimSpace(env), "production") {
		url = domain_sii.QueryUploadURLProd
	}

	company := FormatRut(companyCode)
	parts := strings.Split(company, "-")
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid company code %q", companyCode)
	}

	query := domain_sii.QueryUploadTemplate
	query = strings.Replace(query, "@rut", parts[0], 1)
	query = strings.Replace(query, "@dv", parts[1], 1)
	query = strings.Replace(query, "@trackId", strings.TrimSpace(trackID), 1)
	query = strings.Replace(query, "@token", strings.TrimSpace(token), 1)

	response, err := soapRequest(url, []byte(strings.TrimSpace(query)), insecureTLS)
	if err != nil {
		return "", err
	}
	return string(response), nil
}

func ParseQueryUploadStatus(response string) (string, string) {
	defaultSummary := strings.TrimSpace(response)
	if normalized, err := ForceUTF8(defaultSummary); err == nil {
		defaultSummary = normalized
	}
	if len(defaultSummary) > 500 {
		defaultSummary = defaultSummary[:500]
	}

	soapDoc := etree.NewDocument()
	if err := soapDoc.ReadFromString(strings.TrimSpace(response)); err != nil {
		return "UNKNOWN", defaultSummary
	}

	inner := soapDoc.FindElement(".//getEstUpReturn")
	if inner == nil {
		return "UNKNOWN", defaultSummary
	}

	rawInner := strings.TrimSpace(inner.Text())
	if rawInner == "" {
		return "UNKNOWN", defaultSummary
	}

	innerDoc := etree.NewDocument()
	if err := innerDoc.ReadFromString(rawInner); err != nil {
		if normalized, convErr := ForceUTF8(rawInner); convErr == nil {
			if retryErr := innerDoc.ReadFromString(normalized); retryErr != nil {
				return "UNKNOWN", defaultSummary
			}
		} else {
			return "UNKNOWN", defaultSummary
		}
	}

	estado := "UNKNOWN"
	if e := innerDoc.FindElement(".//ESTADO"); e != nil {
		estado = strings.TrimSpace(e.Text())
		if estado == "" {
			estado = "UNKNOWN"
		}
	}

	accepted := ""
	rejected := ""
	repaired := ""
	if e := innerDoc.FindElement(".//ACEPTADOS"); e != nil {
		accepted = strings.TrimSpace(e.Text())
	}
	if e := innerDoc.FindElement(".//RECHAZADOS"); e != nil {
		rejected = strings.TrimSpace(e.Text())
	}
	if e := innerDoc.FindElement(".//REPAROS"); e != nil {
		repaired = strings.TrimSpace(e.Text())
	}

	summary := fmt.Sprintf("ESTADO=%s", estado)
	if accepted != "" || rejected != "" || repaired != "" {
		summary = fmt.Sprintf("%s ACEPTADOS=%s RECHAZADOS=%s REPAROS=%s", summary, accepted, rejected, repaired)
	}
	return estado, summary
}

// SignXMLSimpleWithPKCS12 signs an XML document using a PKCS#12 certificate and a basic xmlsec template.
func SignXMLSimpleWithPKCS12(xmlContent string, cpnModel domain_certification.Certification, idAttrNode string) (string, error) {
	tmpDir, err := os.MkdirTemp("", "xml-simple-sign-*")
	if err != nil {
		return "", fmt.Errorf("create temp directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	pfxPath := filepath.Join(tmpDir, "cert.pfx")
	xmlPath := filepath.Join(tmpDir, "input.xml")
	xmlSignedPath := filepath.Join(tmpDir, "signed.xml")

	certBytes, err := base64.StdEncoding.DecodeString(cpnModel.CertificadoBase64)
	if err != nil {
		return "", fmt.Errorf("decode certificate from base64: %w", err)
	}
	if err := os.WriteFile(pfxPath, certBytes, 0600); err != nil {
		return "", fmt.Errorf("write certificate file: %w", err)
	}

	xmlForSigning := strings.Replace(xmlContent, `encoding="ISO-8859-1"`, `encoding="UTF-8"`, 1)
	xmlForSigning, err = ForceUTF8(xmlForSigning)
	if err != nil {
		return "", fmt.Errorf("normalize xml UTF-8 before signing: %w", err)
	}
	if err := os.WriteFile(xmlPath, []byte(xmlForSigning), 0644); err != nil {
		return "", fmt.Errorf("write xml file: %w", err)
	}

	certLeafRawPath := filepath.Join(tmpDir, "cert_leaf_raw.pem")
	certLeafPath := filepath.Join(tmpDir, "cert_leaf.pem")
	keyPemPath := filepath.Join(tmpDir, "key.pem")
	keyRsaPath := filepath.Join(tmpDir, "key_rsa.pem")

	if err := runOpenSSLPKCS12WithLegacyFallback([]string{
		"pkcs12",
		"-in", pfxPath,
		"-clcerts", "-nokeys",
		"-out", certLeafRawPath,
		"-passin", fmt.Sprintf("pass:%s", cpnModel.ClaveCertificado),
	}); err != nil {
		return "", fmt.Errorf("simple xmlsec sign: extract cert: %w", err)
	}
	if err := runOpenSSLCommand("x509", "-in", certLeafRawPath, "-out", certLeafPath); err != nil {
		return "", fmt.Errorf("simple xmlsec sign: normalize cert: %w", err)
	}
	if err := runOpenSSLPKCS12WithLegacyFallback([]string{
		"pkcs12",
		"-in", pfxPath,
		"-nocerts", "-nodes",
		"-out", keyPemPath,
		"-passin", fmt.Sprintf("pass:%s", cpnModel.ClaveCertificado),
	}); err != nil {
		return "", fmt.Errorf("simple xmlsec sign: extract key: %w", err)
	}
	if err := runOpenSSLCommand("pkey", "-in", keyPemPath, "-traditional", "-out", keyRsaPath); err != nil {
		return "", fmt.Errorf("simple xmlsec sign: convert key: %w", err)
	}
	if err := signXMLAllSignatureTemplatesWithFallback(xmlPath, xmlSignedPath, keyRsaPath, certLeafPath, strings.TrimSpace(idAttrNode)); err != nil {
		return "", fmt.Errorf("simple xmlsec sign: %w", err)
	}

	signedBytes, err := os.ReadFile(xmlSignedPath)
	if err != nil {
		return "", fmt.Errorf("read signed xml: %w", err)
	}

	finalISO, err := ConvertEncoding(signedBytes, nil, charmap.ISO8859_1)
	if err != nil {
		return "", fmt.Errorf("encode signed xml ISO-8859-1: %w", err)
	}
	return UpdateXMLDeclaration(string(finalISO)), nil
}

// Firma el XML del documento DTE y retorna el XML firmado con el sobre incluido para llegar y enviar el dte
func DocumentXmlSignature(docString string, rutRecep string, tipoDte int, cpnModel domain_certification.Certification) (string, error) {
	// Create temporary directory for signing operations
	tmpDir, err := os.MkdirTemp("", "dte-sign-*")
	if err != nil {
		slog.Error(fmt.Sprintf("error creating temp directory: %v", err))
		return "", fmt.Errorf("error creating temp directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// Certificate / key paths
	pfxPath := filepath.Join(tmpDir, "cert.pfx")
	certLeafRawPath := filepath.Join(tmpDir, "cert_leaf_raw.pem")
	certLeafPath := filepath.Join(tmpDir, "cert_leaf.pem")
	keyPemPath := filepath.Join(tmpDir, "key.pem")
	keyRsaPath := filepath.Join(tmpDir, "key_rsa.pem")

	// XML paths
	xmlPath := filepath.Join(tmpDir, "document.xml")
	xmlSignedPath := filepath.Join(tmpDir, "signed.xml")

	// Decode certificate from base64
	certBytes, err := base64.StdEncoding.DecodeString(cpnModel.CertificadoBase64)
	if err != nil {
		slog.Error(fmt.Sprintf("error decoding certificate from base64: %v", err))
		return "", fmt.Errorf("error decoding certificate from base64: %w", err)
	}

	// Write certificate to file
	if err := os.WriteFile(pfxPath, certBytes, 0600); err != nil {
		slog.Error(fmt.Sprintf("error writing certificate file: %v", err))
		return "", fmt.Errorf("error writing certificate file: %w", err)
	}

	// DEBUG: validar UTF-8 antes de firmar DTE
	rawBytes := []byte(docString)
	slog.Info(
		"DEBUG DTE before xmlsec",
		"utf8_valid", utf8.Valid(rawBytes),
	)

	// Opcional: mostrar primer rune inválido
	for i := 0; i < len(rawBytes); i++ {
		if rawBytes[i] >= 0x80 {
			_, size := utf8.DecodeRune(rawBytes[i:])
			if size == 1 {
				slog.Warn("NON UTF8 byte detected",
					"byte", rawBytes[i],
					"index", i,
				)
				break
			}
		}
	}

	// Write XML document to file
	// IMPORTANT: xmlsec1 expects UTF-8 with proper encoding declaration
	// Convert the encoding declaration to UTF-8 for signing
	docStringForSigning := strings.Replace(docString, `encoding="ISO-8859-1"`, `encoding="UTF-8"`, 1)
	docStringForSigning, err = ForceUTF8(docStringForSigning)
	if err != nil {
		return "", fmt.Errorf("docString not UTF-8 before xmlsec: %w", err)
	}
	if err := os.WriteFile(xmlPath, []byte(docStringForSigning), 0644); err != nil {
		slog.Error(fmt.Sprintf("error writing XML document: %v", err))
		return "", fmt.Errorf("error writing XML document: %w", err)
	}

	certPassword := cpnModel.ClaveCertificado

	// --- Extract leaf cert and private key from PFX ---
	// 1A) Extract leaf certificate only (no CA chain)
	cmd := exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-clcerts", "-nokeys",
		"-out", certLeafRawPath,
		"-passin", fmt.Sprintf("pass:%s", certPassword),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error extracting leaf cert: %v", err))
		return "", fmt.Errorf("error extracting leaf cert: %w", err)
	}
	// Normalize cert to clean PEM without Bag Attributes (xmlsec 1.3.x strict parsing).
	cmd = exec.Command("openssl", "x509",
		"-in", certLeafRawPath,
		"-out", certLeafPath,
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error normalizing leaf cert: %v", err))
		return "", fmt.Errorf("error normalizing leaf cert: %w", err)
	}

	// 1B) Extract private key only (no certs)
	cmd = exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-nocerts", "-nodes",
		"-out", keyPemPath,
		"-passin", fmt.Sprintf("pass:%s", certPassword),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error extracting private key: %v", err))
		return "", fmt.Errorf("error extracting private key: %w", err)
	}

	// 1C) Convert to traditional RSA private key (some xmlsec builds are picky)
	cmd = exec.Command("openssl", "pkey",
		"-in", keyPemPath,
		"-traditional",
		"-out", keyRsaPath,
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error converting key to traditional RSA: %v", err))
		return "", fmt.Errorf("error converting key to traditional RSA: %w", err)
	}

	// --- Sign DTE (Documento) ---
	if err := runXMLSecSignWithFallback(
		xmlSignedPath,
		keyRsaPath,
		certLeafPath,
		"Documento",
		"/*[local-name()='DTE']/*[local-name()='Signature']",
		xmlPath,
	); err != nil {
		slog.Error(fmt.Sprintf("error signing XML with xmlsec1: %v", err))
		return "", err
	}

	// Read signed DTE XML
	signedXmlBytes, err := os.ReadFile(xmlSignedPath)
	if err != nil {
		slog.Error(fmt.Sprintf("error reading signed XML: %v", err))
		return "", fmt.Errorf("error reading signed XML: %w", err)
	}

	signedDteXML := string(signedXmlBytes)

	sigBlock, err := ExtractFirstSignatureBlock(signedDteXML)
	if err != nil {
		return "", fmt.Errorf("extract Signature block: %w", err)
	}

	//  docStringForSigning = tu XML original (con &apos; intacto)
	// Inyecta la firma firmada dentro del XML original
	docStringForSigning, err = ReplaceFirstSignatureBlock(docStringForSigning, sigBlock)
	if err != nil {
		return "", fmt.Errorf("replace Signature block: %w", err)
	}

	//  ESTE es el DTE firmado que debes seguir usando
	dteSigned := docStringForSigning

	// RESTAURAR el CAF original después de firmar
	// xmlsec1 canonicaliza y convierte &apos; a ' pero el FRMT se calculó sobre el CAF original
	tmstFirmaEnv := time.Now().Format("2006-01-02T15:04:05")
	rutLegalAgent, err := GetRutLegalAgentFromCertificate(cpnModel.CertificadoBase64, cpnModel.ClaveCertificado)
	if err != nil {
		return "", fmt.Errorf("get rut legal agent from certificate: %w", err)
	}

	cover := domain_sii.Caratula{
		RutEmisor:    FormatRut(cpnModel.RutEmisor),
		RutEnvia:     rutLegalAgent,
		RutReceptor:  FormatRut(rutRecep),
		FchResol:     cpnModel.ResolutionDate,
		NroResol:     cpnModel.ResolutionNumber,
		TmstFirmaEnv: tmstFirmaEnv,
		TpoDte:       strconv.Itoa(tipoDte),
		NroDte:       "1",
	}

	// Build EnvioDTE envelope
	// dteSigned es el XML del DTE ya firmado por xmlsec1 (NO lo parsees)
	tmstFirmaEnv = time.Now().Format("2006-01-02T15:04:05")

	cover = domain_sii.Caratula{
		RutEmisor:    FormatRut(cpnModel.RutEmisor),
		RutEnvia:     rutLegalAgent,
		RutReceptor:  FormatRut(rutRecep),
		FchResol:     cpnModel.ResolutionDate,
		NroResol:     cpnModel.ResolutionNumber,
		TmstFirmaEnv: tmstFirmaEnv,
		TpoDte:       strconv.Itoa(tipoDte),
		NroDte:       "1",
	}

	dteSignedClean := strings.TrimSpace(dteSigned)

	// Si viene con BOM UTF-8 (raro pero pasa)
	dteSignedClean = strings.TrimPrefix(dteSignedClean, "\uFEFF")

	// Quitar declaración XML si existe
	if strings.HasPrefix(dteSignedClean, "<?xml") {
		if end := strings.Index(dteSignedClean, "?>"); end != -1 {
			dteSignedClean = strings.TrimSpace(dteSignedClean[end+2:])
		}
	}

	// EnvioDTE template UTF-8 (xmlsec firma en UTF-8)
	// Formato exacto según XML aceptado por SII
	envio := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<EnvioDTE xmlns:envio="http://www.sii.cl/SiiDte" xmlns:dsig="http://www.w3.org/2000/09/xmldsig#" xmlns="http://www.sii.cl/SiiDte" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.sii.cl/SiiDte EnvioDTE_v10.xsd" version="1.0"><SetDTE ID="DTE_SetDoc"><Caratula version="1.0"><RutEmisor>%s</RutEmisor><RutEnvia>%s</RutEnvia><RutReceptor>%s</RutReceptor><FchResol>%s</FchResol><NroResol>%s</NroResol><TmstFirmaEnv>%s</TmstFirmaEnv><SubTotDTE><TpoDTE>%s</TpoDTE><NroDTE>%s</NroDTE></SubTotDTE></Caratula>%s</SetDTE><Signature xmlns="http://www.w3.org/2000/09/xmldsig#"><SignedInfo><CanonicalizationMethod Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/><SignatureMethod Algorithm="http://www.w3.org/2000/09/xmldsig#rsa-sha1"/><Reference URI="#DTE_SetDoc"><Transforms><Transform Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/></Transforms><DigestMethod Algorithm="http://www.w3.org/2000/09/xmldsig#sha1"/><DigestValue/></Reference></SignedInfo><SignatureValue/><KeyInfo><KeyValue/><X509Data><X509Certificate/></X509Data></KeyInfo></Signature></EnvioDTE>`,
		cover.RutEmisor,
		cover.RutEnvia,
		cover.RutReceptor,
		cover.FchResol,
		cover.NroResol,
		cover.TmstFirmaEnv,
		cover.TpoDte,
		cover.NroDte,
		dteSignedClean, //  DTE firmado va “verbatim”
	)

	tmpFolder, err := os.MkdirTemp("", "tmp")
	if err != nil {
		log.Println("error in os.MkdirTemp: ", err.Error())
		return "", err
	}
	defer os.RemoveAll(tmpFolder)

	//  DEFINE xmlPath2 AQUÍ (si no, te sale undefined)
	xmlPath2 := filepath.Join(tmpFolder, "envio-dte.xml")

	// escribir el envio para firmar SetDTE
	if err := os.WriteFile(xmlPath2, []byte(envio), 0644); err != nil {
		return "", err
	}

	// DON'T clean yet - keep UTF-8 valid for xmlsec1 signing
	// We'll clean after signing when converting to ISO-8859-1

	// --- Sign EnvioDTE (SetDTE) ---
	xmlPath2Signed := filepath.Join(tmpFolder, "envio-dte-signed.xml")
	if err := runXMLSecSignWithFallback(
		xmlPath2Signed,
		keyRsaPath,
		certLeafPath,
		"SetDTE",
		"/*[local-name()='EnvioDTE']/*[local-name()='Signature']",
		xmlPath2,
	); err != nil {
		slog.Error(fmt.Sprintf("error signing 2 XML with xmlsec1: %v", err))
		return "", err
	}

	signedXmlBytes2, err := os.ReadFile(xmlPath2Signed)
	if err != nil {
		slog.Error(fmt.Sprintf("error reading signed XML: %v", err))
		return "", fmt.Errorf("error reading signed XML: %w", err)
	}

	signedEnvXML := string(signedXmlBytes2)

	envSigBlock, err := ExtractFirstEnvSignatureBlock(signedEnvXML)
	if err != nil {
		return "", fmt.Errorf("extract EnvioDTE dsig:Signature: %w", err)
	}

	//  "envio" es TU string original con DTE insertado (con &apos; intacto)
	// Inyecta la firma firmada dentro del XML original
	envio, err = ReplaceFirstEnvSignatureBlock(envio, envSigBlock)
	if err != nil {
		return "", fmt.Errorf("replace EnvioDTE dsig:Signature: %w", err)
	}

	// Ahora sí conviertes a ISO-8859-1 SIN que xmlsec te mutile el CAF
	finalXmlBytes, err := ConvertEncoding([]byte(envio), nil, charmap.ISO8859_1)
	if err != nil {
		return "", fmt.Errorf("encode final XML to ISO-8859-1: %w", err)
	}

	finalXmlString := UpdateXMLDeclaration(string(finalXmlBytes))

	// Parsear XML final
	return finalXmlString, nil
}

// Firma el XML del documento DTE y retorna el XML firmado con el sobre incluido para llegar y enviar el dte
func DocumentXmlSignatureTicket(docString string, rutRecep string, tipoDte int, cpnModel domain_certification.Certification) (string, error) {
	// Create temporary directory for signing operations
	tmpDir, err := os.MkdirTemp("", "dte-sign-*")
	if err != nil {
		slog.Error(fmt.Sprintf("error creating temp directory: %v", err))
		return "", fmt.Errorf("error creating temp directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// Certificate / key paths
	pfxPath := filepath.Join(tmpDir, "cert.pfx")
	certLeafRawPath := filepath.Join(tmpDir, "cert_leaf_raw.pem")
	certLeafPath := filepath.Join(tmpDir, "cert_leaf.pem")
	keyPemPath := filepath.Join(tmpDir, "key.pem")
	keyRsaPath := filepath.Join(tmpDir, "key_rsa.pem")

	// XML paths
	xmlPath := filepath.Join(tmpDir, "document.xml")
	xmlSignedPath := filepath.Join(tmpDir, "signed.xml")

	// Decode certificate from base64
	certBytes, err := base64.StdEncoding.DecodeString(cpnModel.CertificadoBase64)
	if err != nil {
		slog.Error(fmt.Sprintf("error decoding certificate from base64: %v", err))
		return "", fmt.Errorf("error decoding certificate from base64: %w", err)
	}

	// Write certificate to file
	if err := os.WriteFile(pfxPath, certBytes, 0600); err != nil {
		slog.Error(fmt.Sprintf("error writing certificate file: %v", err))
		return "", fmt.Errorf("error writing certificate file: %w", err)
	}

	// DEBUG: validar UTF-8 antes de firmar DTE
	rawBytes := []byte(docString)
	slog.Info(
		"DEBUG DTE before xmlsec",
		"utf8_valid", utf8.Valid(rawBytes),
	)

	// Opcional: mostrar primer rune inválido
	for i := 0; i < len(rawBytes); i++ {
		if rawBytes[i] >= 0x80 {
			_, size := utf8.DecodeRune(rawBytes[i:])
			if size == 1 {
				slog.Warn("NON UTF8 byte detected",
					"byte", rawBytes[i],
					"index", i,
				)
				break
			}
		}
	}

	// Write XML document to file
	// IMPORTANT: xmlsec1 expects UTF-8 with proper encoding declaration
	// Convert the encoding declaration to UTF-8 for signing
	docStringForSigning := strings.Replace(docString, `encoding="ISO-8859-1"`, `encoding="UTF-8"`, 1)
	docStringForSigning, err = ForceUTF8(docStringForSigning)
	if err != nil {
		return "", fmt.Errorf("docString not UTF-8 before xmlsec: %w", err)
	}
	if err := os.WriteFile(xmlPath, []byte(docStringForSigning), 0644); err != nil {
		slog.Error(fmt.Sprintf("error writing XML document: %v", err))
		return "", fmt.Errorf("error writing XML document: %w", err)
	}

	certPassword := cpnModel.ClaveCertificado

	// --- Extract leaf cert and private key from PFX ---
	// 1A) Extract leaf certificate only (no CA chain)
	cmd := exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-clcerts", "-nokeys",
		"-out", certLeafRawPath,
		"-passin", fmt.Sprintf("pass:%s", certPassword),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error extracting leaf cert: %v", err))
		return "", fmt.Errorf("error extracting leaf cert: %w", err)
	}
	// Normalize cert to clean PEM without Bag Attributes (xmlsec 1.3.x strict parsing).
	cmd = exec.Command("openssl", "x509",
		"-in", certLeafRawPath,
		"-out", certLeafPath,
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error normalizing leaf cert: %v", err))
		return "", fmt.Errorf("error normalizing leaf cert: %w", err)
	}

	// 1B) Extract private key only (no certs)
	cmd = exec.Command("openssl", "pkcs12",
		"-in", pfxPath,
		"-nocerts", "-nodes",
		"-out", keyPemPath,
		"-passin", fmt.Sprintf("pass:%s", certPassword),
		"-legacy",
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error extracting private key: %v", err))
		return "", fmt.Errorf("error extracting private key: %w", err)
	}

	// 1C) Convert to traditional RSA private key (some xmlsec builds are picky)
	cmd = exec.Command("openssl", "pkey",
		"-in", keyPemPath,
		"-traditional",
		"-out", keyRsaPath,
	)
	if err := cmd.Run(); err != nil {
		slog.Error(fmt.Sprintf("error converting key to traditional RSA: %v", err))
		return "", fmt.Errorf("error converting key to traditional RSA: %w", err)
	}

	// --- Sign DTE (Documento) ---
	if err := runXMLSecSignWithFallback(
		xmlSignedPath,
		keyRsaPath,
		certLeafPath,
		"Documento",
		"/*[local-name()='DTE']/*[local-name()='Signature']",
		xmlPath,
	); err != nil {
		slog.Error(fmt.Sprintf("error signing XML with xmlsec1: %v", err))
		return "", err
	}

	// Read signed DTE XML
	signedXmlBytes, err := os.ReadFile(xmlSignedPath)
	if err != nil {
		slog.Error(fmt.Sprintf("error reading signed XML: %v", err))
		return "", fmt.Errorf("error reading signed XML: %w", err)
	}

	signedDteXML := string(signedXmlBytes)

	sigBlock, err := ExtractFirstSignatureBlock(signedDteXML)
	if err != nil {
		return "", fmt.Errorf("extract Signature block: %w", err)
	}

	//  docStringForSigning = tu XML original (con &apos; intacto)
	// Inyecta la firma firmada dentro del XML original
	docStringForSigning, err = ReplaceFirstSignatureBlock(docStringForSigning, sigBlock)
	if err != nil {
		return "", fmt.Errorf("replace Signature block: %w", err)
	}

	//  ESTE es el DTE firmado que debes seguir usando
	dteSigned := docStringForSigning

	// RESTAURAR el CAF original después de firmar
	// xmlsec1 canonicaliza y convierte &apos; a ' pero el FRMT se calculó sobre el CAF original
	tmstFirmaEnv := time.Now().Format("2006-01-02T15:04:05")
	rutLegalAgent, err := GetRutLegalAgentFromCertificate(cpnModel.CertificadoBase64, cpnModel.ClaveCertificado)
	if err != nil {
		return "", fmt.Errorf("get rut legal agent from certificate: %w", err)
	}

	cover := domain_sii.Caratula{
		RutEmisor:    FormatRut(cpnModel.RutEmisor),
		RutEnvia:     rutLegalAgent,
		RutReceptor:  FormatRut(rutRecep),
		FchResol:     cpnModel.ResolutionTicketDate,
		NroResol:     cpnModel.ResolutionTicketNumber,
		TmstFirmaEnv: tmstFirmaEnv,
		TpoDte:       strconv.Itoa(tipoDte),
		NroDte:       "1",
	}

	// Build EnvioDTE envelope
	// dteSigned es el XML del DTE ya firmado por xmlsec1 (NO lo parsees)
	tmstFirmaEnv = time.Now().Format("2006-01-02T15:04:05")

	cover = domain_sii.Caratula{
		RutEmisor:    FormatRut(cpnModel.RutEmisor),
		RutEnvia:     rutLegalAgent,
		RutReceptor:  FormatRut(rutRecep),
		FchResol:     cpnModel.ResolutionTicketDate,
		NroResol:     cpnModel.ResolutionTicketNumber,
		TmstFirmaEnv: tmstFirmaEnv,
		TpoDte:       strconv.Itoa(tipoDte),
		NroDte:       "1",
	}

	dteSignedClean := strings.TrimSpace(dteSigned)

	// Si viene con BOM UTF-8 (raro pero pasa)
	dteSignedClean = strings.TrimPrefix(dteSignedClean, "\uFEFF")

	// Quitar declaración XML si existe
	if strings.HasPrefix(dteSignedClean, "<?xml") {
		if end := strings.Index(dteSignedClean, "?>"); end != -1 {
			dteSignedClean = strings.TrimSpace(dteSignedClean[end+2:])
		}
	}

	// EnvioDTE template UTF-8 (xmlsec firma en UTF-8)
	// Formato exacto según XML aceptado por SII
	envio := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<EnvioBOLETA xmlns:envio="http://www.sii.cl/SiiDte" xmlns:dsig="http://www.w3.org/2000/09/xmldsig#" xmlns="http://www.sii.cl/SiiDte" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.sii.cl/SiiDte EnvioBOLETA_v11.xsd" version="1.0"><SetDTE ID="DTE_SetDoc"><Caratula version="1.0"><RutEmisor>%s</RutEmisor><RutEnvia>%s</RutEnvia><RutReceptor>%s</RutReceptor><FchResol>%s</FchResol><NroResol>%s</NroResol><TmstFirmaEnv>%s</TmstFirmaEnv><SubTotDTE><TpoDTE>%s</TpoDTE><NroDTE>%s</NroDTE></SubTotDTE></Caratula>%s</SetDTE><Signature xmlns="http://www.w3.org/2000/09/xmldsig#"><SignedInfo><CanonicalizationMethod Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/><SignatureMethod Algorithm="http://www.w3.org/2000/09/xmldsig#rsa-sha1"/><Reference URI="#DTE_SetDoc"><Transforms><Transform Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/></Transforms><DigestMethod Algorithm="http://www.w3.org/2000/09/xmldsig#sha1"/><DigestValue/></Reference></SignedInfo><SignatureValue/><KeyInfo><KeyValue/><X509Data><X509Certificate/></X509Data></KeyInfo></Signature></EnvioBOLETA>`,
		cover.RutEmisor,
		cover.RutEnvia,
		cover.RutReceptor,
		cover.FchResol,
		cover.NroResol,
		cover.TmstFirmaEnv,
		cover.TpoDte,
		cover.NroDte,
		dteSignedClean, //  DTE firmado va “verbatim”
	)

	tmpFolder, err := os.MkdirTemp("", "tmp")
	if err != nil {
		log.Println("error in os.MkdirTemp: ", err.Error())
		return "", err
	}
	defer os.RemoveAll(tmpFolder)

	//  DEFINE xmlPath2 AQUÍ (si no, te sale undefined)
	xmlPath2 := filepath.Join(tmpFolder, "envio-boleta.xml")

	// escribir el envio para firmar SetDTE
	if err := os.WriteFile(xmlPath2, []byte(envio), 0644); err != nil {
		return "", err
	}

	// DON'T clean yet - keep UTF-8 valid for xmlsec1 signing
	// We'll clean after signing when converting to ISO-8859-1

	// --- Sign EnvioBOLETA (SetDTE) ---
	xmlPath2Signed := filepath.Join(tmpFolder, "envio-boleta-signed.xml")
	if err := runXMLSecSignWithFallback(
		xmlPath2Signed,
		keyRsaPath,
		certLeafPath,
		"SetDTE",
		"/*[local-name()='EnvioBOLETA']/*[local-name()='Signature']",
		xmlPath2,
	); err != nil {
		slog.Error(fmt.Sprintf("error signing 2 XML with xmlsec1: %v", err))
		return "", err
	}

	signedXmlBytes2, err := os.ReadFile(xmlPath2Signed)
	if err != nil {
		slog.Error(fmt.Sprintf("error reading signed XML: %v", err))
		return "", fmt.Errorf("error reading signed XML: %w", err)
	}

	signedEnvXML := string(signedXmlBytes2)

	envSigBlock, err := ExtractFirstEnvSignatureBlock(signedEnvXML)
	if err != nil {
		return "", fmt.Errorf("extract EnvioDTE dsig:Signature: %w", err)
	}

	//  "envio" es TU string original con DTE insertado (con &apos; intacto)
	// Inyecta la firma firmada dentro del XML original
	envio, err = ReplaceFirstEnvSignatureBlock(envio, envSigBlock)
	if err != nil {
		return "", fmt.Errorf("replace EnvioDTE dsig:Signature: %w", err)
	}

	// Ahora sí conviertes a ISO-8859-1 SIN que xmlsec te mutile el CAF
	finalXmlBytes, err := ConvertEncoding([]byte(envio), nil, charmap.ISO8859_1)
	if err != nil {
		return "", fmt.Errorf("encode final XML to ISO-8859-1: %w", err)
	}

	finalXmlString := UpdateXMLDeclaration(string(finalXmlBytes))

	// Parsear XML final
	return finalXmlString, nil
}

func IsSIIHTMLResponse(responseBody string) bool {
	return strings.Contains(responseBody, "<!DOCTYPE HTML") ||
		strings.Contains(responseBody, "<html>") ||
		strings.Contains(responseBody, "DOCUMENTO TRIBUTARIO ELECTRONICO RECIBIDO")
}

func ParseSIIHTMLResponse(htmlBody string) *domain_sii.SiiResponseHtml {
	data := &domain_sii.SiiResponseHtml{}

	// Decodificar entidades HTML primero (&iacute; -> í, &deg; -> º, etc.)
	decodedHTML := html.UnescapeString(htmlBody)

	// Extraer Identificador de envío (Track ID)
	trackIDRegex := regexp.MustCompile(`Identificador de envío\s*:\s*<strong>(\d+)</strong>`)
	if matches := trackIDRegex.FindStringSubmatch(decodedHTML); len(matches) > 1 {
		data.TrackID = matches[1]
	}

	// Extraer fecha y hora de recepción
	dateRegex := regexp.MustCompile(`con fecha\s+(\d{4}-\d{2}-\d{2}),\s+a\s+las\s+(\d{2}:\d{2}:\d{2})`)
	if matches := dateRegex.FindStringSubmatch(decodedHTML); len(matches) > 1 {
		data.ReceptionDate = matches[1] + "T" + matches[2]
	}

	// Extraer nombre del archivo
	fileRegex := regexp.MustCompile(`<strong>\[([^\]]+)\]</strong>`)
	if matches := fileRegex.FindStringSubmatch(decodedHTML); len(matches) > 1 {
		data.FileName = matches[1]
	}

	// Extraer RUT de la empresa (el primer RUT después de "RUT Nº")
	rutRegex := regexp.MustCompile(`RUT\s+Nº\s*<strong>([0-9]{2}\d+[-.]\d)</strong>`)
	matches := rutRegex.FindAllStringSubmatch(decodedHTML, -1)
	if len(matches) >= 1 {
		data.RUT = matches[0][1]
	}

	// Extraer RUT del agente (el segundo RUT - Cédula de Identidad)
	cedRegex := regexp.MustCompile(`Cédula de Identidad\s+Nº\s*<strong>([0-9]{2}\d+[-.]\d)</strong>`)
	if cedMatches := cedRegex.FindStringSubmatch(decodedHTML); len(cedMatches) > 1 {
		data.AgentRUT = cedMatches[1]
	}

	return data
}

func IsSIIJSONResponse(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "{") && strings.Contains(s, `"trackid"`)
}

func toStringTrackID(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return string(t) // json.Number preserva precisión original
	case float64:
		// fallback para casos legacy
		return fmt.Sprintf("%.0f", t)
	default:
		return ""
	}
}

type siiJSONResp struct {
	RutEmisor      string      `json:"rut_emisor"`
	RutEnvia       string      `json:"rut_envia"`
	TrackID        json.Number `json:"trackid"` // preservar precisión de números grandes
	FechaRecepcion string      `json:"fecha_recepcion"`
	Estado         string      `json:"estado"`
	File           string      `json:"file"`
}

func GetResponseDataFromSIIResponse(responseBody string) domain_sii.SiiResponse {
	siiResponse := domain_sii.SiiResponse{}
	body := strings.TrimSpace(responseBody)
	if normalized, err := ForceUTF8(body); err == nil {
		body = strings.TrimSpace(normalized)
	}

	// ✅ JSON (nuevo)
	if IsSIIJSONResponse(body) {
		var jr siiJSONResp
		if err := json.Unmarshal([]byte(body), &jr); err != nil {
			siiResponse.Fault = &struct {
				Message string `json:"message,omitempty"`
			}{
				Message: "Error parseando JSON del SII: " + err.Error(),
			}
			return siiResponse
		}
		siiResponse.TrackID = toStringTrackID(jr.TrackID)
		siiResponse.ReceptionDate = jr.FechaRecepcion
		return siiResponse
	}

	// ✅ HTML (ya lo tienes)
	if IsSIIHTMLResponse(body) {
		htmlData := ParseSIIHTMLResponse(body)
		if htmlData.TrackID != "" {
			siiResponse.TrackID = htmlData.TrackID
			siiResponse.ReceptionDate = htmlData.ReceptionDate
			siiResponse.Fault = nil
		} else {
			siiResponse.Fault = &struct {
				Message string `json:"message,omitempty"`
			}{
				Message: "Error al procesar la respuesta HTML del SII: no se encontró TrackID",
			}
		}
		return siiResponse
	}

	// ✅ XML (ya lo tienes, pero con handling de error)
	sendResponseXML := etree.NewDocument()
	if err := sendResponseXML.ReadFromString(body); err != nil {
		siiResponse.Fault = &struct {
			Message string `json:"message,omitempty"`
		}{
			Message: "Respuesta SII no es XML/HTML/JSON válido: " + err.Error(),
		}
		return siiResponse
	}

	status := sendResponseXML.FindElement(".//STATUS")
	if status == nil {
		siiResponse.Fault = &struct {
			Message string `json:"message,omitempty"`
		}{
			Message: "XML SII sin STATUS",
		}
		return siiResponse
	}

	if status.Text() == "0" {
		siiResponse.TrackID = sendResponseXML.FindElement(".//TRACKID").Text()
		siiResponse.ReceptionDate = sendResponseXML.FindElement(".//TIMESTAMP").Text()
		return siiResponse
	}

	// error detail
	if detailErrorElem := sendResponseXML.FindElement(".//DETAIL//ERROR"); detailErrorElem != nil {
		siiResponse.Fault = &struct {
			Message string `json:"message,omitempty"`
		}{
			Message: detailErrorElem.Text(),
		}
		return siiResponse
	}

	// fallback status message
	if statusText, exists := domain_sii.StatusMessages[status.Text()]; exists {
		siiResponse.Fault = &struct {
			Message string `json:"message,omitempty"`
		}{Message: statusText}
	} else {
		siiResponse.Fault = &struct {
			Message string `json:"message,omitempty"`
		}{Message: "Error interno"}
	}
	return siiResponse
}

// ExtractTEDFromXML extrae el timbre electrónico digital (TED) del XML firmado
// El TED contiene todos los datos que deben ser impresos en el documento
// Retorna el TED codificado en base64
func ExtractTEDFromXML(xmlContent string) (string, error) {
	// Buscar la sección <TED>...</TED>
	start := strings.Index(xmlContent, "<TED")
	if start == -1 {
		return "", fmt.Errorf("TED section not found in XML")
	}

	// Encontrar el cierre de la etiqueta TED
	end := strings.Index(xmlContent[start:], "</TED>")
	if end == -1 {
		return "", fmt.Errorf("TED closing tag not found in XML")
	}

	// Extraer el TED completo (incluye la etiqueta de cierre)
	tedSection := xmlContent[start : start+end+6] // +6 para incluir "</TED>"

	// Codificar el TED en base64
	tedBase64 := base64.StdEncoding.EncodeToString([]byte(tedSection))

	return tedBase64, nil
}
