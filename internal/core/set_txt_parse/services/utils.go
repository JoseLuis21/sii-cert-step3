package services_set_txt_parse

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

func ParseCertificacionTXTFile(base64Content string) ([]domain_set_txt_parse.CasoCertificacion, error) {
	// Decodificar base64
	data, err := base64.StdEncoding.DecodeString(base64Content)
	if err != nil {
		return nil, fmt.Errorf("decodificar base64: %w", err)
	}

	// Crear reader desde bytes decodificados
	reader := bytes.NewReader(data)

	// Decoder ISO-8859-1
	isoReader := transform.NewReader(reader, charmap.ISO8859_1.NewDecoder())

	sc := bufio.NewScanner(isoReader)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)

	return ParseCertificacionTXT(sc)
}

func ParseCertificacionTXT(sc *bufio.Scanner) ([]domain_set_txt_parse.CasoCertificacion, error) {
	const maxCapacity = 1024 * 1024
	buf := make([]byte, 64*1024)
	sc.Buffer(buf, maxCapacity)

	var (
		result []domain_set_txt_parse.CasoCertificacion
		curr   *domain_set_txt_parse.CasoCertificacion
		mode   domain_set_txt_parse.TableMode
	)

	flushCurr := func() {
		if curr == nil {
			return
		}
		curr.Documento = strings.TrimSpace(curr.Documento)
		curr.Referencia = strings.TrimSpace(curr.Referencia)
		curr.RazonReferencia = strings.TrimSpace(curr.RazonReferencia)
		for i := range curr.Items {
			curr.Items[i].Nombre = strings.TrimSpace(curr.Items[i].Nombre)
		}
		result = append(result, *curr)
		curr = nil
		mode = domain_set_txt_parse.TableMode{}
	}

	for sc.Scan() {
		raw := sc.Text()
		line := normalizeSpaces(raw)
		if strings.TrimSpace(line) == "" {
			continue
		}
		if isLibroSectionStart(line) {
			flushCurr()
			break
		}

		// nuevo caso
		if m := domain_set_txt_parse.ReCaseHeader.FindStringSubmatch(line); m != nil {
			flushCurr()
			curr = &domain_set_txt_parse.CasoCertificacion{Numero: m[1]}
			continue
		}
		if curr == nil {
			continue
		}

		if domain_set_txt_parse.ReSeparator.MatchString(line) {
			continue
		}

		// headers clave
		if m := domain_set_txt_parse.ReDocLine.FindStringSubmatch(line); m != nil {
			curr.Documento = cleanValue(m[1])
			mode = domain_set_txt_parse.TableMode{} // corta items
			continue
		}
		if m := domain_set_txt_parse.ReRefLine.FindStringSubmatch(line); m != nil {
			curr.Referencia = cleanValue(m[1])
			mode = domain_set_txt_parse.TableMode{} // corta items
			continue
		}
		if m := domain_set_txt_parse.ReRazonLine.FindStringSubmatch(line); m != nil {
			curr.RazonReferencia = cleanValue(m[1])
			mode = domain_set_txt_parse.TableMode{} // corta items
			continue
		}
		if m := domain_set_txt_parse.ReDescGlobal.FindStringSubmatch(line); m != nil {
			val := parseFloatFlexible(m[1])
			curr.DescuentoGlobal = &val
			continue
		}

		// header de tabla items (solo si parece header real, no "ITEM 2 AFECTO ...")
		if isItemsHeaderLine(line) {
			mode = detectTableModeFromHeader(line)
			mode.InItems = true
			continue
		}

		// parse items
		if mode.InItems {
			if it, ok := parseItemLineByMode(line, mode); ok {
				curr.Items = append(curr.Items, *it)
			}
			continue
		}
	}

	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}

	flushCurr()
	return result, nil
}

func isItemsHeaderLine(line string) bool {
	// Debe empezar por ITEM, y además contener alguna palabra típica de columnas.
	up := strings.ToUpper(strings.TrimSpace(line))
	if !strings.HasPrefix(up, "ITEM") {
		return false
	}
	return strings.Contains(up, "CANTIDAD") ||
		strings.Contains(up, "PRECIO") ||
		strings.Contains(up, "VALOR") ||
		strings.Contains(up, "UNITARIO") ||
		strings.Contains(up, "DESCUENTO") ||
		strings.Contains(up, "UNIDAD")
}

func detectTableModeFromHeader(line string) domain_set_txt_parse.TableMode {
	up := strings.ToUpper(line)
	return domain_set_txt_parse.TableMode{
		HasQty:      strings.Contains(up, "CANTIDAD"),
		HasPrice:    strings.Contains(up, "PRECIO") || strings.Contains(up, "VALOR") || strings.Contains(up, "UNITARIO"),
		HasDiscount: strings.Contains(up, "DESCUENTO"),
		HasUnit:     strings.Contains(up, "UNIDAD") && strings.Contains(up, "MEDIDA"), // NUEVO
	}
}

func parseItemLineByMode(line string, mode domain_set_txt_parse.TableMode) (*domain_set_txt_parse.ItemCertificacion, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, false
	}

	// 1) Descuento al final (opcional)
	var descuento *float64
	if m := domain_set_txt_parse.RePercentEnd.FindStringSubmatch(line); m != nil {
		d := parseFloatFlexible(m[1])
		descuento = &d

		// corta el % del final
		pos := strings.LastIndex(line, "%")
		if pos > 0 {
			line = strings.TrimSpace(line[:pos])
		}
		// quita el último int (el número del descuento) si quedó al final
		if mm := domain_set_txt_parse.ReLastIntEnd.FindStringSubmatch(line); mm != nil {
			line = strings.TrimSpace(line[:len(line)-len(mm[0])])
		}
	}

	// 2) Tabla SIN precio: último número es cantidad
	if !mode.HasPrice {
		m := domain_set_txt_parse.ReLastIntEnd.FindStringSubmatch(line)
		if m == nil {
			return nil, false
		}
		qty, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, false
		}
		name := strings.TrimSpace(line[:len(line)-len(m[0])])
		name = cleanValue(name)
		if name == "" {
			return nil, false
		}
		item := &domain_set_txt_parse.ItemCertificacion{
			Nombre:   name,
			Cantidad: qty,
		}
		if descuento != nil {
			item.DescuentoItem = descuento
		}
		return item, true
	}

	// 3) Tabla CON precio: último número = precio/valor unitario
	m := domain_set_txt_parse.ReLastIntEnd.FindStringSubmatch(line)
	if m == nil {
		return nil, false
	}
	valor, err := strconv.Atoi(m[1])
	if err != nil {
		return nil, false
	}
	prefix := strings.TrimSpace(line[:len(line)-len(m[0])])
	if prefix == "" {
		return nil, false
	}

	// 4) Si header trae UNIDAD MEDIDA: nombre | cantidad | unidad | precio
	if mode.HasUnit {
		toks := strings.Fields(prefix)
		if len(toks) == 0 {
			return nil, false
		}

		// buscar la cantidad como el ÚLTIMO token numérico
		qIdx := -1
		for i := len(toks) - 1; i >= 0; i-- {
			if _, err := strconv.Atoi(toks[i]); err == nil {
				qIdx = i
				break
			}
		}

		// Si no encontramos cantidad, asumimos qty=1 y todo es nombre
		cantidad := 1
		nombreToks := toks
		unidadToks := []string{}

		if qIdx != -1 {
			q, err := strconv.Atoi(toks[qIdx])
			if err == nil {
				cantidad = q
			}
			nombreToks = toks[:qIdx]
			if qIdx+1 < len(toks) {
				unidadToks = toks[qIdx+1:]
			}
		}

		nombre := cleanValue(strings.Join(nombreToks, " "))
		if nombre == "" {
			return nil, false
		}
		unidad := cleanValue(strings.Join(unidadToks, " "))

		item := &domain_set_txt_parse.ItemCertificacion{
			Nombre:       nombre,
			Cantidad:     cantidad,
			UnidadMedida: unidad,
			PrecioUnitario: func() *int {
				v := valor
				return &v
			}(),
		}
		if descuento != nil {
			item.DescuentoItem = descuento
		}
		return item, true
	}

	// 5) Tabla con precio SIN unidad: nombre | cantidad | precio
	// cantidad = último entero dentro del prefix (así "ITEM 2 AFECTO 953 ..." qty=953)
	ints := domain_set_txt_parse.ReAllInts.FindAllStringIndex(prefix, -1)

	cantidad := 1
	nombre := prefix

	if len(ints) > 0 {
		last := ints[len(ints)-1]
		qStr := prefix[last[0]:last[1]]
		q, err := strconv.Atoi(qStr)
		if err == nil {
			cantidad = q
			nombre = strings.TrimSpace(prefix[:last[0]])
		}
	}

	nombre = cleanValue(nombre)
	if nombre == "" {
		return nil, false
	}

	item := &domain_set_txt_parse.ItemCertificacion{
		Nombre:   nombre,
		Cantidad: cantidad,
		PrecioUnitario: func() *int {
			v := valor
			return &v
		}(),
	}
	if descuento != nil {
		item.DescuentoItem = descuento
	}
	return item, true
}

func EnrichReferencias(casos *[]domain_set_txt_parse.CasoCertificacion) {
	for i := range *casos {
		ref := strings.TrimSpace((*casos)[i].Referencia)
		if ref == "" {
			continue
		}
		if m := domain_set_txt_parse.ReRefCaso.FindStringSubmatch(ref); m != nil {
			(*casos)[i].ReferenciaCaso = m[1]
		}
	}
}

func normalizeSpaces(s string) string {
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func cleanValue(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func parseFloatFlexible(s string) float64 {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ",", ".")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

func isLibroSectionStart(line string) bool {
	up := strings.ToUpper(strings.TrimSpace(line))
	return strings.HasPrefix(up, "SET LIBRO")
}
