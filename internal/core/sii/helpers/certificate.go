package helpers_sii

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

var certificateRutPattern = regexp.MustCompile(`\d{7,8}-?[0-9K]`)

type InfoCertificate struct {
	// Información del Sujeto
	Rut                string `json:"rut"`
	Name               string `json:"name"`
	Email              string `json:"email"`
	Organization       string `json:"organization"`
	OrganizationalUnit string `json:"organizationalUnit"`
	Country            string `json:"country"`
	State              string `json:"state"`
	Locality           string `json:"locality"`
	PostalCode         string `json:"postalCode"`
	StreetAddress      string `json:"streetAddress"`
	CommonName         string `json:"commonName"`

	// Información del Emisor
	Transmitter        string `json:"transmitter"`
	IssuerOrganization string `json:"issuerOrganization"`
	IssuerCountry      string `json:"issuerCountry"`
	IssuerState        string `json:"issuerState"`
	IssuerLocality     string `json:"issuerLocality"`

	// Fechas y Validez
	DateEmit       time.Time `json:"dateEmit"`
	DateExpiration time.Time `json:"dateExpiration"`
	IsExpired      bool      `json:"isExpired"`

	// Números de Serie
	SerialNumber         string `json:"serialNumber"`
	CertificateSerialNum string `json:"certificateSerialNum"`

	// Información de Versión
	Version int `json:"version"`

	// Algoritmos
	SignatureAlgorithm string `json:"signatureAlgorithm"`
	PublicKeyAlgorithm string `json:"publicKeyAlgorithm"`

	// Extensiones Importantes
	KeyUsage         []string `json:"keyUsage"`
	ExtendedKeyUsage []string `json:"extendedKeyUsage"`
	SubjectAltNames  []string `json:"subjectAltNames"`
	SubjectKeyID     string   `json:"subjectKeyID"`
	AuthorityKeyID   string   `json:"authorityKeyID"`

	// Constraints
	BasicConstraintsValid bool `json:"basicConstraintsValid"`
	IsCA                  bool `json:"isCA"`

	// CRL y OCSP
	CRLDistributionPoints []string `json:"crlDistributionPoints"`
	OCSPServer            []string `json:"ocspServer"`
	IssuingCertificateURL []string `json:"issuingCertificateURL"`

	// Políticas
	CertificatePolicies []string `json:"certificatePolicies"`
	PolicyIdentifiers   []string `json:"policyIdentifiers"`

	// Datos Raw
	RawData     string `json:"rawData"`
	Fingerprint string `json:"fingerprint"`
}

// GetCertificateInfo obtiene toda la información del certificado digital desde base64
// Intenta primero con go-pkcs12 y si falla, hace fallback con openssl
func GetCertificateInfo(certBase64 string, password string) (InfoCertificate, error) {
	var certInfo InfoCertificate

	// Decodificar base64
	pfxData, err := base64.StdEncoding.DecodeString(certBase64)
	if err != nil {
		return certInfo, fmt.Errorf("error decoding base64: %w", err)
	}

	// Intentar primero con go-pkcs12
	cert, err := getCertificateWithPKCS12(pfxData, password)
	if err == nil {
		certInfo = extractCertificateInfo(cert)
		return certInfo, nil
	}

	log.Println("go-pkcs12 failed, trying fallback with openssl: ", err.Error())

	// Fallback: usar openssl via CLI
	cert, err = getCertificateWithOpenSSL(pfxData, password)
	if err != nil {
		return certInfo, fmt.Errorf("both methods failed - pkcs12 and openssl: %w", err)
	}

	certInfo = extractCertificateInfo(cert)
	return certInfo, nil
}

// GetRutLegalAgentFromCertificate extrae y normaliza el RUT del titular del certificado.
func GetRutLegalAgentFromCertificate(certBase64 string, password string) (string, error) {
	certInfo, err := GetCertificateInfo(certBase64, password)
	if err != nil {
		return "", err
	}

	rut := normalizeCertificateRut(certInfo.Rut)
	if rut == "" {
		return "", errors.New("rut legal agent not found in certificate")
	}

	return rut, nil
}

func normalizeCertificateRut(rawRut string) string {
	raw := strings.ToUpper(strings.TrimSpace(rawRut))
	raw = strings.ReplaceAll(raw, ".", "")
	raw = strings.ReplaceAll(raw, " ", "")

	if match := certificateRutPattern.FindString(raw); match != "" {
		return FormatRut(match)
	}

	var cleaned strings.Builder
	for _, ch := range raw {
		if (ch >= '0' && ch <= '9') || ch == 'K' {
			cleaned.WriteRune(ch)
		}
	}

	cleanedRut := cleaned.String()
	if len(cleanedRut) <= 1 {
		return ""
	}

	return FormatRut(cleanedRut)
}

func extractCertificateRut(cert *x509.Certificate) string {
	candidates := []string{
		cert.Subject.SerialNumber,
		cert.Subject.CommonName,
		getFirstValue(cert.Subject.Organization),
	}

	for _, name := range cert.Subject.Names {
		candidates = append(candidates, fmt.Sprint(name.Value))
	}

	for _, candidate := range candidates {
		if rut := normalizeCertificateRut(candidate); rut != "" {
			return rut
		}
	}

	for _, ext := range cert.Extensions {
		if ext.Id.String() != "2.5.29.17" {
			continue
		}
		if rut := extractRutFromExtensionValue(ext.Value); rut != "" {
			return rut
		}
	}

	return ""
}

func extractRutFromExtensionValue(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}

	if rut := normalizeCertificateRut(string(raw)); rut != "" {
		return rut
	}

	withoutNullBytes := bytes.ReplaceAll(raw, []byte{0x00}, nil)
	if rut := normalizeCertificateRut(string(withoutNullBytes)); rut != "" {
		return rut
	}

	return ""
}

// getCertificateWithPKCS12 intenta decodificar el certificado usando go-pkcs12
func getCertificateWithPKCS12(pfxData []byte, password string) (*x509.Certificate, error) {
	_, cert, _, err := pkcs12.DecodeChain(pfxData, password)
	if err != nil {
		return nil, err
	}
	if cert == nil {
		return nil, errors.New("no certificate found in pkcs12 chain")
	}
	log.Println("go-pkcs12 success")
	return cert, nil
}

// getCertificateWithOpenSSL intenta decodificar el certificado usando openssl via CLI
func getCertificateWithOpenSSL(pfxData []byte, password string) (*x509.Certificate, error) {
	// Guardar temporalmente el archivo .pfx
	tmpFile, err := os.CreateTemp("", "cert-*.pfx")
	if err != nil {
		return nil, fmt.Errorf("create temp cert file: %w", err)
	}
	tmpPfx := tmpFile.Name()
	defer os.Remove(tmpPfx)
	if _, err := tmpFile.Write(pfxData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("write temp cert file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return nil, fmt.Errorf("close temp cert file: %w", err)
	}

	// Extraer PEM usando openssl
	cmd := exec.Command("openssl", "pkcs12", "-legacy", "-in", tmpPfx, "-clcerts", "-nokeys", "-passin", "pass:"+password)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	cmd.Stdin = strings.NewReader("\n")

	err = cmd.Run()
	if err != nil {
		return nil, fmt.Errorf("openssl pkcs12 error: %s", out.String())
	}

	// Parsear el PEM con Go
	block, _ := pem.Decode(out.Bytes())
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("failed to decode PEM block from openssl output")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed parse cert from openssl: %w", err)
	}

	log.Println("openssl success")
	return cert, nil
}

// extractCertificateInfo extrae toda la información disponible del certificado x509
func extractCertificateInfo(cert *x509.Certificate) InfoCertificate {
	isExpired := time.Now().After(cert.NotAfter)
	certificateJSON, _ := json.Marshal(cert)

	info := InfoCertificate{
		// Subject
		Rut:                extractCertificateRut(cert),
		Name:               cert.Subject.CommonName,
		Organization:       getFirstValue(cert.Subject.Organization),
		OrganizationalUnit: getFirstValue(cert.Subject.OrganizationalUnit),
		Country:            getFirstValue(cert.Subject.Country),
		State:              getFirstValue(cert.Subject.Province),
		Locality:           getFirstValue(cert.Subject.Locality),
		PostalCode:         getFirstValue(cert.Subject.PostalCode),
		StreetAddress:      getFirstValue(cert.Subject.StreetAddress),
		CommonName:         cert.Subject.CommonName,

		// Issuer
		Transmitter:        cert.Issuer.CommonName,
		IssuerOrganization: getFirstValue(cert.Issuer.Organization),
		IssuerCountry:      getFirstValue(cert.Issuer.Country),
		IssuerState:        getFirstValue(cert.Issuer.Province),
		IssuerLocality:     getFirstValue(cert.Issuer.Locality),

		// Dates
		DateEmit:       cert.NotBefore,
		DateExpiration: cert.NotAfter,
		IsExpired:      isExpired,

		// Serial Numbers
		SerialNumber:         cert.Subject.SerialNumber,
		CertificateSerialNum: cert.SerialNumber.String(),

		// Version
		Version: cert.Version,

		// Algorithms
		SignatureAlgorithm: cert.SignatureAlgorithm.String(),
		PublicKeyAlgorithm: cert.PublicKeyAlgorithm.String(),

		// Key Usage
		KeyUsage:         extractKeyUsage(cert.KeyUsage),
		ExtendedKeyUsage: extractExtendedKeyUsage(cert.ExtKeyUsage),

		// Constraints
		BasicConstraintsValid: cert.BasicConstraintsValid,
		IsCA:                  cert.IsCA,

		// CRL y OCSP
		CRLDistributionPoints: cert.CRLDistributionPoints,
		OCSPServer:            cert.OCSPServer,
		IssuingCertificateURL: cert.IssuingCertificateURL,

		// Raw Data
		RawData:     string(certificateJSON),
		Fingerprint: formatFingerprint(cert.Raw),
	}

	// Extracting Subject Key ID and Authority Key ID from extensions
	for _, ext := range cert.Extensions {
		if ext.Id.String() == "2.5.29.14" { // Subject Key Identifier
			info.SubjectKeyID = fmt.Sprintf("%x", ext.Value)
		}
		if ext.Id.String() == "2.5.29.35" { // Authority Key Identifier
			info.AuthorityKeyID = fmt.Sprintf("%x", ext.Value)
		}
		if ext.Id.String() == "2.5.29.32" { // Certificate Policies
			info.PolicyIdentifiers = extractPolicies(ext.Value)
		}
	}

	// Extract Email from Subject Names
	for _, name := range cert.Subject.Names {
		if name.Type.String() == "1.2.840.113549.1.9.1" { // Email OID
			if email, ok := name.Value.(string); ok {
				info.Email = email
			}
		}
	}

	return info
}

// getFirstValue obtiene el primer valor de un slice de strings
func getFirstValue(values []string) string {
	if len(values) > 0 {
		return values[0]
	}
	return ""
}

// extractKeyUsage convierte x509.KeyUsage a slice de strings
func extractKeyUsage(ku x509.KeyUsage) []string {
	var keyUsages []string
	if ku&x509.KeyUsageDigitalSignature != 0 {
		keyUsages = append(keyUsages, "Digital Signature")
	}
	if ku&x509.KeyUsageContentCommitment != 0 {
		keyUsages = append(keyUsages, "Content Commitment")
	}
	if ku&x509.KeyUsageKeyEncipherment != 0 {
		keyUsages = append(keyUsages, "Key Encipherment")
	}
	if ku&x509.KeyUsageDataEncipherment != 0 {
		keyUsages = append(keyUsages, "Data Encipherment")
	}
	if ku&x509.KeyUsageKeyAgreement != 0 {
		keyUsages = append(keyUsages, "Key Agreement")
	}
	if ku&x509.KeyUsageCertSign != 0 {
		keyUsages = append(keyUsages, "Cert Sign")
	}
	if ku&x509.KeyUsageCRLSign != 0 {
		keyUsages = append(keyUsages, "CRL Sign")
	}
	if ku&x509.KeyUsageEncipherOnly != 0 {
		keyUsages = append(keyUsages, "Encipher Only")
	}
	if ku&x509.KeyUsageDecipherOnly != 0 {
		keyUsages = append(keyUsages, "Decipher Only")
	}
	return keyUsages
}

// extractExtendedKeyUsage convierte []x509.ExtKeyUsage a slice de strings
func extractExtendedKeyUsage(ekus []x509.ExtKeyUsage) []string {
	var extKeyUsages []string
	for _, eku := range ekus {
		switch eku {
		case x509.ExtKeyUsageAny:
			extKeyUsages = append(extKeyUsages, "Any")
		case x509.ExtKeyUsageServerAuth:
			extKeyUsages = append(extKeyUsages, "Server Auth")
		case x509.ExtKeyUsageClientAuth:
			extKeyUsages = append(extKeyUsages, "Client Auth")
		case x509.ExtKeyUsageCodeSigning:
			extKeyUsages = append(extKeyUsages, "Code Signing")
		case x509.ExtKeyUsageEmailProtection:
			extKeyUsages = append(extKeyUsages, "Email Protection")
		case x509.ExtKeyUsageTimeStamping:
			extKeyUsages = append(extKeyUsages, "Time Stamping")
		case x509.ExtKeyUsageOCSPSigning:
			extKeyUsages = append(extKeyUsages, "OCSP Signing")
		case x509.ExtKeyUsageMicrosoftServerGatedCrypto:
			extKeyUsages = append(extKeyUsages, "Microsoft Server Gated Crypto")
		case x509.ExtKeyUsageNetscapeServerGatedCrypto:
			extKeyUsages = append(extKeyUsages, "Netscape Server Gated Crypto")
		case x509.ExtKeyUsageMicrosoftCommercialCodeSigning:
			extKeyUsages = append(extKeyUsages, "Microsoft Commercial Code Signing")
		case x509.ExtKeyUsageMicrosoftKernelCodeSigning:
			extKeyUsages = append(extKeyUsages, "Microsoft Kernel Code Signing")
		}
	}
	return extKeyUsages
}

// extractPolicies extrae las políticas del certificado
func extractPolicies(extensionValue []byte) []string {
	// Simplified extraction - in production you may need ASN.1 parsing
	return []string{fmt.Sprintf("%x", extensionValue)}
}

// formatFingerprint formatea el fingerprint SHA256
func formatFingerprint(rawCert []byte) string {
	hash := sha256.Sum256(rawCert)
	var formatted []string
	for i, b := range hash[:] {
		formatted = append(formatted, fmt.Sprintf("%02X", b))
		if i == 31 {
			break
		}
	}
	return strings.Join(formatted, ":")
}

// ValidateCertificateNotExpired valida que el certificado no esté vencido
// Devuelve un error descriptivo si el certificado está expirado
func ValidateCertificateNotExpired(certBase64 string, password string) error {
	certInfo, err := GetCertificateInfo(certBase64, password)
	if err != nil {
		return fmt.Errorf("error validating certificate: %w", err)
	}

	if certInfo.IsExpired {
		return fmt.Errorf("certificate expired. Expiration date: %s", certInfo.DateExpiration.Format("2006-01-02 15:04:05"))
	}

	// Advertencia si está próximo a vencer (menos de 7 días)
	daysUntilExpiration := time.Until(certInfo.DateExpiration).Hours() / 24
	if daysUntilExpiration < 7 && daysUntilExpiration > 0 {
		log.Printf("WARNING: Certificate will expire in %.0f days (%s)\n", daysUntilExpiration, certInfo.DateExpiration.Format("2006-01-02"))
	}

	return nil
}
