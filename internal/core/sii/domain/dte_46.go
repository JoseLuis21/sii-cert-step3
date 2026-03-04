package domain_sii

import "encoding/xml"

// ========================
// DTE (raíz) - Factura de Compra Electrónica (46)
// ========================

type Dte46 struct {
	XMLName      xml.Name       `xml:"Documento" json:"-"`
	Encabezado   Encabezado46   `xml:"Encabezado" json:"Encabezado"`
	Detalle      []Detalle      `xml:"Detalle" json:"Detalle"`
	DscRcgGlobal []DscRcgGlobal `xml:"DscRcgGlobal,omitempty" json:"DscRcgGlobal,omitempty"`
	Referencia   []Referencia   `xml:"Referencia,omitempty" json:"Referencia,omitempty"`

	// Opcionales
	Comisiones []Comisiones `xml:"Comisiones,omitempty" json:"Comisiones,omitempty"`
	SubTotInfo []SubTotInfo `xml:"SubTotInfo,omitempty" json:"SubTotInfo,omitempty"`
	Transporte *Transporte  `xml:"Transporte,omitempty" json:"Transporte,omitempty"`
	OtraMoneda *OtraMoneda  `xml:"OtraMoneda,omitempty" json:"OtraMoneda,omitempty"`

	// TED y timestamp
	TED       TED    `xml:"TED" json:"TED"`
	TmstFirma string `xml:"TmstFirma" json:"TmstFirma"`
}

// ========================
// Encabezado 46
// ========================

type Encabezado46 struct {
	IdDoc    IdDocBase `xml:"IdDoc" json:"IdDoc"`
	Emisor   Emisor    `xml:"Emisor" json:"Emisor"`
	Receptor Receptor  `xml:"Receptor" json:"Receptor"`
	Totales  Totales   `xml:"Totales" json:"Totales"`
}
