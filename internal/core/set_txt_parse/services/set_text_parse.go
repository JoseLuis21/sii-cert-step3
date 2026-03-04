package services_set_txt_parse

import (
	"fmt"

	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
	ports_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/ports"
)

type SetTxtParseService struct {
}

func NewSetTxtParseService() ports_set_txt_parse.BusinessService {
	return &SetTxtParseService{}
}

func (s *SetTxtParseService) ProcessSetTxtFile(setSii string) ([]domain_set_txt_parse.CasoCertificacion, error) {
	var casos []domain_set_txt_parse.CasoCertificacion

	casos, err := ParseCertificacionTXTFile(setSii)
	if err != nil {
		return nil, fmt.Errorf("parse setSiiBase64: %w", err)
	}

	EnrichReferencias(&casos)

	return casos, nil
}
