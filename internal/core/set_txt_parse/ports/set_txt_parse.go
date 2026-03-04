package ports_set_txt_parse

import domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"

type BusinessService interface {
	ProcessSetTxtFile(setSii string) ([]domain_set_txt_parse.CasoCertificacion, error)
}
