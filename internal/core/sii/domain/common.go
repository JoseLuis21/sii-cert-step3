package domain_sii

import "encoding/xml"

// ============================================================================
// TIPOS COMUNES COMPARTIDOS ENTRE TODOS LOS DTEs
// ============================================================================
// Este archivo contiene las estructuras base que se repiten en múltiples
// tipos de documentos tributarios (33, 34, 39, 41, 52, 56, 61).
// Los DTEs específicos pueden usar estos tipos directamente o extenderlos
// mediante embedding cuando requieran campos adicionales.
// ============================================================================

// ========================
// Emisor (común a todos los DTEs)
// ========================

type Emisor struct {
	RUTEmisor string `xml:"RUTEmisor" json:"RUTEmisor"`
	RznSoc    string `xml:"RznSoc" json:"RznSoc"`
	GiroEmis  string `xml:"GiroEmis" json:"GiroEmis"`

	Telefono     string `xml:"Telefono,omitempty" json:"Telefono,omitempty"`
	CorreoEmisor string `xml:"CorreoEmisor,omitempty" json:"CorreoEmisor,omitempty"`

	// Acteco puede repetirse (hasta 4)
	Acteco      []int `xml:"Acteco,omitempty" json:"Acteco,omitempty"`
	CdgSIISucur int   `xml:"CdgSIISucur,omitempty" json:"CdgSIISucur,omitempty"`

	DirOrigen    string `xml:"DirOrigen" json:"DirOrigen"`
	CmnaOrigen   string `xml:"CmnaOrigen" json:"CmnaOrigen"`
	CiudadOrigen string `xml:"CiudadOrigen,omitempty" json:"CiudadOrigen,omitempty"`
}

// ========================
// Receptor (para facturas y documentos con receptor obligatorio)
// ========================

type Receptor struct {
	RUTRecep    string `xml:"RUTRecep" json:"RUTRecep"`
	CdgIntRecep string `xml:"CdgIntRecep,omitempty" json:"CdgIntRecep,omitempty"`

	RznSocRecep string `xml:"RznSocRecep" json:"RznSocRecep"`
	GiroRecep   string `xml:"GiroRecep,omitempty" json:"GiroRecep,omitempty"`

	Contacto    string `xml:"Contacto,omitempty" json:"Contacto,omitempty"`
	CorreoRecep string `xml:"CorreoRecep,omitempty" json:"CorreoRecep,omitempty"`

	DirRecep    string `xml:"DirRecep,omitempty" json:"DirRecep,omitempty"`
	CmnaRecep   string `xml:"CmnaRecep,omitempty" json:"CmnaRecep,omitempty"`
	CiudadRecep string `xml:"CiudadRecep,omitempty" json:"CiudadRecep,omitempty"`

	DirPostal    string `xml:"DirPostal,omitempty" json:"DirPostal,omitempty"`
	CmnaPostal   string `xml:"CmnaPostal,omitempty" json:"CmnaPostal,omitempty"`
	CiudadPostal string `xml:"CiudadPostal,omitempty" json:"CiudadPostal,omitempty"`
}

// ReceptorBoleta es para boletas (39/41) donde el receptor es más flexible
// (puede ser consumidor final, RUT genérico, etc.)
type ReceptorBoleta struct {
	RUTRecep string `xml:"RUTRecep,omitempty" json:"RUTRecep,omitempty"`

	RznSocRecep string `xml:"RznSocRecep,omitempty" json:"RznSocRecep,omitempty"`

	GiroRecep   string `xml:"GiroRecep,omitempty" json:"GiroRecep,omitempty"`
	Contacto    string `xml:"Contacto,omitempty" json:"Contacto,omitempty"`
	CorreoRecep string `xml:"CorreoRecep,omitempty" json:"CorreoRecep,omitempty"`

	DirRecep    string `xml:"DirRecep,omitempty" json:"DirRecep,omitempty"`
	CmnaRecep   string `xml:"CmnaRecep,omitempty" json:"CmnaRecep,omitempty"`
	CiudadRecep string `xml:"CiudadRecep,omitempty" json:"CiudadRecep,omitempty"`
}

// ========================
// Totales (estructura base con todos los campos posibles)
// ========================

type Totales struct {
	MntNeto int `xml:"MntNeto,omitempty" json:"MntNeto,omitempty"`
	MntExe  int `xml:"MntExe,omitempty" json:"MntExe,omitempty"`

	TasaIVA float64 `xml:"TasaIVA,omitempty" json:"TasaIVA,omitempty"`
	IVA     int     `xml:"IVA,omitempty" json:"IVA,omitempty"`

	// Opcionales (aparecen en ciertos casos: 33, 56, 61)
	IVAProp  int `xml:"IVAProp,omitempty" json:"IVAProp,omitempty"`
	IVANoRet int `xml:"IVANoRet,omitempty" json:"IVANoRet,omitempty"`

	ImptoReten []ImptoReten `xml:"ImptoReten,omitempty" json:"ImptoReten,omitempty"`

	MntTotal int `xml:"MntTotal" json:"MntTotal"`

	// Para servicios / cuentas (opcionales)
	MontoNF       int `xml:"MontoNF,omitempty" json:"MontoNF,omitempty"`
	TotalPeriodo  int `xml:"TotalPeriodo,omitempty" json:"TotalPeriodo,omitempty"`
	SaldoAnterior int `xml:"SaldoAnterior,omitempty" json:"SaldoAnterior,omitempty"`
	VlrPagar      int `xml:"VlrPagar,omitempty" json:"VlrPagar,omitempty"`
}

// TotalesNCND mantiene MntNeto/MntExe explícitos para NC/ND en certificación.
type TotalesNCND struct {
	MntNeto int `xml:"MntNeto" json:"MntNeto"`
	MntExe  int `xml:"MntExe" json:"MntExe"`

	TasaIVA float64 `xml:"TasaIVA,omitempty" json:"TasaIVA,omitempty"`
	IVA     int     `xml:"IVA,omitempty" json:"IVA,omitempty"`

	MntTotal int `xml:"MntTotal" json:"MntTotal"`
}

// TotalesGuia es para guías (52) donde MntTotal puede ser opcional
type TotalesGuia struct {
	MntNeto int `xml:"MntNeto,omitempty" json:"MntNeto,omitempty"`
	MntExe  int `xml:"MntExe,omitempty" json:"MntExe,omitempty"`

	TasaIVA float64 `xml:"TasaIVA,omitempty" json:"TasaIVA,omitempty"`
	IVA     int     `xml:"IVA,omitempty" json:"IVA,omitempty"`

	ImptoReten []ImptoReten `xml:"ImptoReten,omitempty" json:"ImptoReten,omitempty"`

	MntTotal int `xml:"MntTotal,omitempty" json:"MntTotal,omitempty"`
}

// TotalesBoleta es para boletas (39/41) con estructura más simple
type TotalesBoleta struct {
	MntNeto    int          `xml:"MntNeto,omitempty" json:"MntNeto,omitempty"`
	MntExe     int          `xml:"MntExe,omitempty" json:"MntExe,omitempty"`
	IVA        int          `xml:"IVA,omitempty" json:"IVA,omitempty"`
	ImptoReten []ImptoReten `xml:"ImptoReten,omitempty" json:"ImptoReten,omitempty"`
	MntTotal   int          `xml:"MntTotal" json:"MntTotal"`
}

// ========================
// ImptoReten (común a todos)
// ========================

type ImptoReten struct {
	TipoImp  string  `xml:"TipoImp,omitempty" json:"TipoImp,omitempty"`
	TasaImp  float64 `xml:"TasaImp,omitempty" json:"TasaImp,omitempty"`
	MontoImp int     `xml:"MontoImp,omitempty" json:"MontoImp,omitempty"`
}

// ========================
// IdDoc Base (campos comunes a todos los DTEs)
// ========================

type IdDocBase struct {
	TipoDTE int    `xml:"TipoDTE" json:"TipoDTE"`
	Folio   int    `xml:"Folio" json:"Folio"`
	FchEmis string `xml:"FchEmis" json:"FchEmis"` // AAAA-MM-DD

	IndServicio   int    `xml:"IndServicio,omitempty" json:"IndServicio,omitempty"`
	FmaPago       int    `xml:"FmaPago,omitempty" json:"FmaPago,omitempty"`
	PeriodoDesde  string `xml:"PeriodoDesde,omitempty" json:"PeriodoDesde,omitempty"`
	PeriodoHasta  string `xml:"PeriodoHasta,omitempty" json:"PeriodoHasta,omitempty"`
	TermPagoGlosa string `xml:"TermPagoGlosa,omitempty" json:"TermPagoGlosa,omitempty"`
	FchVenc       string `xml:"FchVenc,omitempty" json:"FchVenc,omitempty"`
	TpoTranVenta  int    `xml:"TpoTranVenta,omitempty" json:"TpoTranVenta,omitempty"`

	MedioPago  string `xml:"MedioPago,omitempty" json:"MedioPago,omitempty"`
	TpoCtaPago string `xml:"TpoCtaPago,omitempty" json:"TpoCtaPago,omitempty"`
	NumCtaPago string `xml:"NumCtaPago,omitempty" json:"NumCtaPago,omitempty"`

	MntBruto   int `xml:"MntBruto,omitempty" json:"MntBruto,omitempty"`
	IndMntNeto int `xml:"IndMntNeto,omitempty" json:"IndMntNeto,omitempty"`
}

// IdDocBoleta es para boletas (39/41) con campos más reducidos
type IdDocBoleta struct {
	TipoDTE int    `xml:"TipoDTE" json:"TipoDTE"`
	Folio   int    `xml:"Folio" json:"Folio"`
	FchEmis string `xml:"FchEmis" json:"FchEmis"` // AAAA-MM-DD

	IndServicio int `xml:"IndServicio,omitempty" json:"IndServicio,omitempty"`

	FmaPago   int    `xml:"FmaPago,omitempty" json:"FmaPago,omitempty"`
	MedioPago string `xml:"MedioPago,omitempty" json:"MedioPago,omitempty"`

	MntBruto   int `xml:"MntBruto,omitempty" json:"MntBruto,omitempty"`
	IndMntNeto int `xml:"IndMntNeto,omitempty" json:"IndMntNeto,omitempty"`
}

// IdDocGuia es para guía de despacho (52) con campos adicionales
type IdDocGuia struct {
	TipoDTE int    `xml:"TipoDTE" json:"TipoDTE"`
	Folio   int    `xml:"Folio" json:"Folio"`
	FchEmis string `xml:"FchEmis" json:"FchEmis"` // AAAA-MM-DD

	// Claves específicas de Guía
	TipoDespacho int `xml:"TipoDespacho,omitempty" json:"TipoDespacho,omitempty"`
	IndTraslado  int `xml:"IndTraslado,omitempty" json:"IndTraslado,omitempty"`

	IndServicio   int    `xml:"IndServicio,omitempty" json:"IndServicio,omitempty"`
	FmaPago       int    `xml:"FmaPago,omitempty" json:"FmaPago,omitempty"`
	FchVenc       string `xml:"FchVenc,omitempty" json:"FchVenc,omitempty"`
	PeriodoDesde  string `xml:"PeriodoDesde,omitempty" json:"PeriodoDesde,omitempty"`
	PeriodoHasta  string `xml:"PeriodoHasta,omitempty" json:"PeriodoHasta,omitempty"`
	TermPagoGlosa string `xml:"TermPagoGlosa,omitempty" json:"TermPagoGlosa,omitempty"`

	MntBruto   int `xml:"MntBruto,omitempty" json:"MntBruto,omitempty"`
	IndMntNeto int `xml:"IndMntNeto,omitempty" json:"IndMntNeto,omitempty"`
}

// ========================
// Detalle (común a todos los DTEs)
// ========================

type Detalle struct {
	NroLinDet int `xml:"NroLinDet" json:"NroLinDet"`

	// Puede repetirse (máx 5)
	CdgItem []CdgItem `xml:"CdgItem,omitempty" json:"CdgItem,omitempty"`

	// 1 = Exento (si es línea exenta)
	IndExe int `xml:"IndExe,omitempty" json:"IndExe,omitempty"`

	NmbItem string `xml:"NmbItem" json:"NmbItem"`
	DscItem string `xml:"DscItem,omitempty" json:"DscItem,omitempty"`

	QtyItem  float64 `xml:"QtyItem,omitempty" json:"QtyItem,omitempty"`
	UnmdItem string  `xml:"UnmdItem,omitempty" json:"UnmdItem,omitempty"`
	PrcItem  float64 `xml:"PrcItem,omitempty" json:"PrcItem,omitempty"`

	DescuentoPct   float64 `xml:"DescuentoPct,omitempty" json:"DescuentoPct,omitempty"`
	DescuentoMonto int     `xml:"DescuentoMonto,omitempty" json:"DescuentoMonto,omitempty"`
	RecargoPct     float64 `xml:"RecargoPct,omitempty" json:"RecargoPct,omitempty"`
	RecargoMonto   int     `xml:"RecargoMonto,omitempty" json:"RecargoMonto,omitempty"`

	// Puede repetirse (máx 2)
	CodImpAdic []string `xml:"CodImpAdic,omitempty" json:"CodImpAdic,omitempty"`

	MontoItem int `xml:"MontoItem" json:"MontoItem"`
}

// DetalleGuia es para guía (52) donde MontoItem puede ser opcional
type DetalleGuia struct {
	NroLinDet int `xml:"NroLinDet" json:"NroLinDet"`

	CdgItem []CdgItem `xml:"CdgItem,omitempty" json:"CdgItem,omitempty"`

	IndExe int `xml:"IndExe,omitempty" json:"IndExe,omitempty"`

	NmbItem string `xml:"NmbItem" json:"NmbItem"`
	DscItem string `xml:"DscItem,omitempty" json:"DscItem,omitempty"`

	QtyItem  float64 `xml:"QtyItem,omitempty" json:"QtyItem,omitempty"`
	UnmdItem string  `xml:"UnmdItem,omitempty" json:"UnmdItem,omitempty"`
	PrcItem  float64 `xml:"PrcItem,omitempty" json:"PrcItem,omitempty"`

	DescuentoPct   float64 `xml:"DescuentoPct,omitempty" json:"DescuentoPct,omitempty"`
	DescuentoMonto int     `xml:"DescuentoMonto,omitempty" json:"DescuentoMonto,omitempty"`
	RecargoPct     float64 `xml:"RecargoPct,omitempty" json:"RecargoPct,omitempty"`
	RecargoMonto   int     `xml:"RecargoMonto,omitempty" json:"RecargoMonto,omitempty"`

	CodImpAdic []string `xml:"CodImpAdic,omitempty" json:"CodImpAdic,omitempty"`

	MontoItem int `xml:"MontoItem,omitempty" json:"MontoItem,omitempty"`
}

// ========================
// CdgItem (común a todos)
// ========================

type CdgItem struct {
	TpoCodigo string `xml:"TpoCodigo,omitempty" json:"TpoCodigo,omitempty"`
	VlrCodigo string `xml:"VlrCodigo,omitempty" json:"VlrCodigo,omitempty"`
}

// ========================
// DscRcgGlobal (común a todos)
// ========================

type DscRcgGlobal struct {
	NroLinDR int     `xml:"NroLinDR" json:"NroLinDR"`
	TpoMov   string  `xml:"TpoMov" json:"TpoMov"` // D o R
	GlosaDR  string  `xml:"GlosaDR,omitempty" json:"GlosaDR,omitempty"`
	TpoValor string  `xml:"TpoValor" json:"TpoValor"` // % o $
	ValorDR  float64 `xml:"ValorDR" json:"ValorDR"`

	IndExeDR int `xml:"IndExeDR,omitempty" json:"IndExeDR,omitempty"`
}

// ========================
// Referencia (común a todos)
// ========================

type Referencia struct {
	NroLinRef int    `xml:"NroLinRef,omitempty" json:"NroLinRef,omitempty"`
	TpoDocRef string `xml:"TpoDocRef,omitempty" json:"TpoDocRef,omitempty"`
	FolioRef  string `xml:"FolioRef,omitempty" json:"FolioRef,omitempty"`
	FchRef    string `xml:"FchRef,omitempty" json:"FchRef,omitempty"` // AAAA-MM-DD
	CodRef    int    `xml:"CodRef,omitempty" json:"CodRef,omitempty"` // 1 anula, 2 corrige texto, 3 corrige montos
	RazonRef  string `xml:"RazonRef,omitempty" json:"RazonRef,omitempty"`
}

// ========================
// Transporte (común para la mayoría)
// ========================

type Transporte struct {
	Patente      string `xml:"Patente,omitempty" json:"Patente,omitempty"`
	RUTTrans     string `xml:"RUTTrans,omitempty" json:"RUTTrans,omitempty"`
	NombreChofer string `xml:"NombreChofer,omitempty" json:"NombreChofer,omitempty"`

	DirDest  string `xml:"DirDest,omitempty" json:"DirDest,omitempty"`
	CmnaDest string `xml:"CmnaDest,omitempty" json:"CmnaDest,omitempty"`
}

// TransporteGuia es para guía (52) con campos adicionales
type TransporteGuia struct {
	Patente  string `xml:"Patente,omitempty" json:"Patente,omitempty"`
	RUTTrans string `xml:"RUTTrans,omitempty" json:"RUTTrans,omitempty"`

	NombreChofer string `xml:"NombreChofer,omitempty" json:"NombreChofer,omitempty"`
	RUTChofer    string `xml:"RUTChofer,omitempty" json:"RUTChofer,omitempty"`
	NroLicencia  string `xml:"NroLicencia,omitempty" json:"NroLicencia,omitempty"`

	DirDest    string `xml:"DirDest,omitempty" json:"DirDest,omitempty"`
	CmnaDest   string `xml:"CmnaDest,omitempty" json:"CmnaDest,omitempty"`
	CiudadDest string `xml:"CiudadDest,omitempty" json:"CiudadDest,omitempty"`
}

// ========================
// SubTotInfo (común a la mayoría)
// ========================

type SubTotInfo struct {
	NroSTI      int    `xml:"NroSTI,omitempty" json:"NroSTI,omitempty"`
	GlosaSTI    string `xml:"GlosaSTI,omitempty" json:"GlosaSTI,omitempty"`
	OrdenSTI    int    `xml:"OrdenSTI,omitempty" json:"OrdenSTI,omitempty"`
	SubTotNeto  int    `xml:"SubTotNeto,omitempty" json:"SubTotNeto,omitempty"`
	SubTotExe   int    `xml:"SubTotExe,omitempty" json:"SubTotExe,omitempty"`
	SubTotIVA   int    `xml:"SubTotIVA,omitempty" json:"SubTotIVA,omitempty"`
	SubTotAdic  int    `xml:"SubTotAdic,omitempty" json:"SubTotAdic,omitempty"`
	SubTotTotal int    `xml:"SubTotTotal,omitempty" json:"SubTotTotal,omitempty"`
}

// ========================
// Comisiones (común donde existe)
// ========================

type Comisiones struct {
	NroLinCom    int     `xml:"NroLinCom,omitempty" json:"NroLinCom,omitempty"`
	TipoMovim    string  `xml:"TipoMovim,omitempty" json:"TipoMovim,omitempty"` // D/R según implementación
	Glosa        string  `xml:"Glosa,omitempty" json:"Glosa,omitempty"`
	TasaComision float64 `xml:"TasaComision,omitempty" json:"TasaComision,omitempty"`
	ValComision  int     `xml:"ValComision,omitempty" json:"ValComision,omitempty"`
}

// ========================
// OtraMoneda (estructura completa con todos los campos posibles)
// ========================

type OtraMoneda struct {
	TpoMoneda string  `xml:"TpoMoneda,omitempty" json:"TpoMoneda,omitempty"`
	TpoCambio float64 `xml:"TpoCambio,omitempty" json:"TpoCambio,omitempty"`

	MntNetoOtrMnd int `xml:"MntNetoOtrMnd,omitempty" json:"MntNetoOtrMnd,omitempty"`
	MntExeOtrMnd  int `xml:"MntExeOtrMnd,omitempty" json:"MntExeOtrMnd,omitempty"`
	IVAOtrMnd     int `xml:"IVAOtrMnd,omitempty" json:"IVAOtrMnd,omitempty"`
	MntTotOtrMnd  int `xml:"MntTotOtrMnd,omitempty" json:"MntTotOtrMnd,omitempty"`
}

// ========================
// TED (Timbre Electrónico) - común a todos
// ========================

type TED struct {
	DD struct {
		RE    string `xml:"RE" json:"RE"`
		TD    string `xml:"TD" json:"TD"`
		F     string `xml:"F" json:"F"`
		FE    string `xml:"FE" json:"FE"`
		RR    string `xml:"RR" json:"RR"`
		RSR   string `xml:"RSR" json:"RSR"`
		MNT   string `xml:"MNT" json:"MNT"`
		IT1   string `xml:"IT1" json:"IT1"`
		TSTED string `xml:"TSTED" json:"TSTED"`
	} `xml:"DD" json:"DD"`
	FRMT string `xml:"FRMT" json:"FRMT"`
}

type TEDDD struct {
	RE    string `xml:"RE" json:"RE"`
	TD    string `xml:"TD" json:"TD"`
	F     string `xml:"F" json:"F"`
	FE    string `xml:"FE" json:"FE"`
	RR    string `xml:"RR" json:"RR"`
	RSR   string `xml:"RSR" json:"RSR"`
	MNT   string `xml:"MNT" json:"MNT"`
	IT1   string `xml:"IT1" json:"IT1"`
	TSTED string `xml:"TSTED" json:"TSTED"`
}

// Estructura de la carátula del DTE
type Caratula struct {
	RutEmisor    string
	RutEnvia     string
	RutReceptor  string
	FchResol     string
	NroResol     string
	TmstFirmaEnv string
	TpoDte       string
	NroDte       string
}

// GET Token y Seed SII
type Seed struct {
	XMLName xml.Name
	Body    struct {
		XMLName         xml.Name
		GetSeedResponse struct {
			XMLName       xml.Name
			GetSeedReturn string `xml:"getSeedReturn"`
		} `xml:"getSeedResponse"`
	}
}
type Token struct {
	XMLName xml.Name
	Body    struct {
		XMLName          xml.Name
		GetTokenResponse struct {
			XMLName        xml.Name
			GetTokenReturn string `xml:"getTokenReturn"`
		} `xml:"getTokenResponse"`
	}
}

type SiiResponse struct {
	ReceptionDate string `json:"receptionDate,omitempty"`
	TrackID       string `json:"trackId,omitempty"`
	UrlXML        string `json:"urlXml,omitempty"`
	UrlXMLRecep   string `json:"urlXmlRecep,omitempty"`
	Fault         *struct {
		Message string `json:"message,omitempty"`
	} `json:"fault,omitempty"`
}

type SiiResponseHtml struct {
	TrackID       string
	ReceptionDate string
	RUT           string
	AgentRUT      string
	FileName      string
}

var StatusMessages = map[string]string{
	"1": "El sender no tiene permiso para enviar",
	"2": "Error en tamaño del archivo",
	"3": "Archivo cortado",
	"5": "No está autenticado",
	"6": "Empresa no autorizada a enviar archivos",
	"7": "Esquema inválido",
	"8": "Firma del documento",
	"9": "Sistema bloqueado",
}

type EmisorBoleta struct {
	RUTEmisor    string `xml:"RUTEmisor" json:"RUTEmisor"`
	RznSocEmisor string `xml:"RznSocEmisor" json:"RznSocEmisor"`
	GiroEmisor   string `xml:"GiroEmisor" json:"GiroEmisor"`
	Telefono     string `xml:"Telefono,omitempty" json:"Telefono,omitempty"`
	CorreoEmisor string `xml:"CorreoEmisor,omitempty" json:"CorreoEmisor,omitempty"`
	CdgSIISucur  int    `xml:"CdgSIISucur,omitempty" json:"CdgSIISucur,omitempty"`
	DirOrigen    string `xml:"DirOrigen" json:"DirOrigen"`
	CmnaOrigen   string `xml:"CmnaOrigen" json:"CmnaOrigen"`
	CiudadOrigen string `xml:"CiudadOrigen,omitempty" json:"CiudadOrigen,omitempty"`
}
