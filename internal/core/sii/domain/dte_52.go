package domain_sii

import "encoding/xml"

// ========================
// DTE (raíz) - Guía de Despacho Electrónica (52)
// ========================
// Usa tipos comunes de common.go
// Nota: La guía tiene tipos específicos para IdDoc, Detalle y Transporte

// Dte52 corresponde a <Documento ID="...">...</Documento>
type Dte52 struct {
	XMLName      xml.Name       `xml:"Documento" json:"-"`
	Encabezado   Encabezado52   `xml:"Encabezado" json:"Encabezado"`
	Detalle      []Detalle      `xml:"Detalle" json:"Detalle"`
	DscRcgGlobal []DscRcgGlobal `xml:"DscRcgGlobal,omitempty" json:"DscRcgGlobal,omitempty"`
	Referencia   []Referencia   `xml:"Referencia,omitempty" json:"Referencia,omitempty"`

	// Guía suele usar mucho transporte
	Transporte *TransporteGuia `xml:"Transporte,omitempty" json:"Transporte,omitempty"`

	// Opcionales generales (mismo estilo)
	Comisiones []Comisiones `xml:"Comisiones,omitempty" json:"Comisiones,omitempty"`
	SubTotInfo []SubTotInfo `xml:"SubTotInfo,omitempty" json:"SubTotInfo,omitempty"`
	OtraMoneda *OtraMoneda  `xml:"OtraMoneda,omitempty" json:"OtraMoneda,omitempty"`

	// TED y timestamp
	TED       TED    `xml:"TED" json:"TED"`
	TmstFirma string `xml:"TmstFirma" json:"TmstFirma"`
}

// ========================
// Encabezado
// ========================

type Encabezado52 struct {
	IdDoc    IdDocGuia   `xml:"IdDoc" json:"IdDoc"`
	Emisor   Emisor      `xml:"Emisor" json:"Emisor"`
	Receptor Receptor    `xml:"Receptor" json:"Receptor"`
	Totales  TotalesGuia `xml:"Totales" json:"Totales"`
}
