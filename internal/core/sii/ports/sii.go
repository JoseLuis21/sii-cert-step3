package ports_sii

import (
	domain_certification "github.com/JoseLuis21/sii-cert-step3/internal/core/certification/domain"
	domain_set_txt_parse "github.com/JoseLuis21/sii-cert-step3/internal/core/set_txt_parse/domain"
	domain_sii "github.com/JoseLuis21/sii-cert-step3/internal/core/sii/domain"
)

type BusinessService interface {
	BuildDte33(caso domain_set_txt_parse.CasoCertificacion, emisor domain_certification.Certification) (domain_sii.Dte33, error)
	BuildDte34(caso domain_set_txt_parse.CasoCertificacion, emisor domain_certification.Certification) (domain_sii.Dte34, error)
	BuildDte61(caso domain_set_txt_parse.CasoCertificacion, emisor domain_certification.Certification) (domain_sii.Dte61, error)
	BuildDte56(caso domain_set_txt_parse.CasoCertificacion, emisor domain_certification.Certification) (domain_sii.Dte56, error)
}
