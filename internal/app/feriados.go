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

// ErrAnoPassado indica feriado ou férias antes do ano corrente: feriados são
// só para o presente e o futuro (RN42).
var ErrAnoPassado = errors.New("feriados e férias valem do ano corrente em diante")

// ResultadoFeriados é o aviso do preenchimento (RF26): "N dias preenchidos;
// M dias com lançamento não alterados (datas)".
type ResultadoFeriados struct {
	Preenchidos  int      `json:"preenchidos"`
	Limpos       int      `json:"limpos"`
	NaoAlterados []string `json:"naoAlterados"` // dd/mm/aaaa, sem repetir
}

func resultadoTela(r domain.ResultadoPreenchimento) ResultadoFeriados {
	t := ResultadoFeriados{Preenchidos: r.Preenchidos, Limpos: r.Limpos, NaoAlterados: []string{}}
	slices.SortFunc(r.NaoAlterados, func(a, b time.Time) int { return a.Compare(b) })
	for _, d := range r.NaoAlterados {
		if texto := d.Format(formatoDataTela); !slices.Contains(t.NaoAlterados, texto) {
			t.NaoAlterados = append(t.NaoAlterados, texto)
		}
	}
	return t
}

const formatoDataTela = "02/01/2006"

// FeriadoTela é uma linha da seção Nacionais da aba Feriados (RF23).
type FeriadoTela struct {
	ID          int64  `json:"id"`
	Data        string `json:"data"` // aaaa-mm-dd; nos que repetem, a data no ano mostrado
	Motivo      string `json:"motivo"`
	Repete      bool   `json:"repete"`
	Origem      string `json:"origem"` // manual, calculado, referencia
	Facultativo bool   `json:"facultativo"`
}

// FeriasTela é uma linha da seção Férias (RF25).
type FeriasTela struct {
	ID         int64  `json:"id"`
	Inicio     string `json:"inicio"` // aaaa-mm-dd
	Fim        string `json:"fim"`
	Observacao string `json:"observacao"`
	DiasUteis  int    `json:"diasUteis"`
}

// AbaFeriados é o conteúdo da aba Feriados de um ano (RF22, RF23, RF25, RF31).
type AbaFeriados struct {
	Ano            int                 `json:"ano"`
	AnoAtual       int                 `json:"anoAtual"` // anos antes dele não são mostrados (RN42)
	Estados        []EstadoTela        `json:"estados"`
	Localizacao    MunicipioTela       `json:"localizacao"` // do colaborador; IBGE 0 = não informada
	Cliente        FeriadosClienteTela `json:"cliente"`     // o selecionado
	VariosClientes bool                `json:"variosClientes"`
	Nacionais      []FeriadoTela       `json:"nacionais"`
	Locais         []FeriadoLocalTela  `json:"locais"` // do cliente selecionado
	Ferias         []FeriasTela        `json:"ferias"`
	Pendentes      []string            `json:"pendentes"` // escopos do cliente sem carga no ano ("Curitiba/PR"), RN35
}

// FeriadoService é a aba Feriados de Configurações (RF23, RF25, RF26).
type FeriadoService struct {
	banco *Banco
	agora func() time.Time
	p     preenchedor
}

// NewFeriadoService cria o serviço; agora define o ano corrente e os períodos em aberto.
func NewFeriadoService(banco *Banco, agora func() time.Time) *FeriadoService {
	return &FeriadoService{banco: banco, agora: agora, p: preenchedor{banco: banco, agora: agora}}
}

// AbaFeriados lista os nacionais do ano (do corrente em diante, RN42) e as
// férias que terminam no ano corrente ou depois; calcula o ano se faltar.
func (s *FeriadoService) AbaFeriados(ctx context.Context, ano int) (AbaFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return AbaFeriados{}, err
	}
	atual := s.agora().Year()
	ano = max(ano, atual)
	if _, err := st.GarantirNacionais(ctx, ano, domain.FeriadosNacionais(ano), s.agora()); err != nil {
		return AbaFeriados{}, err
	}
	nacionais, err := st.FeriadosNacionais(ctx)
	if err != nil {
		return AbaFeriados{}, err
	}
	aba := AbaFeriados{Ano: ano, AnoAtual: atual, Estados: []EstadoTela{}, Nacionais: []FeriadoTela{},
		Locais: []FeriadoLocalTela{}, Ferias: []FeriasTela{}, Pendentes: []string{}}
	for _, f := range nacionais {
		if data, ok := noAno(f, ano); ok {
			aba.Nacionais = append(aba.Nacionais, FeriadoTela{
				ID: f.ID, Data: data.Format(domain.FormatoData), Motivo: f.Motivo, Repete: f.Repete,
				Origem: string(f.Origem), Facultativo: f.Facultativo,
			})
		}
	}
	slices.SortStableFunc(aba.Nacionais, func(a, b FeriadoTela) int { return compararTexto(a.Data, b.Data) })
	if err := s.completarAba(ctx, st, &aba); err != nil {
		return AbaFeriados{}, err
	}
	ferias, err := st.Ferias(ctx)
	if err != nil {
		return AbaFeriados{}, err
	}
	for _, f := range ferias {
		if f.Fim.Year() >= atual {
			aba.Ferias = append(aba.Ferias, feriasTela(f))
		}
	}
	return aba, nil
}

// noAno devolve a data do feriado no ano mostrado (o que repete, no mesmo dia
// e mês) e se ele vale naquele ano; excluídos não valem.
func noAno(f domain.Feriado, ano int) (time.Time, bool) {
	if f.Excluido {
		return time.Time{}, false
	}
	data := f.Data
	if f.Repete {
		data = time.Date(ano, data.Month(), data.Day(), 0, 0, 0, 0, time.UTC)
	}
	return data, f.CaiEm(data) && data.Year() == ano
}

func compararTexto(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func feriasTela(f domain.Ferias) FeriasTela {
	return FeriasTela{ID: f.ID, Inicio: f.Inicio.Format(domain.FormatoData), Fim: f.Fim.Format(domain.FormatoData),
		Observacao: f.Observacao, DiasUteis: domain.DiasUteis(f.Inicio, f.Fim)}
}

// SalvarFeriado inclui (ID 0) ou edita um feriado nacional (RF23, RN32) e
// reaplica o preenchimento (RN33). Calculado editado vira manual; num que
// repete, editar só o ano mostrado mantém o ano de início.
func (s *FeriadoService) SalvarFeriado(ctx context.Context, t FeriadoTela) (ResultadoFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return ResultadoFeriados{}, err
	}
	data, err := lerDataTela(t.Data)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if data.Year() < s.agora().Year() {
		return ResultadoFeriados{}, ErrAnoPassado
	}
	f := domain.Feriado{
		ID: t.ID, Data: data, Motivo: t.Motivo, Abrangencia: domain.AbrangenciaNacional, Repete: t.Repete,
		Origem: domain.OrigemManual,
	}
	if t.ID != 0 {
		atual, err := st.Feriado(ctx, t.ID)
		if err != nil {
			return ResultadoFeriados{}, err
		}
		if atual.Abrangencia != domain.AbrangenciaNacional || atual.Excluido {
			return ResultadoFeriados{}, store.ErrNaoEncontrado
		}
		f.Facultativo = atual.Facultativo
		if atual.Repete && f.Repete && atual.Data.Month() == data.Month() && atual.Data.Day() == data.Day() {
			f.Data = atual.Data
		}
	}
	existentes, err := st.FeriadosNacionais(ctx)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if f, err = domain.PrepararFeriado(f, existentes); err != nil {
		return ResultadoFeriados{}, err
	}
	if _, err := st.SalvarFeriado(ctx, f); err != nil {
		return ResultadoFeriados{}, err
	}
	return s.p.aplicar(ctx, st)
}

// ExcluirFeriado tira o feriado (o calculado não volta naquele ano, RN32) e
// limpa as linhas automáticas dele na mesma transação (RN33).
func (s *FeriadoService) ExcluirFeriado(ctx context.Context, id int64) (ResultadoFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if f, err := st.Feriado(ctx, id); err != nil || f.Abrangencia != domain.AbrangenciaNacional || f.Excluido {
		if err == nil {
			err = store.ErrNaoEncontrado
		}
		return ResultadoFeriados{}, err
	}
	mudancas, r, err := s.p.calcular(ctx, st, func(v vigencia) vigencia { return v.semFeriado(id) })
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if err := st.ExcluirFeriado(ctx, id, mudancas); err != nil {
		return ResultadoFeriados{}, err
	}
	return resultadoTela(r), nil
}

// SalvarFerias inclui (ID 0) ou edita férias (RF25) e reaplica o preenchimento (RN33).
func (s *FeriadoService) SalvarFerias(ctx context.Context, t FeriasTela) (ResultadoFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return ResultadoFeriados{}, err
	}
	inicio, err := lerDataTela(t.Inicio)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	fim, err := lerDataTela(t.Fim)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if fim.Year() < s.agora().Year() {
		return ResultadoFeriados{}, ErrAnoPassado
	}
	existentes, err := st.Ferias(ctx)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	f, err := domain.PrepararFerias(domain.Ferias{ID: t.ID, Inicio: inicio, Fim: fim, Observacao: t.Observacao}, existentes)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if _, err := st.SalvarFerias(ctx, f); err != nil {
		return ResultadoFeriados{}, err
	}
	return s.p.aplicar(ctx, st)
}

// ExcluirFerias apaga as férias e limpa as linhas automáticas delas (RN33).
func (s *FeriadoService) ExcluirFerias(ctx context.Context, id int64) (ResultadoFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return ResultadoFeriados{}, err
	}
	mudancas, r, err := s.p.calcular(ctx, st, func(v vigencia) vigencia { return v.semFerias(id) })
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if err := st.ExcluirFerias(ctx, id, mudancas); err != nil {
		return ResultadoFeriados{}, err
	}
	return resultadoTela(r), nil
}

// AplicarFeriados é o botão "Aplicar feriados e férias" (RF26): reaplica o
// preenchimento nas planilhas em aberto de todos os clientes.
func (s *FeriadoService) AplicarFeriados(ctx context.Context) (ResultadoFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return ResultadoFeriados{}, err
	}
	return s.p.aplicar(ctx, st)
}

func lerDataTela(texto string) (time.Time, error) {
	d, err := time.Parse(domain.FormatoData, texto)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: data %q", domain.ErrCampoObrigatorio, texto)
	}
	return d, nil
}
