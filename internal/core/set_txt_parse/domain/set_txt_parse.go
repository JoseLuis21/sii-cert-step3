package domain_set_txt_parse

import "regexp"

type CasoCertificacion struct {
	Numero          string              `json:"numero"`
	Folio           int                 `json:"folio,omitempty"`
	Documento       string              `json:"documento,omitempty"`
	Referencia      string              `json:"referencia,omitempty"`
	RazonReferencia string              `json:"razon_referencia,omitempty"`
	Items           []ItemCertificacion `json:"items,omitempty"`

	DescuentoGlobal *float64 `json:"descuento_global,omitempty"`

	// Extra: caso referenciado (si viene "CASO 1088795-1" dentro del texto)
	ReferenciaCaso  string `json:"referencia_caso,omitempty"`
	ReferenciaFolio int    `json:"referencia_folio,omitempty"`
}

type ItemCertificacion struct {
	Nombre         string   `json:"nombre"`
	Cantidad       int      `json:"cantidad"`
	UnidadMedida   string   `json:"unidad_medida,omitempty"`
	PrecioUnitario *int     `json:"precio_unitario,omitempty"`
	DescuentoItem  *float64 `json:"descuento_item,omitempty"` // porcentaje
}

type PurchaseBookEntry struct {
	TipoDocumento  string `json:"tipo_documento"`
	Folio          string `json:"folio"`
	Observacion    string `json:"observacion,omitempty"`
	MontoExento    int    `json:"monto_exento,omitempty"`
	MontoNeto      int    `json:"monto_neto,omitempty"`
	CodIVAnoRec    string `json:"cod_iva_no_rec,omitempty"`
	CodOtroImp     string `json:"cod_otro_imp,omitempty"`
	TasaOtroImp    string `json:"tasa_otro_imp,omitempty"`
	FactorUsoComun string `json:"factor_iva_uso_comun,omitempty"`
}

var (
	ReCaseHeader = regexp.MustCompile(`^\s*CASO\s+(\d+-\d+)\s*$`)
	ReDocLine    = regexp.MustCompile(`^\s*DOCUMENTO\s+(.+?)\s*$`)
	ReRefLine    = regexp.MustCompile(`^\s*REFERENCIA\s+(.+?)\s*$`)
	ReRazonLine  = regexp.MustCompile(`^\s*RAZON\s+REFERENCIA\s+(.+?)\s*$`)

	ReDescGlobal = regexp.MustCompile(`(?i)^\s*DESCUENTO\s+GLOBAL.*?(\d+(?:[.,]\d+)?)\s*%\s*$`)
	ReSeparator  = regexp.MustCompile(`^\s*=+\s*$`)

	ReRefCaso = regexp.MustCompile(`(?i)\bCASO\s+(\d+-\d+)\b`)

	// parse helpers
	RePercentEnd = regexp.MustCompile(`(?i)\s+(\d+(?:[.,]\d+)?)\s*%\s*$`)
	ReLastIntEnd = regexp.MustCompile(`\s+(\d+)\s*$`)
	ReAllInts    = regexp.MustCompile(`\d+`)
)

type TableMode struct {
	InItems     bool
	HasQty      bool
	HasPrice    bool
	HasDiscount bool
	HasUnit     bool // NUEVO
}
