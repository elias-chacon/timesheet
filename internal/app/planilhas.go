package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

// ErrPeriodoExiste é a mensagem do RF03 ao criar um período já existente.
var ErrPeriodoExiste = errors.New("Planilha do período já existe")

// ResumoPlanilha identifica uma planilha no combobox de períodos (RF05).
type ResumoPlanilha struct {
	ID     int64  `json:"id"`
	Titulo string `json:"titulo"`
	Inicio string `json:"inicio"` // AAAA-MM-DD
	Fim    string `json:"fim"`
	// Último envio (RF38, RN49): e-mail e quando, "dd/mm/aaaa hh:mm" no fuso
	// do computador; vazios = nunca enviada.
	EnviadaPara string `json:"enviadaPara"`
	EnviadaEm   string `json:"enviadaEm"`
}

// Linha é um lançamento como a tela mostra: com dia da semana, fim de semana,
// ausência e horas já calculadas no domínio (DT-05).
type Linha struct {
	ID             int64  `json:"id"`
	PlanilhaID     int64  `json:"planilhaId"`
	Data           string `json:"data"` // AAAA-MM-DD
	Dia            string `json:"dia"`
	FimDeSemana    bool   `json:"fimDeSemana"`
	SituacaoDia    string `json:"situacaoDia"`
	Ausencia       bool   `json:"ausencia"`
	Ordem          int    `json:"ordem"`
	Horas          string `json:"horas"` // HH:MM; vazio sem ticket
	Ajuste         string `json:"ajuste"`
	ProjetoSistema string `json:"projetoSistema"`
	Ticket         string `json:"ticket"`
	ElementoPEP    string `json:"elementoPep"`
	Atividade      string `json:"atividade"`
	Tarefa         string `json:"tarefa"`
}

// Cabecalho é a identidade da planilha (cópia do padrão na criação, RN05).
type Cabecalho struct {
	Titulo      string `json:"titulo"`
	Colaborador string `json:"colaborador"`
	Projeto     string `json:"projeto"`
	Perfil      string `json:"perfil"`
}

// IndicadoresPainel são os números do cabeçalho do dashboard.
type IndicadoresPainel struct {
	HorasLancadas    string `json:"horasLancadas"` // HH:MM
	HorasPrevistas   string `json:"horasPrevistas"`
	MinutosLancados  int    `json:"minutosLancados"`
	MinutosPrevistos int    `json:"minutosPrevistos"`
	DiasUteis        int    `json:"diasUteis"`
	DiasComTicket    int    `json:"diasComTicket"`
	DiasEsperados    int    `json:"diasEsperados"`
	Ausencias        int    `json:"ausencias"`
	Pendencias       int    `json:"pendencias"`
}

// DiaPainel é um bloco da faixa de dias.
type DiaPainel struct {
	Data     string `json:"data"`
	Dia      string `json:"dia"`
	Numero   int    `json:"numero"`
	Situacao string `json:"situacao"` // ticket, ausencia, fimDeSemana, pendente
	Hoje     bool   `json:"hoje"`
}

// Painel é o conteúdo do dashboard para uma planilha.
type Painel struct {
	Planilha    ResumoPlanilha    `json:"planilha"`
	Cabecalho   Cabecalho         `json:"cabecalho"`
	Logo        string            `json:"logo"`      // data URL; vazio sem logo
	LogoFundo   string            `json:"logoFundo"` // #RRGGBB da planilha (RN05); vazio sem cor
	Indicadores IndicadoresPainel `json:"indicadores"`
	Dias        []DiaPainel       `json:"dias"`
	Linhas      []Linha           `json:"linhas"`
}

// PlanilhaService cria planilhas e edita lançamentos (RF02–RF06).
type PlanilhaService struct {
	banco *Banco
	agora func() time.Time
	p     preenchedor
	carga *CargaFeriados // nil = sem busca na feriadosapi
}

// UsarCarga busca na feriadosapi, em segundo plano, os feriados do ano da
// planilha nova que faltam (RN35).
func (s *PlanilhaService) UsarCarga(c *CargaFeriados) { s.carga = c }

// NewPlanilhaService cria o serviço; agora permite fixar o relógio nos testes.
func NewPlanilhaService(banco *Banco, agora func() time.Time) *PlanilhaService {
	return &PlanilhaService{banco: banco, agora: agora, p: preenchedor{banco: banco, agora: agora}}
}

// Planilhas lista os períodos, do mais recente ao mais antigo (RF05).
func (s *PlanilhaService) Planilhas(ctx context.Context) ([]ResumoPlanilha, error) {
	st, err := s.banco.store()
	if err != nil {
		return nil, err
	}
	planilhas, err := st.Planilhas(ctx)
	if err != nil {
		return nil, err
	}
	lista := make([]ResumoPlanilha, 0, len(planilhas))
	for _, p := range planilhas {
		lista = append(lista, resumo(p))
	}
	return lista, nil
}

// NovaPlanilha cria a planilha do período seguinte ao último (ou do período de
// hoje, sem planilhas), com uma linha por dia (RF02, RN01, RN05), já com os
// feriados e férias preenchidos (RF26).
func (s *PlanilhaService) NovaPlanilha(ctx context.Context) (ResumoPlanilha, error) {
	st, err := s.banco.store()
	if err != nil {
		return ResumoPlanilha{}, err
	}
	existentes, err := st.Planilhas(ctx)
	if err != nil {
		return ResumoPlanilha{}, err
	}
	var ultimo *domain.Periodo
	if len(existentes) > 0 {
		ultimo = &domain.Periodo{Inicio: existentes[0].Inicio, Fim: existentes[0].Fim}
	}
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return ResumoPlanilha{}, err
	}
	agora := s.agora()
	p, linhas := domain.NovaPlanilha(ultimo, agora, agora, padrao)
	id, err := st.CriarPlanilha(ctx, p, linhas)
	if errors.Is(err, store.ErrDuplicado) {
		return ResumoPlanilha{}, ErrPeriodoExiste
	}
	if err != nil {
		return ResumoPlanilha{}, err
	}
	p.ID = id
	if err := s.preencher(ctx); err != nil {
		return ResumoPlanilha{}, err
	}
	return resumo(p), nil
}

// preencher aplica feriados e férias depois de criar planilha (RF26).
func (s *PlanilhaService) preencher(ctx context.Context) error {
	st, err := s.banco.global()
	if err != nil {
		return err
	}
	if _, err := s.p.aplicar(ctx, st); err != nil {
		return fmt.Errorf("planilha criada, mas o preenchimento de feriados e férias falhou: %w", err)
	}
	if s.carga != nil {
		s.carga.EmSegundoPlano()
	}
	return nil
}

// DiaDeHoje diz o que o clique no lembrete abre (RN14).
type DiaDeHoje struct {
	Planilha ResumoPlanilha `json:"planilha"`
	LinhaID  int64          `json:"linhaId"`
	Criada   bool           `json:"criada"` // planilha do período criada agora
	Aviso    string         `json:"aviso"`  // dia já com ticket
}

// AbrirHoje prepara a tela de edição de hoje para o clique no toast ou
// "Inserir task" (RN14): cria a planilha do período de hoje se faltar e escolhe
// a linha do dia (a primeira, ou a última com aviso se o dia já tem ticket).
func (s *PlanilhaService) AbrirHoje(ctx context.Context) (DiaDeHoje, error) {
	st, err := s.banco.store()
	if err != nil {
		return DiaDeHoje{}, err
	}
	agora := s.agora()
	hoje := domain.Dia(agora)
	existentes, err := st.Planilhas(ctx)
	if err != nil {
		return DiaDeHoje{}, err
	}
	var r DiaDeHoje
	contem := func(p domain.Planilha) bool { return !hoje.Before(p.Inicio) && !hoje.After(p.Fim) }
	if i := slices.IndexFunc(existentes, contem); i >= 0 {
		r.Planilha = resumo(existentes[i])
	} else {
		padrao, err := st.Padrao(ctx)
		if err != nil {
			return DiaDeHoje{}, err
		}
		periodos := make([]domain.Periodo, len(existentes))
		for i, e := range existentes {
			periodos[i] = domain.Periodo{Inicio: e.Inicio, Fim: e.Fim}
		}
		// Período de hoje, mesmo com lacunas antes, sem sobrepor outra planilha (RN28).
		p, linhas := domain.NovaPlanilhaNoPeriodo(domain.PeriodoDeHoje(hoje, padrao.DiaInicio, periodos), agora, padrao)
		if p.ID, err = st.CriarPlanilha(ctx, p, linhas); err != nil {
			return DiaDeHoje{}, err
		}
		r.Planilha, r.Criada = resumo(p), true
		if err := s.preencher(ctx); err != nil {
			return DiaDeHoje{}, err
		}
	}
	lancamentos, err := st.Lancamentos(ctx, r.Planilha.ID)
	if err != nil {
		return DiaDeHoje{}, err
	}
	doDia := slices.DeleteFunc(lancamentos, func(l domain.Lancamento) bool { return !l.Data.Equal(hoje) })
	linha, comTicket, ok := domain.LinhaDoLembrete(doDia)
	if !ok {
		return DiaDeHoje{}, fmt.Errorf("planilha %s sem linha para %s", r.Planilha.Titulo, hoje.Format("02/01/2006"))
	}
	r.LinhaID = linha.ID
	if comTicket > 0 {
		r.Aviso = fmt.Sprintf("Dia já tem %d lançamento(s). Use Dividir dia para incluir outra task", comTicket)
	}
	return r, nil
}

// Painel devolve tudo que o dashboard mostra da planilha: cabeçalho, logo,
// indicadores, faixa de dias e linhas com horas calculadas (RF04, RN02, DT-05).
func (s *PlanilhaService) Painel(ctx context.Context, planilhaID int64) (Painel, error) {
	st, err := s.banco.store()
	if err != nil {
		return Painel{}, err
	}
	return s.painel(ctx, st, planilhaID)
}

func (s *PlanilhaService) painel(ctx context.Context, st *store.Store, planilhaID int64) (Painel, error) {
	p, err := st.Planilha(ctx, planilhaID)
	if err != nil {
		return Painel{}, err
	}
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return Painel{}, err
	}
	lancamentos, err := st.Lancamentos(ctx, planilhaID)
	if err != nil {
		return Painel{}, err
	}
	periodo := domain.Periodo{Inicio: p.Inicio, Fim: p.Fim}
	ind, err := domain.CalcularIndicadores(periodo, lancamentos, jornada(padrao), s.agora())
	if err != nil {
		return Painel{}, err
	}
	painel := Painel{
		Planilha: resumo(p),
		Cabecalho: Cabecalho{Titulo: p.Cabecalho.Titulo, Colaborador: p.Cabecalho.Colaborador,
			Projeto: p.Cabecalho.Projeto, Perfil: p.Cabecalho.Perfil},
		LogoFundo:   p.LogoFundo,
		Indicadores: paraIndicadores(ind),
		Linhas:      make([]Linha, 0, len(lancamentos)),
	}
	if p.LogoID != 0 {
		logo, err := st.Logo(ctx, p.LogoID)
		if err != nil {
			return Painel{}, err
		}
		painel.Logo = dataURL(logo)
	}
	situacao := map[string]domain.SituacaoDia{}
	for _, d := range ind.Dias {
		data := d.Data.Format(domain.FormatoData)
		situacao[data] = d.Situacao
		painel.Dias = append(painel.Dias, DiaPainel{Data: data, Dia: domain.DiaDaSemana(d.Data),
			Numero: d.Data.Day(), Situacao: string(d.Situacao), Hoje: d.Hoje})
	}
	for _, l := range lancamentos {
		linha := paraLinha(l)
		linha.SituacaoDia = string(situacao[linha.Data])
		if m, ok := ind.MinutosPorLinhaID[l.ID]; ok {
			linha.Horas = domain.FormatarHoras(m)
		}
		painel.Linhas = append(painel.Linhas, linha)
	}
	return painel, nil
}

// SalvarLinha valida e grava a linha (RN02–RN04) e devolve o painel atualizado.
func (s *PlanilhaService) SalvarLinha(ctx context.Context, linha Linha) (Painel, error) {
	st, err := s.banco.store()
	if err != nil {
		return Painel{}, err
	}
	atual, err := st.Lancamento(ctx, linha.ID)
	if err != nil {
		return Painel{}, err
	}
	p, err := st.Planilha(ctx, atual.PlanilhaID)
	if err != nil {
		return Painel{}, err
	}
	data, err := time.Parse(domain.FormatoData, linha.Data)
	if err != nil {
		return Painel{}, fmt.Errorf("data inválida %q", linha.Data)
	}
	outras, err := s.outrasDoDia(ctx, st, atual, data)
	if err != nil {
		return Painel{}, err
	}
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return Painel{}, err
	}
	novo := domain.Lancamento{
		ID: atual.ID, PlanilhaID: atual.PlanilhaID, Data: data, Ordem: atual.Ordem,
		Ajuste: linha.Ajuste, ProjetoSistema: linha.ProjetoSistema, Ticket: linha.Ticket,
		ElementoPEP: linha.ElementoPEP, Atividade: linha.Atividade, Tarefa: linha.Tarefa,
	}
	if !data.Equal(atual.Data) {
		novo.Ordem = proximaOrdem(outras)
	}
	pronto, err := domain.PrepararLancamento(novo, domain.Periodo{Inicio: p.Inicio, Fim: p.Fim}, len(outras), jornada(padrao))
	if err != nil {
		return Painel{}, err
	}
	if _, err := st.SalvarLancamento(ctx, pronto); err != nil {
		return Painel{}, err
	}
	return s.painel(ctx, st, atual.PlanilhaID)
}

// DividirDia cria uma nova linha vazia na mesma data (RF06).
func (s *PlanilhaService) DividirDia(ctx context.Context, linhaID int64) (Painel, error) {
	st, err := s.banco.store()
	if err != nil {
		return Painel{}, err
	}
	atual, err := st.Lancamento(ctx, linhaID)
	if err != nil {
		return Painel{}, err
	}
	doDia, err := s.outrasDoDia(ctx, st, domain.Lancamento{PlanilhaID: atual.PlanilhaID}, atual.Data)
	if err != nil {
		return Painel{}, err
	}
	nova := domain.Lancamento{PlanilhaID: atual.PlanilhaID, Data: atual.Data, Ordem: proximaOrdem(doDia)}
	if _, err := st.SalvarLancamento(ctx, nova); err != nil {
		return Painel{}, err
	}
	return s.painel(ctx, st, atual.PlanilhaID)
}

// ExcluirLinha remove a linha; a única linha de um dia não pode sair (o dia sumiria).
func (s *PlanilhaService) ExcluirLinha(ctx context.Context, linhaID int64) (Painel, error) {
	st, err := s.banco.store()
	if err != nil {
		return Painel{}, err
	}
	atual, err := st.Lancamento(ctx, linhaID)
	if err != nil {
		return Painel{}, err
	}
	outras, err := s.outrasDoDia(ctx, st, atual, atual.Data)
	if err != nil {
		return Painel{}, err
	}
	if len(outras) == 0 {
		// Única linha do dia: o dia não pode sumir da planilha (RN25); excluir
		// limpa os campos e salva, e o dia volta a ficar sem lançamento.
		limpa := domain.Lancamento{ID: atual.ID, PlanilhaID: atual.PlanilhaID, Data: atual.Data, Ordem: atual.Ordem}
		if _, err := st.SalvarLancamento(ctx, limpa); err != nil {
			return Painel{}, err
		}
		return s.painel(ctx, st, atual.PlanilhaID)
	}
	if err := st.ExcluirLancamento(ctx, linhaID); err != nil {
		return Painel{}, err
	}
	return s.painel(ctx, st, atual.PlanilhaID)
}

// PreviaHoras é o quadro "Horas calculadas" da tela detalhada.
type PreviaHoras struct {
	Horas      string `json:"horas"`      // HH:MM; vazio sem ticket ou com erro
	Motivo     string `json:"motivo"`     // ex.: "8h ÷ 2 linhas no dia + 1h"
	ErroAjuste string `json:"erroAjuste"` // RN03: mostrado no campo Ajuste; bloqueia Salvar
}

// PreviaHoras calcula as horas da linha ainda não salva, com as outras linhas
// do dia gravadas (RN02, RN03). Ajuste inválido volta em ErroAjuste, não como erro.
func (s *PlanilhaService) PreviaHoras(ctx context.Context, linha Linha) (PreviaHoras, error) {
	st, err := s.banco.store()
	if err != nil {
		return PreviaHoras{}, err
	}
	atual, err := st.Lancamento(ctx, linha.ID)
	if err != nil {
		return PreviaHoras{}, err
	}
	outras, err := s.outrasDoDia(ctx, st, atual, atual.Data)
	if err != nil {
		return PreviaHoras{}, err
	}
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return PreviaHoras{}, err
	}
	l := domain.Lancamento{Ticket: linha.Ticket, Ajuste: linha.Ajuste}
	e, err := domain.ExplicarHoras(l, len(outras)+1, jornada(padrao))
	if errors.Is(err, domain.ErrAjusteInvalido) || errors.Is(err, domain.ErrHorasNegativas) {
		return PreviaHoras{ErroAjuste: err.Error()}, nil
	}
	if err != nil {
		return PreviaHoras{}, err
	}
	previa := PreviaHoras{Motivo: e.Motivo}
	if e.ComHoras {
		previa.Horas = domain.FormatarHoras(e.Minutos)
	}
	return previa, nil
}

// Ausencias lista as ausências reconhecidas na grafia canônica (RN04).
func (s *PlanilhaService) Ausencias() []string {
	return slices.Clone(domain.Ausencias)
}

// ProjetosSistemas lista as opções do campo Projeto/Sistema.
func (s *PlanilhaService) ProjetosSistemas(ctx context.Context) ([]string, error) {
	st, err := s.banco.store()
	if err != nil {
		return nil, err
	}
	return st.ProjetosSistemas(ctx)
}

// outrasDoDia lista as linhas da data na planilha, sem a própria linha.
func (s *PlanilhaService) outrasDoDia(ctx context.Context, st *store.Store, propria domain.Lancamento, data time.Time) ([]domain.Lancamento, error) {
	todas, err := st.Lancamentos(ctx, propria.PlanilhaID)
	if err != nil {
		return nil, err
	}
	var outras []domain.Lancamento
	for _, l := range todas {
		if l.Data.Equal(data) && l.ID != propria.ID {
			outras = append(outras, l)
		}
	}
	return outras, nil
}

func proximaOrdem(linhas []domain.Lancamento) int {
	maior := 0
	for _, l := range linhas {
		maior = max(maior, l.Ordem)
	}
	return maior + 1
}

func jornada(p domain.Padrao) int {
	if p.JornadaMin > 0 {
		return p.JornadaMin
	}
	return domain.JornadaPadraoMin
}

func paraIndicadores(i domain.Indicadores) IndicadoresPainel {
	return IndicadoresPainel{
		HorasLancadas: domain.FormatarHoras(i.MinutosLancados), HorasPrevistas: domain.FormatarHoras(i.MinutosPrevistos),
		MinutosLancados: i.MinutosLancados, MinutosPrevistos: i.MinutosPrevistos, DiasUteis: i.DiasUteis,
		DiasComTicket: i.DiasComTicket, DiasEsperados: i.DiasEsperados, Ausencias: i.Ausencias, Pendencias: i.Pendencias,
	}
}

func resumo(p domain.Planilha) ResumoPlanilha {
	r := ResumoPlanilha{ID: p.ID, Titulo: p.Titulo, Inicio: p.Inicio.Format(domain.FormatoData), Fim: p.Fim.Format(domain.FormatoData)}
	if !p.EnviadaEm.IsZero() {
		r.EnviadaPara, r.EnviadaEm = p.EnviadaPara, p.EnviadaEm.Local().Format("02/01/2006 15:04")
	}
	return r
}

func paraLinha(l domain.Lancamento) Linha {
	return Linha{
		ID: l.ID, PlanilhaID: l.PlanilhaID, Data: l.Data.Format(domain.FormatoData), Dia: domain.DiaDaSemana(l.Data),
		FimDeSemana: domain.FimDeSemana(l.Data), Ausencia: domain.EhAusencia(l.Atividade), Ordem: l.Ordem,
		Ajuste: l.Ajuste, ProjetoSistema: l.ProjetoSistema, Ticket: l.Ticket, ElementoPEP: l.ElementoPEP,
		Atividade: l.Atividade, Tarefa: l.Tarefa,
	}
}
