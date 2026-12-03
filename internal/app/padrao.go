package app

import (
	"context"
	"encoding/base64"
	"strings"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// RotuloPadrao é um rótulo da planilha na tela do padrão: o texto original e o
// valor atual (igual ao original quando não foi trocado).
type RotuloPadrao struct {
	Chave  string `json:"chave"`
	Grupo  string `json:"grupo"` // cabecalho ou tabela
	Padrao string `json:"padrao"`
	Valor  string `json:"valor"`
}

// ConfigPadrao é a tela Padrão da planilha (RF11).
type ConfigPadrao struct {
	Titulo           string         `json:"titulo"`
	Colaborador      string         `json:"colaborador"`
	Projeto          string         `json:"projeto"`
	Perfil           string         `json:"perfil"`
	ColunaInicial    string         `json:"colunaInicial"`
	Jornada          string         `json:"jornada"`   // HH:MM
	Logo             string         `json:"logo"`      // data URL; vazio = sem logo
	LogoFundo        string         `json:"logoFundo"` // #RRGGBB; vazio = sem cor
	Rotulos          []RotuloPadrao `json:"rotulos"`
	ProjetosSistemas []string       `json:"projetosSistemas"`
}

// PadraoService lê e grava o padrão da planilha e a lista de Projetos/Sistemas (RF11).
type PadraoService struct {
	banco *Banco
}

// NewPadraoService cria o serviço.
func NewPadraoService(banco *Banco) *PadraoService {
	return &PadraoService{banco: banco}
}

// Padrao devolve o padrão atual com todos os rótulos e a lista de Projetos/Sistemas.
func (s *PadraoService) Padrao(ctx context.Context) (ConfigPadrao, error) {
	st, err := s.banco.store()
	if err != nil {
		return ConfigPadrao{}, err
	}
	p, err := st.Padrao(ctx)
	if err != nil {
		return ConfigPadrao{}, err
	}
	nomes, err := st.ProjetosSistemas(ctx)
	if err != nil {
		return ConfigPadrao{}, err
	}
	c := ConfigPadrao{
		Titulo: p.Titulo, Colaborador: p.Colaborador, Projeto: p.Projeto, Perfil: p.Perfil,
		ColunaInicial:    p.ColunaInicial,
		LogoFundo:        p.LogoFundo,
		Jornada:          domain.FormatarHoras(jornada(p)),
		Rotulos:          make([]RotuloPadrao, 0, len(domain.Rotulos)),
		ProjetosSistemas: append([]string{}, nomes...),
	}
	for _, r := range domain.Rotulos {
		c.Rotulos = append(c.Rotulos, RotuloPadrao{Chave: r.Chave, Grupo: r.Grupo, Padrao: r.Padrao, Valor: p.Rotulo(r.Chave)})
	}
	if p.Logo != nil {
		c.Logo = dataURL(*p.Logo)
	}
	return c, nil
}

// SalvarPadrao valida e grava padrão e lista juntos; vale para as próximas
// planilhas (RN05), exceto a jornada, usada em todos os cálculos de horas.
func (s *PadraoService) SalvarPadrao(ctx context.Context, c ConfigPadrao) (ConfigPadrao, error) {
	st, err := s.banco.store()
	if err != nil {
		return ConfigPadrao{}, err
	}
	atual, err := st.Padrao(ctx)
	if err != nil {
		return ConfigPadrao{}, err
	}
	min, err := domain.ParseJornada(c.Jornada)
	if err != nil {
		return ConfigPadrao{}, err
	}
	p := domain.Padrao{
		Cabecalho:     domain.Cabecalho{Titulo: c.Titulo, Colaborador: c.Colaborador, Projeto: c.Projeto, Perfil: c.Perfil},
		ColunaInicial: c.ColunaInicial,
		JornadaMin:    min,
		DirExportacao: atual.DirExportacao,
		LogoFundo:     c.LogoFundo,
		Rotulos:       map[string]string{},
	}
	for _, r := range c.Rotulos {
		p.Rotulos[r.Chave] = r.Valor
	}
	if c.Logo != "" {
		logo, err := lerDataURL(c.Logo)
		if err != nil {
			return ConfigPadrao{}, err
		}
		p.Logo = &logo
	}
	p, err = domain.PrepararPadrao(p)
	if err != nil {
		return ConfigPadrao{}, err
	}
	nomes, err := domain.PrepararProjetosSistemas(c.ProjetosSistemas)
	if err != nil {
		return ConfigPadrao{}, err
	}
	if err := st.SalvarPadraoEProjetos(ctx, p, nomes); err != nil {
		return ConfigPadrao{}, err
	}
	return s.Padrao(ctx)
}

// SalvarProjetosSistemas grava só a lista (editor aberto pela tela de edição do dia).
func (s *PadraoService) SalvarProjetosSistemas(ctx context.Context, nomes []string) ([]string, error) {
	st, err := s.banco.store()
	if err != nil {
		return nil, err
	}
	lista, err := domain.PrepararProjetosSistemas(nomes)
	if err != nil {
		return nil, err
	}
	if err := st.SalvarProjetosSistemas(ctx, lista); err != nil {
		return nil, err
	}
	return lista, nil
}

func dataURL(l domain.Logo) string {
	return "data:" + l.Mime + ";base64," + base64.StdEncoding.EncodeToString(l.Conteudo)
}

// lerDataURL aceita "data:<mime>;base64,<dados>"; o MIME real vem da assinatura do arquivo.
func lerDataURL(texto string) (domain.Logo, error) {
	cabecalho, dados, ok := strings.Cut(texto, ",")
	if !ok || !strings.HasPrefix(cabecalho, "data:") || !strings.HasSuffix(cabecalho, ";base64") {
		return domain.Logo{}, domain.ErrLogoInvalida
	}
	conteudo, err := base64.StdEncoding.DecodeString(dados)
	if err != nil {
		return domain.Logo{}, domain.ErrLogoInvalida
	}
	mime, err := domain.TipoDaLogo(conteudo)
	if err != nil {
		return domain.Logo{}, err
	}
	return domain.Logo{Conteudo: conteudo, Mime: mime}, nil
}
