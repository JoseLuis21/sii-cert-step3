package services_set_txt_parse

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

var (
	rePurchaseDocLine = regexp.MustCompile(`(?i)^\s*(FACTURA(?: DE COMPRA ELECTRONICA| ELECTRONICA)?|NOTA DE CREDITO|NOTA DE DEBITO)\s+(\d+)\s*$`)
	reInts            = regexp.MustCompile(`\d+`)
	reFactor          = regexp.MustCompile(`(?i)\b(0?[.,]\d{1,2}|1[.,]0{1,2})\b`)
)

// ParsePurchaseBookTXTFile parses the "SET LIBRO DE COMPRAS" section from base64 TXT content.
func ParsePurchaseBookTXTFile(base64Content string) ([]domain_set_txt_parse.PurchaseBookEntry, error) {
	data, err := base64.StdEncoding.DecodeString(base64Content)
	if err != nil {
		return nil, fmt.Errorf("decodificar base64: %w", err)
	}
	reader := transform.NewReader(bytes.NewReader(data), charmap.ISO8859_1.NewDecoder())
	return parsePurchaseBookTXT(reader)
}

func parsePurchaseBookTXT(reader io.Reader) ([]domain_set_txt_parse.PurchaseBookEntry, error) {
	sc := bufio.NewScanner(reader)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)

	inPurchaseSection := false
	inGeneralObservations := false
	factorUsoComun := ""
	entries := make([]domain_set_txt_parse.PurchaseBookEntry, 0)

	for sc.Scan() {
		line := normalizeSpaces(sc.Text())
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		upper := strings.ToUpper(trimmed)
		if strings.Contains(upper, "SET LIBRO DE COMPRAS") {
			inPurchaseSection = true
			inGeneralObservations = false
			continue
		}
		if !inPurchaseSection {
			continue
		}
		if strings.HasPrefix(upper, "OBSERVACIONES GENERALES") {
			inGeneralObservations = true
			continue
		}
		if strings.HasPrefix(upper, "SET LIBRO") && !strings.Contains(upper, "COMPRAS") {
			break
		}

		if inGeneralObservations {
			if m := reFactor.FindStringSubmatch(trimmed); m != nil {
				f := strings.ReplaceAll(m[1], ",", ".")
				if parsed, err := strconv.ParseFloat(f, 64); err == nil {
					factorUsoComun = strconv.Itoa(int(parsed * 100))
				}
			}
			continue
		}

		docMatch := rePurchaseDocLine.FindStringSubmatch(trimmed)
		if docMatch == nil {
			continue
		}

		entry := domain_set_txt_parse.PurchaseBookEntry{
			TipoDocumento: strings.ToUpper(strings.TrimSpace(docMatch[1])),
			Folio:         strings.TrimSpace(docMatch[2]),
		}

		// Observación en línea siguiente no vacía
		observation := readNextMeaningfulLine(sc)
		entry.Observacion = strings.ToUpper(strings.TrimSpace(observation))

		// Montos en línea siguiente no vacía (1 o 2 números)
		amountsLine := readNextMeaningfulLine(sc)
		amounts := reInts.FindAllString(amountsLine, -1)
		switch len(amounts) {
		case 1:
			entry.MontoNeto = atoiOrZero(amounts[0])
		default:
			entry.MontoExento = atoiOrZero(amounts[0])
			entry.MontoNeto = atoiOrZero(amounts[1])
		}

		applyPurchaseFlags(&entry, factorUsoComun)
		entries = append(entries, entry)
	}

	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan purchase book txt: %w", err)
	}

	// If factor was discovered after entries, apply it now to IVA uso común rows.
	if factorUsoComun != "" {
		for i := range entries {
			if strings.Contains(entries[i].Observacion, "USO COMUN") {
				entries[i].FactorUsoComun = factorUsoComun
			}
		}
	}

	return entries, nil
}

func readNextMeaningfulLine(sc *bufio.Scanner) string {
	for sc.Scan() {
		line := strings.TrimSpace(normalizeSpaces(sc.Text()))
		if line != "" {
			return line
		}
	}
	return ""
}

func applyPurchaseFlags(entry *domain_set_txt_parse.PurchaseBookEntry, factorUsoComun string) {
	if strings.Contains(entry.Observacion, "ENTREGA GRATUITA") {
		entry.CodIVAnoRec = "4"
	}
	if strings.Contains(entry.Observacion, "RETENCION TOTAL DEL IVA") {
		entry.CodOtroImp = "15"
		entry.TasaOtroImp = "19"
	}
	if strings.Contains(entry.Observacion, "USO COMUN") && factorUsoComun != "" {
		entry.FactorUsoComun = factorUsoComun
	}
}

func atoiOrZero(value string) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return n
}
