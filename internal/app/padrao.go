package app

import (
	"context"
	"encoding/base64"
	"strings"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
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
	Jornada          string         `json:"jornada"`       // HH:MM
	Logo             string         `json:"logo"`          // data URL; vazio = sem logo
	LogoFundo        string         `json:"logoFundo"`     // #RRGGBB; vazio = sem cor
	DiaInicio        int            `json:"diaInicio"`     // dia de início do período, 1–28 (RN28)
	ModeloArquivo    string         `json:"modeloArquivo"` // nome do xlsx exportado (RN30); vazio = RN08
	Rotulos          []RotuloPadrao `json:"rotulos"`
	ProjetosSistemas []string       `json:"projetosSistemas"`
	// PlanilhasAtualizadas diz, só na resposta de SalvarPadrao, quantas planilhas
	// em aberto receberam o novo cabeçalho (RN05).
	PlanilhasAtualizadas int `json:"planilhasAtualizadas"`
}

// PadraoService lê e grava o padrão da planilha e a lista de Projetos/Sistemas (RF11).
type PadraoService struct {
	banco *Banco
	agora func() time.Time
}

// NewPadraoService cria o serviço; agora define quais planilhas estão em aberto.
func NewPadraoService(banco *Banco, agora func() time.Time) *PadraoService {
	return &PadraoService{banco: banco, agora: agora}
}

// Padrao devolve o padrão do cliente com todos os rótulos e a lista de Projetos/Sistemas.
func (s *PadraoService) Padrao(ctx context.Context) (ConfigPadrao, error) {
	st, err := s.banco.store()
	if err != nil {
		return ConfigPadrao{}, err
	}
	return padraoDe(ctx, st)
}

func padraoDe(ctx context.Context, st *store.Store) (ConfigPadrao, error) {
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
		DiaInicio:        p.DiaInicio,
		ModeloArquivo:    p.ModeloArquivo,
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
// planilhas e para as em aberto (período ainda não encerrado, RN05); as
// encerradas mantêm o cabeçalho. A jornada vale para todos os cálculos.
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
		DiaInicio:     c.DiaInicio,
		ModeloArquivo: c.ModeloArquivo,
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
	n, err := st.SalvarPadraoEProjetos(ctx, p, nomes, domain.Dia(s.agora()))
	if err != nil {
		return ConfigPadrao{}, err
	}
	salvo, err := padraoDe(ctx, st)
	salvo.PlanilhasAtualizadas = int(n)
	return salvo, err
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
