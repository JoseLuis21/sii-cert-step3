package domain_sii

import "encoding/xml"

// ========================
// DTE (raíz) - Nota de Débito Electrónica (56)
// ========================
// Usa tipos comunes de common.go

// Dte56 corresponde a <Documento ID="...">...</Documento>
type Dte56 struct {
	XMLName      xml.Name       `xml:"Documento" json:"-"`
	Encabezado   Encabezado56   `xml:"Encabezado" json:"Encabezado"`
	Detalle      []Detalle      `xml:"Detalle" json:"Detalle"`
	DscRcgGlobal []DscRcgGlobal `xml:"DscRcgGlobal,omitempty" json:"DscRcgGlobal,omitempty"`
	Referencia   []Referencia   `xml:"Referencia,omitempty" json:"Referencia,omitempty"`

	// Opcionales útiles
	Comisiones []Comisiones `xml:"Comisiones,omitempty" json:"Comisiones,omitempty"`
	SubTotInfo []SubTotInfo `xml:"SubTotInfo,omitempty" json:"SubTotInfo,omitempty"`
	Transporte *Transporte  `xml:"Transporte,omitempty" json:"Transporte,omitempty"`
	OtraMoneda *OtraMoneda  `xml:"OtraMoneda,omitempty" json:"OtraMoneda,omitempty"`

	// TED y timestamp de firma
	TED       TED    `xml:"TED" json:"TED"`
	TmstFirma string `xml:"TmstFirma" json:"TmstFirma"`
}

// ========================
// Encabezado
// ========================

type Encabezado56 struct {
	IdDoc    IdDocBase   `xml:"IdDoc" json:"IdDoc"`
	Emisor   Emisor      `xml:"Emisor" json:"Emisor"`
	Receptor Receptor    `xml:"Receptor" json:"Receptor"`
	Totales  TotalesNCND `xml:"Totales" json:"Totales"`
}
