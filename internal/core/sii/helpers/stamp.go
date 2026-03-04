package helpers_sii

import (
	"bytes"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"math/big"
	"strings"

	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"time"

	helpers "github.com/JoseLuis21/sii-cert-step3/internal/shared"
	"github.com/beevik/etree"
	"golang.org/x/text/encoding/charmap"
)

// fillTedNodes llena los nodos del TED con los datos individuales proporcionados.
func fillTedNodes(
	docXML *etree.Document,
	rutEmisor string,
	tipoDTE int,
	folio int,
	fchEmis string,
	rutRecep string,
	rznSocRecep string,
	mntTotal int,
	nmbItem string,
) (*etree.Document, error) {
	// Validación de detalles
	if nmbItem == "" {
		err := errors.New("documento sin detalles, debe tener al menos uno")
		return nil, err
	}

	// Timestamp
	tsTed := time.Now().Format("2006-01-02T15:04:05")
	// TED
	docXML.FindElement(".//TED//DD//RE").SetText(FormatRut(rutEmisor))
	docXML.FindElement(".//TED//DD//TD").SetText(fmt.Sprintf("%v", tipoDTE))
	docXML.FindElement(".//TED//DD//F").SetText(strconv.Itoa(folio))
	docXML.FindElement(".//TED//DD//FE").SetText(fchEmis)
	docXML.FindElement(".//TED//DD//RR").SetText(FormatRut(rutRecep))
	rsr := helpers.CleanupChars(rznSocRecep)
	if len(rsr) > 40 {
		rsr = rsr[0:40]
	}
	docXML.FindElement(".//TED//DD//RSR").SetText(rsr)
	docXML.FindElement(".//TED//DD//MNT").SetText(strconv.Itoa(mntTotal))
	it1 := helpers.CleanupChars(nmbItem)
	if len(it1) > 40 {
		it1 = it1[0:40]
	}
	docXML.FindElement(".//TED//DD//IT1").SetText(it1)
	docXML.FindElement(".//TED//DD//TSTED").SetText(tsTed)
	docXML.FindElement(".//TED").CreateAttr("version", "1.0")
	docXML.IndentTabs()

	return docXML, nil
}

func SignSHA1WithRSA_PKCS1v15_Unsafe(priv *rsa.PrivateKey, data []byte) ([]byte, error) {
	if priv == nil || priv.N == nil || priv.D == nil {
		return nil, errors.New("invalid RSA key")
	}

	// 1) SHA1 hash
	sum := sha1.Sum(data)

	// 2) DigestInfo prefix for SHA1 + hash (ASN.1)
	// 3021300906052b0e03021a05000414 + 20 bytes hash
	digestInfoPrefix := []byte{
		0x30, 0x21,
		0x30, 0x09,
		0x06, 0x05, 0x2b, 0x0e, 0x03, 0x02, 0x1a,
		0x05, 0x00,
		0x04, 0x14,
	}
	T := append(digestInfoPrefix, sum[:]...)

	// 3) EMSA-PKCS1-v1_5 encode
	k := (priv.N.BitLen() + 7) / 8
	if k < len(T)+11 {
		return nil, errors.New("message too long for RSA key size")
	}

	EM := make([]byte, k)
	EM[0] = 0x00
	EM[1] = 0x01
	for i := 2; i < k-len(T)-1; i++ {
		EM[i] = 0xff
	}
	EM[k-len(T)-1] = 0x00
	copy(EM[k-len(T):], T)

	// 4) RSA op: sig = EM^d mod n
	m := new(big.Int).SetBytes(EM)
	s := new(big.Int).Exp(m, priv.D, priv.N).Bytes()

	// left pad
	if len(s) < k {
		out := make([]byte, k)
		copy(out[k-len(s):], s)
		s = out
	}
	return s, nil
}

func extractRawTag(xml []byte, tag string) ([]byte, error) {
	open := []byte("<" + tag)
	close := []byte("</" + tag + ">")

	start := bytes.Index(xml, open)
	if start < 0 {
		return nil, fmt.Errorf("<%s> not found", tag)
	}

	end := bytes.Index(xml[start:], close)
	if end < 0 {
		return nil, fmt.Errorf("</%s> not found", tag)
	}

	end = start + end + len(close)
	return xml[start:end], nil
}

func canonicalizeForSII(s string) string {
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\t", "")

	for {
		old := s
		s = strings.ReplaceAll(s, "> <", "><")
		s = strings.ReplaceAll(s, ">  <", "><")
		if s == old {
			break
		}
	}

	return strings.TrimSpace(s)
}

func canonicalizeForSIIExceptCAF(dd string) string {
	dd = strings.TrimSpace(dd)

	start := strings.Index(dd, "<CAF")
	if start == -1 {
		return canonicalizeForSII(dd)
	}

	relEnd := strings.Index(dd[start:], "</CAF>")
	if relEnd == -1 {
		return dd
	}
	end := start + relEnd + len("</CAF>")

	prefix := dd[:start]
	cafBlock := dd[start:end]
	suffix := dd[end:]

	prefix = canonicalizeForSII(prefix)
	suffix = canonicalizeForSII(suffix)

	return prefix + cafBlock + suffix
}

func extractFirstDD(xml string) (string, error) {
	start := strings.Index(xml, "<DD>")
	if start == -1 {
		return "", fmt.Errorf("<DD> not found")
	}
	end := strings.Index(xml[start:], "</DD>")
	if end == -1 {
		return "", fmt.Errorf("</DD> not found")
	}
	end = start + end + len("</DD>")
	return xml[start:end], nil
}

func replaceFirstDD(xml string, ddFinal string) (string, error) {
	oldDD, err := extractFirstDD(xml)
	if err != nil {
		return "", err
	}
	return strings.Replace(xml, oldDD, ddFinal, 1), nil
}

func normalizeForSIIISO88591(s string) string {
	r := strings.NewReplacer(
		"\u00A0", " ", // NBSP -> space

		"’", "'", "‘", "'", // curly apostrophes -> straight apostrophe
		"“", `"`, "”", `"`, // curly quotes -> straight quotes

		"–", "-", "—", "-", // en/em dash -> hyphen
		"…", "...", // ellipsis -> three dots

		"€", "EUR", // euro -> text (si te aparece)
	)
	return r.Replace(s)
}

func encodeISO88591Strict(s string) ([]byte, error) {
	enc := charmap.ISO8859_1.NewEncoder()

	// primero normalizamos (para evitar runes no soportados)
	s = normalizeForSIIISO88591(s)

	// intenta codificar
	b, err := enc.Bytes([]byte(s))
	if err == nil {
		return b, nil
	}

	// debug: encontrar el primer rune que rompe
	for _, rr := range s {
		if rr <= 0xFF {
			continue
		}
		// ojo: que sea >255 no significa siempre que falle, pero ayuda mucho
		return nil, fmt.Errorf("ISO-8859-1 no soporta rune %U (%q)", rr, rr)
	}

	// si no era >255, igual puede ser algún caso raro
	return nil, err
}

func debugFirstNonISO88591(s string) error {
	for i, r := range s {
		// ISO-8859-1 soporta solo U+0000..U+00FF
		if r > 0xFF {
			start := i - 20
			if start < 0 {
				start = 0
			}
			end := i + 20
			if end > len(s) {
				end = len(s)
			}

			return fmt.Errorf(
				"NON ISO-8859-1 rune %U (%q) at byteIndex=%d, context=%q",
				r, r, i, s[start:end],
			)
		}
	}
	return nil
}

func iso88591BytesToString(b []byte) string {
	// ISO-8859-1: byte 0..255 mapea directo a rune U+0000..U+00FF
	runes := make([]rune, len(b))
	for i, by := range b {
		runes[i] = rune(by)
	}
	return string(runes)
}

func extractRSASKPEMFromCAF(cafBytes []byte) (string, error) {
	rsaskRaw, err := extractRawTag(cafBytes, "RSASK")
	if err != nil {
		return "", err
	}

	// Convertir bytes ISO-8859-1 → string seguro
	rsaskStr := iso88591BytesToString(rsaskRaw)

	// Extraer solo el contenido PEM
	rsaskPEM := strings.TrimSpace(
		strings.TrimSuffix(
			strings.TrimPrefix(rsaskStr, "<RSASK>"),
			"</RSASK>",
		),
	)

	if rsaskPEM == "" {
		return "", fmt.Errorf("RSASK vacío")
	}

	return rsaskPEM, nil
}

func ParseRSAPrivateKeyFromPEM(pemText string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, errors.New("no PEM block found")
	}
	if block.Type != "RSA PRIVATE KEY" {
		return nil, fmt.Errorf("unsupported key type: %s", block.Type)
	}
	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

func CreateTedSafeXMLString(
	docXML *etree.Document,
	rutEmisor string,
	tipoDTE int,
	folio int,
	fchEmis string,
	rutRecep string,
	rznSocRecep string,
	mntTotal int,
	nmbItem string,
	cafBase64 string,
) (string, error) {

	// 1) decode CAF base64 (bytes ISO-8859-1 reales)
	cafRawBytes, err := base64.StdEncoding.DecodeString(cafBase64)
	if err != nil {
		return "", fmt.Errorf("decode CAF base64: %w", err)
	}

	// 2) RSASK PEM (RAW)
	rsaskPEM, err := extractRSASKPEMFromCAF(cafRawBytes)
	if err != nil {
		return "", err
	}

	// 3) llenar TED base
	// OJO: idealmente quita docXML.IndentTabs() de fillTedNodes para no meter whitespace
	docXML, err = fillTedNodes(docXML, rutEmisor, tipoDTE, folio, fchEmis, rutRecep, rznSocRecep, mntTotal, nmbItem)
	if err != nil {
		return "", err
	}

	ddEl := docXML.FindElement(".//TED/DD")
	if ddEl == nil {
		return "", fmt.Errorf("DD not found")
	}

	// Asegura que no haya CAF previo en el árbol
	for _, old := range ddEl.FindElements("./CAF") {
		ddEl.RemoveChild(old)
	}

	// 4) serializa DD sin CAF (desde el árbol)
	tmp := etree.NewDocument()
	tmp.SetRoot(ddEl.Copy())
	tmp.Indent(0)

	ddNoCAF, err := tmp.WriteToString()
	if err != nil {
		return "", err
	}

	ddNoCAF = strings.TrimSpace(ddNoCAF)
	ddNoCAF = strings.TrimPrefix(ddNoCAF, `<?xml version="1.0" encoding="UTF-8"?>`)

	// 5) CAF RAW exacto (no parsear, no tocar, no limpiar)
	cafRaw, err := extractRawTag(cafRawBytes, "CAF")
	if err != nil {
		return "", err
	}
	cafStr := iso88591BytesToString(cafRaw)

	if !strings.Contains(ddNoCAF, "<TSTED>") {
		return "", fmt.Errorf("DD missing <TSTED>")
	}

	// 6) construir DD final con CAF RAW antes de TSTED
	ddFinal := strings.Replace(ddNoCAF, "<TSTED>", cafStr+"<TSTED>", 1)

	// 7) canonicalización SOLO fuera del CAF (para FRMT)
	ddFinal = canonicalizeForSIIExceptCAF(ddFinal)

	// 8) validar ISO
	if err := debugFirstNonISO88591(ddFinal); err != nil {
		return "", err
	}

	ddFinal = strings.ReplaceAll(ddFinal, "\n", "")
	ddFinal = strings.ReplaceAll(ddFinal, "\r", "")
	ddFinal = strings.ReplaceAll(ddFinal, "\t", "")

	// Remover espacios entre > y <
	for {
		oldLen := len(ddFinal)
		ddFinal = strings.ReplaceAll(ddFinal, "> <", "><")
		ddFinal = strings.ReplaceAll(ddFinal, ">  <", "><")
		if len(ddFinal) == oldLen {
			break
		}
	}
	ddFinal = strings.TrimSpace(ddFinal)

	// 9) bytes ISO-8859-1 estrictos para firmar
	ddBytesISO, err := encodeISO88591Strict(ddFinal)
	if err != nil {
		return "", fmt.Errorf("encode ISO-8859-1: %w", err)
	}

	// 10) firmar FRMT con RSASK
	priv, err := ParseRSAPrivateKeyFromPEM(rsaskPEM)
	if err != nil {
		return "", err
	}

	signature, err := SignSHA1WithRSA_PKCS1v15_Unsafe(priv, ddBytesISO)
	if err != nil {
		return "", err
	}

	// 11) set FRMT en el árbol (esto es seguro)
	frmtEl := docXML.FindElement(".//TED/FRMT")
	if frmtEl == nil {
		return "", fmt.Errorf("FRMT not found")
	}
	frmtEl.SetText(base64.StdEncoding.EncodeToString(signature))
	frmtEl.RemoveAttr("algoritmo")
	frmtEl.CreateAttr("algoritmo", "SHA1withRSA")

	// 12) serializa XML completo (aún SIN CAF)
	xmlFull, err := docXML.WriteToString()
	if err != nil {
		return "", err
	}

	// 13) reemplaza el primer <DD>...</DD> por ddFinal (con CAF RAW exacto)
	xmlFull, err = replaceFirstDD(xmlFull, ddFinal)
	if err != nil {
		return "", err
	}

	// 14) IMPORTANTE: devuelve STRING final y NO lo vuelvas a parsear con etree
	return xmlFull, nil
}
