package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

// FeriadoLocalTela é uma linha da seção "Estaduais e municipais · <cliente>" (RF23).
type FeriadoLocalTela struct {
	ID          int64    `json:"id"`
	Data        string   `json:"data"` // aaaa-mm-dd; nos que repetem, a data no ano mostrado
	Motivo      string   `json:"motivo"`
	Repete      bool     `json:"repete"`
	Abrangencia string   `json:"abrangencia"` // estadual ou municipal
	Origem      string   `json:"origem"`
	Facultativo bool     `json:"facultativo"`
	Local       string   `json:"local"`    // "PR" ou "Curitiba/PR"
	Clientes    []string `json:"clientes"` // outros clientes que também o têm (exclusão: "continua em")
}

// FeriadosClienteTela é a configuração de feriados do cliente selecionado (RF31).
type FeriadosClienteTela struct {
	Nome                string        `json:"nome"`
	Fonte               string        `json:"fonte"`     // colaborador ou cliente
	Municipio           MunicipioTela `json:"municipio"` // do cliente (fonte cliente)
	IncluirFacultativos bool          `json:"incluirFacultativos"`
	Efetiva             MunicipioTela `json:"efetiva"` // IBGE 0 = sem localização (RN31)
}

// OpcaoReplicacao é um checkbox da modal "Deseja replicar em:" (RF32).
type OpcaoReplicacao struct {
	ClienteID int64  `json:"clienteId"`
	Nome      string `json:"nome"`
	Marcado   bool   `json:"marcado"`  // na edição: já tem o feriado
	Nota      string `json:"nota"`     // "(feriados de <cidade>)" quando a localização efetiva é outra
	Bloqueio  string `json:"bloqueio"` // "já tem '<motivo>' nesta data": desabilitado
}

// completarAba acrescenta à aba a localização, a configuração do cliente
// selecionado e os locais dele no ano (RF22, RF23, RF31).
func (s *FeriadoService) completarAba(ctx context.Context, st *store.Store, aba *AbaFeriados) error {
	estados, err := st.Estados(ctx)
	if err != nil {
		return err
	}
	for _, e := range estados {
		aba.Estados = append(aba.Estados, EstadoTela{UF: e.UF, Nome: e.Nome})
	}
	colab, err := st.LocalizacaoColaborador(ctx)
	if err != nil {
		return err
	}
	aba.Localizacao = municipioTela(colab)
	sel := s.banco.clienteSelecionado()
	clientes, err := st.Clientes(ctx)
	if err != nil {
		return err
	}
	aba.VariosClientes = len(clientes) > 1
	cfg, err := st.FeriadosDoCliente(ctx, sel)
	if err != nil {
		return err
	}
	aba.Cliente = FeriadosClienteTela{
		Nome: nomeDoCliente(clientes, sel), Fonte: string(cfg.Fonte), Municipio: municipioTela(cfg.Municipio),
		IncluirFacultativos: cfg.IncluirFacultativos, Efetiva: municipioTela(cfg.Efetiva(colab)),
	}
	locais, err := st.FeriadosLocaisDoCliente(ctx, sel)
	if err != nil {
		return err
	}
	assoc, err := st.AssociacoesLocais(ctx)
	if err != nil {
		return err
	}
	nomes := novosNomes(st)
	for _, f := range locais {
		data, ok := noAno(f, aba.Ano)
		if !ok {
			continue
		}
		outros := []string{}
		for _, c := range clientes {
			if c.ID != sel && slices.Contains(assoc[c.ID], f.ID) {
				outros = append(outros, c.Nome)
			}
		}
		aba.Locais = append(aba.Locais, FeriadoLocalTela{
			ID: f.ID, Data: data.Format(domain.FormatoData), Motivo: f.Motivo, Repete: f.Repete,
			Abrangencia: string(f.Abrangencia), Origem: string(f.Origem), Facultativo: f.Facultativo,
			Local: nomes.de(ctx, f), Clientes: outros,
		})
	}
	slices.SortStableFunc(aba.Locais, func(a, b FeriadoLocalTela) int { return compararTexto(a.Data, b.Data) })
	carregados, err := st.EscoposCarregados(ctx, aba.Ano)
	if err != nil {
		return err
	}
	nomesEscopo := novosNomesDeEscopo(st)
	for _, e := range domain.EscoposDe(cfg.Efetiva(colab)) {
		if !carregados[e] {
			aba.Pendentes = append(aba.Pendentes, nomesEscopo.de(ctx, e))
		}
	}
	return nil
}

func nomeDoCliente(clientes []domain.Cliente, id int64) string {
	for _, c := range clientes {
		if c.ID == id {
			return c.Nome
		}
	}
	return ""
}

// localEfetiva devolve a localização efetiva do cliente (RN41).
func localEfetiva(ctx context.Context, st *store.Store, cliente int64, colab domain.Municipio) (domain.FeriadosDoCliente, domain.Municipio, error) {
	cfg, err := st.FeriadosDoCliente(ctx, cliente)
	if err != nil {
		return domain.FeriadosDoCliente{}, domain.Municipio{}, err
	}
	return cfg, cfg.Efetiva(colab), nil
}

// prepararLocal monta o feriado local do cliente selecionado a partir da
// tela (RN32, RN41): na inclusão, da localização efetiva; na edição, mantém
// a localização (troca de estadual/municipal usa a efetiva) e vira manual.
func (s *FeriadoService) prepararLocal(ctx context.Context, st *store.Store, t FeriadoLocalTela) (domain.Feriado, domain.Feriado, error) {
	data, err := lerDataTela(t.Data)
	if err != nil {
		return domain.Feriado{}, domain.Feriado{}, err
	}
	if data.Year() < s.agora().Year() {
		return domain.Feriado{}, domain.Feriado{}, ErrAnoPassado
	}
	abr := domain.AbrangenciaFeriado(t.Abrangencia)
	if abr != domain.AbrangenciaEstadual && abr != domain.AbrangenciaMunicipal {
		return domain.Feriado{}, domain.Feriado{}, fmt.Errorf("%w: escolha estadual ou municipal", domain.ErrFeriadoInvalido)
	}
	colab, err := st.LocalizacaoColaborador(ctx)
	if err != nil {
		return domain.Feriado{}, domain.Feriado{}, err
	}
	_, efetiva, err := localEfetiva(ctx, st, s.banco.clienteSelecionado(), colab)
	if err != nil {
		return domain.Feriado{}, domain.Feriado{}, err
	}
	f := domain.Feriado{ID: t.ID, Data: data, Motivo: t.Motivo, Abrangencia: abr, Repete: t.Repete, Origem: domain.OrigemManual}
	var atual domain.Feriado
	if t.ID == 0 {
		if efetiva.IBGE == 0 {
			return domain.Feriado{}, domain.Feriado{}, ErrSemLocalizacao
		}
		f = f.NaLocalizacao(efetiva)
	} else {
		if atual, err = s.localAtivo(ctx, st, t.ID); err != nil {
			return domain.Feriado{}, domain.Feriado{}, err
		}
		f.Facultativo = atual.Facultativo
		f.UF, f.IBGE = atual.UF, atual.IBGE
		if abr != atual.Abrangencia {
			if efetiva.IBGE == 0 {
				return domain.Feriado{}, domain.Feriado{}, ErrSemLocalizacao
			}
			f = f.NaLocalizacao(efetiva)
		}
		if atual.Repete && f.Repete && atual.Data.Month() == data.Month() && atual.Data.Day() == data.Day() {
			f.Data = atual.Data
		}
	}
	return f, atual, nil
}

// localAtivo busca o feriado local associado e não excluído no cliente selecionado.
func (s *FeriadoService) localAtivo(ctx context.Context, st *store.Store, id int64) (domain.Feriado, error) {
	locais, err := st.FeriadosLocaisDoCliente(ctx, s.banco.clienteSelecionado())
	if err != nil {
		return domain.Feriado{}, err
	}
	i := slices.IndexFunc(locais, func(f domain.Feriado) bool { return f.ID == id })
	if i < 0 {
		return domain.Feriado{}, store.ErrNaoEncontrado
	}
	return locais[i], nil
}

// OpcoesReplicacao lista os outros clientes para a modal "Deseja replicar
// em:" do feriado da tela (RF32).
func (s *FeriadoService) OpcoesReplicacao(ctx context.Context, t FeriadoLocalTela) ([]OpcaoReplicacao, error) {
	st, err := s.banco.global()
	if err != nil {
		return nil, err
	}
	f, _, err := s.prepararLocal(ctx, st, t)
	if err != nil {
		return nil, err
	}
	clientes, err := st.Clientes(ctx)
	if err != nil {
		return nil, err
	}
	colab, err := st.LocalizacaoColaborador(ctx)
	if err != nil {
		return nil, err
	}
	_, minha, err := localEfetiva(ctx, st, s.banco.clienteSelecionado(), colab)
	if err != nil {
		return nil, err
	}
	opcoes := []OpcaoReplicacao{}
	for _, c := range clientes {
		if c.ID == s.banco.clienteSelecionado() {
			continue
		}
		o := OpcaoReplicacao{ClienteID: c.ID, Nome: c.Nome}
		_, efetiva, err := localEfetiva(ctx, st, c.ID, colab)
		if err != nil {
			return nil, err
		}
		if efetiva.IBGE != minha.IBGE {
			lugar := efetiva.Rotulo()
			if lugar == "" {
				lugar = "nenhuma localização"
			}
			o.Nota = "(feriados de " + lugar + ")"
		}
		locais, err := st.FeriadosLocaisDoCliente(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		o.Marcado = f.ID != 0 && slices.ContainsFunc(locais, func(l domain.Feriado) bool { return l.ID == f.ID })
		if outro, ok := domain.ConflitoNoCliente(f, locais); ok {
			o.Bloqueio = fmt.Sprintf("já tem '%s' nesta data", outro.Motivo)
		}
		opcoes = append(opcoes, o)
	}
	return opcoes, nil
}

// SalvarFeriadoLocal inclui (ID 0) ou edita o feriado estadual ou municipal
// no cliente selecionado e deixa associado aos clientes de replicar (RF32):
// na edição, os outros clientes fora da lista perdem o feriado. Reaplica o
// preenchimento (RN33). Na inclusão, um feriado igual (mesma data e motivo)
// já existente na mesma localização é associado em vez de duplicado.
func (s *FeriadoService) SalvarFeriadoLocal(ctx context.Context, t FeriadoLocalTela, replicar []int64) (ResultadoFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return ResultadoFeriados{}, err
	}
	f, _, err := s.prepararLocal(ctx, st, t)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	todos, err := st.FeriadosLocais(ctx)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	pronto, err := domain.PrepararFeriado(f, todos)
	if err != nil && f.ID == 0 {
		if igual, ok := igualNoLugar(f, todos); ok {
			pronto, err = igual, nil
		}
	}
	if err != nil {
		return ResultadoFeriados{}, err
	}
	f = pronto
	sel := s.banco.clienteSelecionado()
	ativos := append([]int64{sel}, slices.DeleteFunc(slices.Clone(replicar), func(c int64) bool { return c == sel })...)
	for _, c := range ativos {
		locais, err := st.FeriadosLocaisDoCliente(ctx, c)
		if err != nil {
			return ResultadoFeriados{}, err
		}
		if outro, ok := domain.ConflitoNoCliente(f, locais); ok {
			return ResultadoFeriados{}, fmt.Errorf("%w: %s (%s)", domain.ErrFeriadoRepetido, outro.Motivo,
				outro.Data.Format(formatoDataTela))
		}
	}
	var retirar []int64
	if t.ID != 0 {
		assoc, err := st.AssociacoesLocais(ctx)
		if err != nil {
			return ResultadoFeriados{}, err
		}
		for c, ids := range assoc {
			if slices.Contains(ids, f.ID) && !slices.Contains(ativos, c) {
				retirar = append(retirar, c)
			}
		}
	}
	if _, err := st.SalvarFeriadoLocal(ctx, f, ativos, retirar); err != nil {
		return ResultadoFeriados{}, err
	}
	return s.p.aplicar(ctx, st)
}

// igualNoLugar acha o feriado da mesma localização, data e motivo (outro
// cliente já o cadastrou): a inclusão associa esse em vez de duplicar.
func igualNoLugar(f domain.Feriado, todos []domain.Feriado) (domain.Feriado, bool) {
	for _, o := range todos {
		if !o.Excluido && o.Abrangencia == f.Abrangencia && o.UF == f.UF && o.IBGE == f.IBGE &&
			domain.Dia(o.Data).Equal(domain.Dia(f.Data)) && o.Repete == f.Repete &&
			strings.EqualFold(strings.Join(strings.Fields(o.Motivo), " "), strings.Join(strings.Fields(f.Motivo), " ")) {
			return o, true
		}
	}
	return domain.Feriado{}, false
}

// ExcluirFeriadoLocal tira o feriado só do cliente selecionado (RN41) e
// limpa as linhas automáticas dele nesse cliente, numa transação (RN33).
func (s *FeriadoService) ExcluirFeriadoLocal(ctx context.Context, id int64) (ResultadoFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if _, err := s.localAtivo(ctx, st, id); err != nil {
		return ResultadoFeriados{}, err
	}
	sel := s.banco.clienteSelecionado()
	mudancas, r, err := s.p.calcular(ctx, st, func(v vigencia) vigencia { return v.semFeriadoNoCliente(id, sel) })
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if err := st.ExcluirFeriadoLocalDoCliente(ctx, id, sel, mudancas); err != nil {
		return ResultadoFeriados{}, err
	}
	return resultadoTela(r), nil
}
