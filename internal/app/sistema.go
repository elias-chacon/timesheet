// Package app reúne os serviços expostos ao frontend pelos bindings do Wails (DT-07).
package app

// SistemaService informa ao frontend dados do próprio aplicativo.
type SistemaService struct {
	versao string
}

// NewSistemaService cria o serviço com a versão embutida no build.
func NewSistemaService(versao string) *SistemaService {
	return &SistemaService{versao: versao}
}

// Versao devolve a versão no formato 1.MINOR.BUILD (RNF08), exibida em "Sobre".
func (s *SistemaService) Versao() string {
	return s.versao
}
