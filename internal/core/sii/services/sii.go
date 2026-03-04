package services_sii

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	domain_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/domain"
	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
	domain_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/domain"
	ports_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/ports"
)

type SiiService struct{}

func NewSiiService() ports_sii.BusinessService {
	return &SiiService{}
}

func (s *SiiService) BuildDte33(caso domain_set_txt_parse.CasoCertificacion, certification domain_certification.Certification) (domain_sii.Dte33, error) {
	var dte domain_sii.Dte33

	now := time.Now()
	folio, err := resolveCaseFolio(caso)
	if err != nil {
		return domain_sii.Dte33{}, fmt.Errorf("extract folio for case %q: %w", caso.Numero, err)
	}

	dte.Encabezado.IdDoc.TipoDTE = 33
	dte.Encabezado.IdDoc.Folio = folio
	dte.Encabezado.IdDoc.FchEmis = now.Format("2006-01-02")
	dte.Encabezado.IdDoc.TpoTranVenta = 1

	if err := assignParties(&dte.Encabezado.Emisor, &dte.Encabezado.Receptor, certification); err != nil {
		return domain_sii.Dte33{}, err
	}

	sumNetoAfecto, sumExento, detalle, err := buildDetalle(caso.Items, false)
	if err != nil {
		return domain_sii.Dte33{}, err
	}
	dte.Detalle = detalle

	if caso.DescuentoGlobal != nil {
		descuentoPct := *caso.DescuentoGlobal
		if descuentoPct < 0 || descuentoPct > 100 {
			return domain_sii.Dte33{}, fmt.Errorf("descuento_global fuera de rango [0,100]: %.2f", descuentoPct)
		}
		if descuentoPct > 0 {
			dte.DscRcgGlobal = append(dte.DscRcgGlobal, domain_sii.DscRcgGlobal{
				NroLinDR: 1,
				TpoMov:   "D",
				TpoValor: "%",
				ValorDR:  descuentoPct,
			})
			sumNetoAfecto = int(float64(sumNetoAfecto) * (1.0 - descuentoPct/100.0))
		}
	}

	totales := calculateTotals(sumNetoAfecto, sumExento)
	dte.Encabezado.Totales = totales
	dte.Referencia = append(dte.Referencia, buildSetReference(caso.Numero, folio, now))
	dte.TmstFirma = now.Format(time.RFC3339)

	xmlData, err := xml.Marshal(dte)
	if err != nil {
		return domain_sii.Dte33{}, fmt.Errorf("marshal DTE 33: %w", err)
	}
	if err := s.saveXMLFile(xmlData, caso.Numero); err != nil {
		return domain_sii.Dte33{}, fmt.Errorf("save DTE 33 XML: %w", err)
	}

	return dte, nil
}

func (s *SiiService) BuildDte34(caso domain_set_txt_parse.CasoCertificacion, certification domain_certification.Certification) (domain_sii.Dte34, error) {
	var dte domain_sii.Dte34

	now := time.Now()
	folio, err := resolveCaseFolio(caso)
	if err != nil {
		return domain_sii.Dte34{}, fmt.Errorf("extract folio for case %q: %w", caso.Numero, err)
	}

	dte.Encabezado.IdDoc.TipoDTE = 34
	dte.Encabezado.IdDoc.Folio = folio
	dte.Encabezado.IdDoc.FchEmis = now.Format("2006-01-02")
	dte.Encabezado.IdDoc.TpoTranVenta = 1

	if err := assignParties(&dte.Encabezado.Emisor, &dte.Encabezado.Receptor, certification); err != nil {
		return domain_sii.Dte34{}, err
	}

	sumNetoAfecto, sumExento, detalle, err := buildDetalle(caso.Items, true)
	if err != nil {
		return domain_sii.Dte34{}, err
	}

	dte.Detalle = detalle
	dte.Encabezado.Totales = calculateTotals(sumNetoAfecto, sumExento)
	dte.Referencia = append(dte.Referencia, buildSetReference(caso.Numero, folio, now))
	dte.TmstFirma = now.Format(time.RFC3339)

	xmlData, err := xml.Marshal(dte)
	if err != nil {
		return domain_sii.Dte34{}, fmt.Errorf("marshal DTE 34: %w", err)
	}
	if err := s.saveXMLFile(xmlData, caso.Numero); err != nil {
		return domain_sii.Dte34{}, fmt.Errorf("save DTE 34 XML: %w", err)
	}

	return dte, nil
}

func (s *SiiService) BuildDte61(caso domain_set_txt_parse.CasoCertificacion, certification domain_certification.Certification) (domain_sii.Dte61, error) {
	var dte domain_sii.Dte61

	now := time.Now()
	folio, err := resolveCaseFolio(caso)
	if err != nil {
		return domain_sii.Dte61{}, fmt.Errorf("extract folio for case %q: %w", caso.Numero, err)
	}

	dte.Encabezado.IdDoc.TipoDTE = 61
	dte.Encabezado.IdDoc.Folio = folio
	dte.Encabezado.IdDoc.FchEmis = now.Format("2006-01-02")
	dte.Encabezado.IdDoc.TpoTranVenta = 1

	if err := assignParties(&dte.Encabezado.Emisor, &dte.Encabezado.Receptor, certification); err != nil {
		return domain_sii.Dte61{}, err
	}

	refDocRef, codRef := parseReferencedDoc(caso.Referencia, 33, caso.RazonReferencia)
	forceExento := refDocRef == "34"

	sumNetoAfecto, sumExento, detalle, err := buildDetalle(caso.Items, forceExento)
	if err != nil {
		if len(caso.Items) == 0 {
			detalle = []domain_sii.Detalle{{
				NroLinDet: 1,
				NmbItem:   buildAdjustmentLegend(caso.RazonReferencia),
				MontoItem: 0,
			}}
		} else {
			return domain_sii.Dte61{}, err
		}
	}
	dte.Detalle = detalle
	dte.Encabezado.Totales = toTotalesNCND(calculateTotals(sumNetoAfecto, sumExento))

	dte.Referencia = append(dte.Referencia, buildSetReference(caso.Numero, folio, now))
	refFolio, err := extractReferenceFolio(caso)
	if err != nil {
		return domain_sii.Dte61{}, fmt.Errorf("extract referenced folio for case %q: %w", caso.Numero, err)
	}
	dte.Referencia = append(dte.Referencia, domain_sii.Referencia{
		NroLinRef: 2,
		TpoDocRef: refDocRef,
		FolioRef:  strconv.Itoa(refFolio),
		FchRef:    now.Format("2006-01-02"),
		CodRef:    codRef,
		RazonRef:  truncateRunes(caso.RazonReferencia, 90),
	})
	dte.TmstFirma = now.Format(time.RFC3339)

	xmlData, err := xml.Marshal(dte)
	if err != nil {
		return domain_sii.Dte61{}, fmt.Errorf("marshal DTE 61: %w", err)
	}
	if err := s.saveXMLFile(xmlData, caso.Numero); err != nil {
		return domain_sii.Dte61{}, fmt.Errorf("save DTE 61 XML: %w", err)
	}

	return dte, nil
}

func (s *SiiService) BuildDte56(caso domain_set_txt_parse.CasoCertificacion, certification domain_certification.Certification) (domain_sii.Dte56, error) {
	var dte domain_sii.Dte56

	now := time.Now()
	folio, err := resolveCaseFolio(caso)
	if err != nil {
		return domain_sii.Dte56{}, fmt.Errorf("extract folio for case %q: %w", caso.Numero, err)
	}

	dte.Encabezado.IdDoc.TipoDTE = 56
	dte.Encabezado.IdDoc.Folio = folio
	dte.Encabezado.IdDoc.FchEmis = now.Format("2006-01-02")
	dte.Encabezado.IdDoc.TpoTranVenta = 1

	if err := assignParties(&dte.Encabezado.Emisor, &dte.Encabezado.Receptor, certification); err != nil {
		return domain_sii.Dte56{}, err
	}

	refDocRef, codRef := parseReferencedDoc(caso.Referencia, 61, caso.RazonReferencia)
	forceExento := refDocRef == "34"

	sumNetoAfecto, sumExento, detalle, err := buildDetalle(caso.Items, forceExento)
	if err != nil {
		if len(caso.Items) == 0 {
			detalle = []domain_sii.Detalle{{
				NroLinDet: 1,
				NmbItem:   buildAdjustmentLegend(caso.RazonReferencia),
				MontoItem: 0,
			}}
		} else {
			return domain_sii.Dte56{}, err
		}
	}
	dte.Detalle = detalle
	dte.Encabezado.Totales = toTotalesNCND(calculateTotals(sumNetoAfecto, sumExento))

	dte.Referencia = append(dte.Referencia, buildSetReference(caso.Numero, folio, now))
	refFolio, err := extractReferenceFolio(caso)
	if err != nil {
		return domain_sii.Dte56{}, fmt.Errorf("extract referenced folio for case %q: %w", caso.Numero, err)
	}
	dte.Referencia = append(dte.Referencia, domain_sii.Referencia{
		NroLinRef: 2,
		TpoDocRef: refDocRef,
		FolioRef:  strconv.Itoa(refFolio),
		FchRef:    now.Format("2006-01-02"),
		CodRef:    codRef,
		RazonRef:  truncateRunes(caso.RazonReferencia, 90),
	})
	dte.TmstFirma = now.Format(time.RFC3339)

	xmlData, err := xml.Marshal(dte)
	if err != nil {
		return domain_sii.Dte56{}, fmt.Errorf("marshal DTE 56: %w", err)
	}
	if err := s.saveXMLFile(xmlData, caso.Numero); err != nil {
		return domain_sii.Dte56{}, fmt.Errorf("save DTE 56 XML: %w", err)
	}

	return dte, nil
}

func assignParties(emisor *domain_sii.Emisor, receptor *domain_sii.Receptor, certification domain_certification.Certification) error {
	emisor.RUTEmisor = normalizeRUT(certification.RutEmisor)
	emisor.RznSoc = truncateRunes(certification.RazonSocialEmisor, 100)
	emisor.GiroEmis = truncateRunes(certification.GiroEmisor, 80)
	emisor.CorreoEmisor = truncateRunes(certification.EmailEmisor, 80)

	actecoInt, err := strconv.Atoi(certification.ActecoEmisor)
	if err != nil {
		return fmt.Errorf("invalid ActecoEmisor: %w", err)
	}
	emisor.Acteco = []int{actecoInt}
	emisor.DirOrigen = truncateRunes(certification.DireccionEmisor, 70)
	emisor.CmnaOrigen = truncateRunes(certification.ComunaEmisor, 20)

	receptor.RUTRecep = normalizeRUT(certification.RutReceptor)
	receptor.RznSocRecep = truncateRunes(certification.RazonSocialReceptor, 100)
	receptor.GiroRecep = truncateRunes(certification.GiroReceptor, 80)
	receptor.Contacto = truncateRunes(certification.EmailReceptor, 80)
	receptor.CorreoRecep = truncateRunes(certification.EmailReceptor, 80)
	receptor.DirRecep = truncateRunes(certification.DireccionReceptor, 70)
	receptor.CmnaRecep = truncateRunes(certification.ComunaReceptor, 20)

	return nil
}

func truncateRunes(value string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(strings.TrimSpace(value))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max])
}

func normalizeRUT(value string) string {
	rut := strings.ToUpper(strings.TrimSpace(value))
	rut = strings.ReplaceAll(rut, ".", "")
	if !strings.Contains(rut, "-") && len(rut) > 1 {
		rut = rut[:len(rut)-1] + "-" + rut[len(rut)-1:]
	}
	return rut
}

func buildDetalle(items []domain_set_txt_parse.ItemCertificacion, forceExento bool) (int, int, []domain_sii.Detalle, error) {
	if len(items) == 0 {
		return 0, 0, nil, fmt.Errorf("no items provided")
	}

	detalle := make([]domain_sii.Detalle, 0, len(items))
	sumNetoAfecto := 0
	sumExento := 0

	for i, item := range items {
		if item.PrecioUnitario == nil {
			return 0, 0, nil, fmt.Errorf("item %d sin precio_unitario", i+1)
		}

		montoBase := float64(*item.PrecioUnitario) * float64(item.Cantidad)
		det := domain_sii.Detalle{
			NroLinDet: i + 1,
			NmbItem:   truncateRunes(item.Nombre, 80),
			QtyItem:   float64(item.Cantidad),
			PrcItem:   float64(*item.PrecioUnitario),
			UnmdItem:  "UN",
			MontoItem: int(montoBase),
		}

		if item.UnidadMedida != "" {
			det.UnmdItem = truncateRunes(item.UnidadMedida, 4)
		}

		if item.DescuentoItem != nil {
			det.DescuentoPct = *item.DescuentoItem
			descuentoMonto := int(math.Round(montoBase * (*item.DescuentoItem / 100.0)))
			det.DescuentoMonto = descuentoMonto
			det.MontoItem -= descuentoMonto
		}

		isExento := forceExento || strings.Contains(strings.ToUpper(item.Nombre), "EXENTO")
		if isExento {
			det.IndExe = 1
			sumExento += det.MontoItem
		} else {
			sumNetoAfecto += det.MontoItem
		}

		detalle = append(detalle, det)
	}

	return sumNetoAfecto, sumExento, detalle, nil
}

func calculateTotals(sumNetoAfecto, sumExento int) domain_sii.Totales {
	totales := domain_sii.Totales{
		MntNeto:  sumNetoAfecto,
		MntExe:   sumExento,
		MntTotal: sumNetoAfecto + sumExento,
	}

	if sumNetoAfecto > 0 {
		totales.TasaIVA = 19.0
		totales.IVA = int(math.Round(float64(sumNetoAfecto) * (19.0 / 100.0)))
		totales.MntTotal += totales.IVA
	}

	return totales
}

func toTotalesNCND(t domain_sii.Totales) domain_sii.TotalesNCND {
	return domain_sii.TotalesNCND{
		MntNeto:  t.MntNeto,
		MntExe:   t.MntExe,
		TasaIVA:  t.TasaIVA,
		IVA:      t.IVA,
		MntTotal: t.MntTotal,
	}
}

func buildSetReference(casoNumero string, folio int, now time.Time) domain_sii.Referencia {
	return domain_sii.Referencia{
		NroLinRef: 1,
		TpoDocRef: "SET",
		FolioRef:  strconv.Itoa(folio),
		FchRef:    now.Format("2006-01-02"),
		RazonRef:  truncateRunes("CASO "+casoNumero, 90),
	}
}

func parseReferencedDoc(referencia string, defaultDocType int, razon string) (string, int) {
	upperRef := strings.ToUpper(referencia)
	var docType string

	switch {
	case strings.Contains(upperRef, "NOTA DE CREDITO"):
		docType = "61"
	case strings.Contains(upperRef, "NOTA DE DEBITO"):
		docType = "56"
	case strings.Contains(upperRef, "FACTURA NO AFECTA") || strings.Contains(upperRef, "FACTURA EXENTA"):
		docType = "34"
	case strings.Contains(upperRef, "FACTURA"):
		docType = "33"
	default:
		docType = strconv.Itoa(defaultDocType)
	}

	return docType, inferCodRef(razon)
}

func inferCodRef(razon string) int {
	upper := strings.ToUpper(strings.TrimSpace(razon))
	switch {
	case strings.Contains(upper, "ANULA"):
		return 1
	case strings.Contains(upper, "CORRIGE"):
		return 2
	case strings.Contains(upper, "MODIFICA MONTO"), strings.Contains(upper, "MODIFICA"), strings.Contains(upper, "DEVOLUC"):
		return 3
	default:
		return 2
	}
}

func buildAdjustmentLegend(razon string) string {
	razon = strings.TrimSpace(razon)
	if razon == "" {
		return truncateRunes("AJUSTE DOCUMENTO REFERENCIADO", 80)
	}
	return truncateRunes(razon, 80)
}

func extractReferenceFolio(caso domain_set_txt_parse.CasoCertificacion) (int, error) {
	if caso.ReferenciaFolio > 0 {
		return caso.ReferenciaFolio, nil
	}
	referenciaCaso := caso.ReferenciaCaso
	if strings.TrimSpace(referenciaCaso) == "" {
		return 0, fmt.Errorf("referencia_caso is required")
	}
	return extractFolio(referenciaCaso)
}

func extractFolio(casoNumero string) (int, error) {
	parts := strings.Split(strings.TrimSpace(casoNumero), "-")
	if len(parts) < 2 {
		return 0, fmt.Errorf("invalid case number format")
	}
	folio, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return 0, fmt.Errorf("invalid folio in case number: %w", err)
	}
	return folio, nil
}

func resolveCaseFolio(caso domain_set_txt_parse.CasoCertificacion) (int, error) {
	if caso.Folio > 0 {
		return caso.Folio, nil
	}
	return extractFolio(caso.Numero)
}

func (s *SiiService) saveXMLFile(xmlData []byte, caseNumber string) error {
	xmlDir := "xmls"
	if err := os.MkdirAll(xmlDir, 0755); err != nil {
		return fmt.Errorf("create xmls directory: %w", err)
	}

	timestamp := time.Now().Format("20060102_150405")
	fileName := fmt.Sprintf("%s_%s.xml", caseNumber, timestamp)
	filePath := filepath.Join(xmlDir, fileName)

	if err := os.WriteFile(filePath, xmlData, 0644); err != nil {
		return fmt.Errorf("write XML file: %w", err)
	}

	fmt.Printf("XML saved to: %s\n", filePath)
	return nil
}
