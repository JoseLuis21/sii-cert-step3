package helpers

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CleanupChars cleans characters that are not supported in ISO-8859-1 encoding
// as required by SII (section A.2.4). Keeps valid accents and ñ that are in ISO-8859-1.
// Removes any character outside the ISO-8859-1 range (0x00-0xFF).
func CleanupChars(value string) string {
	// First: explicit replacements for common problematic characters
	replacements := map[string]string{
		// Smart quotes y variantes (no están en ISO-8859-1)
		"\u2018": "'",   // U+2018 left single quote -> ASCII apostrophe
		"\u2019": "'",   // U+2019 right single quote -> ASCII apostrophe
		"\u201C": "\"",  // U+201C left double quote -> ASCII quote
		"\u201D": "\"",  // U+201D right double quote -> ASCII quote
		"\u2013": "-",   // U+2013 en dash -> ASCII hyphen
		"\u2014": "-",   // U+2014 em dash -> ASCII hyphen
		"\u2026": "...", // U+2026 ellipsis -> three dots
		"\ufffd": "",    // U+FFFD replacement character -> remove
	}

	result := value
	for old, new := range replacements {
		result = strings.ReplaceAll(result, old, new)
	}

	// Second: filter out ANY character not in ISO-8859-1 range (0x00-0xFF)
	// ISO-8859-1 only supports code points 0-255
	var builder strings.Builder
	builder.Grow(len(result))
	for _, r := range result {
		if r <= 0xFF {
			// Character is in ISO-8859-1 range, keep it
			builder.WriteRune(r)
		}
		// Characters > 0xFF are silently dropped (not in ISO-8859-1)
	}

	return builder.String()
}

// IsValidDocumentType validates if the document type (codeSII) is supported
func IsValidDocumentType(codeSII string) bool {
	validCodes := map[string]bool{
		"33": true, // Factura
		"34": true, // Factura Exenta
		"39": true, // Boleta
		"41": true, // Boleta Exenta
		"46": true, // Factura de Compra Electrónica
		"52": true, // Guía de Despacho
		"56": true, // Recibo
		"61": true, // Nota de Crédito
	}
	return validCodes[codeSII]
}

// ExtractTipoDTEFromDataDTE extracts TipoDTE from DataDTE JSON string
func ExtractTipoDTEFromDataDTE(dataDTE string) (string, error) {
	// Generic struct to extract just TipoDTE without parsing the whole DTE
	var envelope struct {
		Encabezado struct {
			IdDoc struct {
				TipoDTE int `json:"TipoDTE"`
			} `json:"IdDoc"`
		} `json:"Encabezado"`
	}

	if err := json.Unmarshal([]byte(dataDTE), &envelope); err != nil {
		return "", fmt.Errorf("failed to parse DataDTE: %w", err)
	}

	return fmt.Sprintf("%d", envelope.Encabezado.IdDoc.TipoDTE), nil
}

// ValidateCodeSIIMatchesDataDTE validates that document CodeSII matches the TipoDTE in DataDTE
func ValidateCodeSIIMatchesDataDTE(codeSII string, dataDTE string) bool {
	tipoDTE, err := ExtractTipoDTEFromDataDTE(dataDTE)
	if err != nil {
		return false
	}
	return strings.EqualFold(codeSII, tipoDTE)
}
