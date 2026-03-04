package domain_sii

import "encoding/xml"

// ========================
// DTE (raíz) - Factura Electrónica Afecta (33)
// ========================
// Usa tipos comunes de common.go

// Dte33 corresponde a <Documento ID="...">...</Documento>
type Dte33 struct {
	XMLName      xml.Name       `xml:"Documento" json:"-"`
	Encabezado   Encabezado33   `xml:"Encabezado" json:"Encabezado"`
	Detalle      []Detalle      `xml:"Detalle" json:"Detalle"`
	DscRcgGlobal []DscRcgGlobal `xml:"DscRcgGlobal,omitempty" json:"DscRcgGlobal,omitempty"`
	Referencia   []Referencia   `xml:"Referencia,omitempty" json:"Referencia,omitempty"`

	// Opcionales que pueden aparecer según caso
	Comisiones []Comisiones `xml:"Comisiones,omitempty" json:"Comisiones,omitempty"`
	SubTotInfo []SubTotInfo `xml:"SubTotInfo,omitempty" json:"SubTotInfo,omitempty"`
	Transporte *Transporte  `xml:"Transporte,omitempty" json:"Transporte,omitempty"`
	OtraMoneda *OtraMoneda  `xml:"OtraMoneda,omitempty" json:"OtraMoneda,omitempty"`

	// TED (timbre) y timestamp de firma del documento
	TED       TED    `xml:"TED" json:"TED"`
	TmstFirma string `xml:"TmstFirma" json:"TmstFirma"`
}

// ========================
// Encabezado
// ========================

type Encabezado33 struct {
	IdDoc    IdDocBase `xml:"IdDoc" json:"IdDoc"`
	Emisor   Emisor    `xml:"Emisor" json:"Emisor"`
	Receptor Receptor  `xml:"Receptor" json:"Receptor"`
	Totales  Totales   `xml:"Totales" json:"Totales"`
}
