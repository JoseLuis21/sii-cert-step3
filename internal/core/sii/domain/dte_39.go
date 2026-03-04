package domain_sii

import "encoding/xml"

// ========================
// DTE (raíz) - Boleta Electrónica Afecta (39)
// ========================
// Usa tipos comunes de common.go

// Dte39 corresponde a <Documento ID="...">...</Documento>
type Dte39 struct {
	XMLName      xml.Name       `xml:"Documento" json:"-"`
	Encabezado   Encabezado39   `xml:"Encabezado" json:"Encabezado"`
	Detalle      []Detalle      `xml:"Detalle" json:"Detalle"`
	DscRcgGlobal []DscRcgGlobal `xml:"DscRcgGlobal,omitempty" json:"DscRcgGlobal,omitempty"`
	Referencia   []Referencia   `xml:"Referencia,omitempty" json:"Referencia,omitempty"`

	// Opcionales
	SubTotInfo []SubTotInfo `xml:"SubTotInfo,omitempty" json:"SubTotInfo,omitempty"`
	OtraMoneda *OtraMoneda  `xml:"OtraMoneda,omitempty" json:"OtraMoneda,omitempty"`

	// TED y timestamp
	TED       TED    `xml:"TED" json:"TED"`
	TmstFirma string `xml:"TmstFirma" json:"TmstFirma"`
}

// ========================
// Encabezado
// ========================

type Encabezado39 struct {
	IdDoc    IdDocBoleta    `xml:"IdDoc" json:"IdDoc"`
	Emisor   EmisorBoleta   `xml:"Emisor" json:"Emisor"`
	Receptor ReceptorBoleta `xml:"Receptor" json:"Receptor"`
	Totales  TotalesBoleta  `xml:"Totales" json:"Totales"`
}
