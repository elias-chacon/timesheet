package app

import (
	"context"
	"slices"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

// preenchedor aplica feriados e férias às linhas das planilhas em aberto de
// todos os clientes (RN33): só períodos atual e futuros (RN42), cada cliente
// com os seus feriados (RN41).
type preenchedor struct {
	banco *Banco
	agora func() time.Time
}

// vigencia é o que vale para o preenchimento: os feriados de cada cliente
// (nacionais + locais associados, com ou sem pontos facultativos, P30) e as
// férias da pessoa.
type vigencia struct {
	feriados map[int64][]domain.Feriado // por cliente
	ferias   []domain.Ferias
}

// semFeriado tira um feriado da conta em todos os clientes (exclusão de nacional).
func (v vigencia) semFeriado(id int64) vigencia {
	for c, lista := range v.feriados {
		v.feriados[c] = slices.DeleteFunc(lista, func(f domain.Feriado) bool { return f.ID == id })
	}
	return v
}

// semFeriadoNoCliente tira o feriado só de um cliente (exclusão de local, RN41).
func (v vigencia) semFeriadoNoCliente(id, cliente int64) vigencia {
	v.feriados[cliente] = slices.DeleteFunc(v.feriados[cliente], func(f domain.Feriado) bool { return f.ID == id })
	return v
}

// semFerias tira umas férias da conta.
func (v vigencia) semFerias(id int64) vigencia {
	v.ferias = slices.DeleteFunc(v.ferias, func(f domain.Ferias) bool { return f.ID == id })
	return v
}

// anosEmAberto são o ano corrente e os anos das linhas em aberto (RN42).
func (p preenchedor) anosEmAberto(ctx context.Context, st *store.Store) ([]int, error) {
	_, anos, err := p.linhasEAnos(ctx, st)
	return anos, err
}

func (p preenchedor) linhasEAnos(ctx context.Context, st *store.Store) ([]domain.Lancamento, []int, error) {
	hoje := domain.Dia(p.agora())
	linhas, err := st.LinhasEmAberto(ctx, hoje)
	if err != nil {
		return nil, nil, err
	}
	anos := []int{hoje.Year()}
	for _, l := range linhas {
		if !slices.Contains(anos, l.Data.Year()) {
			anos = append(anos, l.Data.Year())
		}
	}
	return linhas, anos, nil
}

// garantirAnos grava os nacionais calculados do ano corrente e dos anos das
// linhas em aberto (RN39), copia e associa os de referência das localizações
// em uso (RN38, RN41) e devolve essas linhas.
func (p preenchedor) garantirAnos(ctx context.Context, st *store.Store) ([]domain.Lancamento, error) {
	linhas, anos, err := p.linhasEAnos(ctx, st)
	if err != nil {
		return nil, err
	}
	for _, ano := range anos {
		if _, err := st.GarantirNacionais(ctx, ano, domain.FeriadosNacionais(ano), p.agora()); err != nil {
			return nil, err
		}
	}
	if err := materializarLocais(ctx, st, p.agora()); err != nil {
		return nil, err
	}
	return linhas, nil
}

// materializarLocais copia e associa os de referência de cada localização em
// uso, do ano corrente em diante (RN38, RN42).
func materializarLocais(ctx context.Context, st *store.Store, agora time.Time) error {
	locais, err := locaisEmUso(ctx, st)
	if err != nil {
		return err
	}
	desde := time.Date(agora.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	for _, l := range locais {
		if _, err := st.MaterializarReferencias(ctx, l.municipio, l.clientes, desde); err != nil {
			return err
		}
	}
	return nil
}

// carregarVigencia lê os feriados de cada cliente e as férias.
func carregarVigencia(ctx context.Context, st *store.Store) (vigencia, error) {
	nacionais, err := st.FeriadosNacionais(ctx)
	if err != nil {
		return vigencia{}, err
	}
	clientes, err := st.Clientes(ctx)
	if err != nil {
		return vigencia{}, err
	}
	v := vigencia{feriados: map[int64][]domain.Feriado{}}
	for _, c := range clientes {
		lista, err := feriadosVigentesDoCliente(ctx, st, c.ID, nacionais)
		if err != nil {
			return vigencia{}, err
		}
		v.feriados[c.ID] = lista
	}
	if v.ferias, err = st.Ferias(ctx); err != nil {
		return vigencia{}, err
	}
	return v, nil
}

// feriadosVigentesDoCliente: nacionais não excluídos e locais associados,
// sem pontos facultativos se o cliente não os inclui (P30).
func feriadosVigentesDoCliente(ctx context.Context, st *store.Store, cliente int64, nacionais []domain.Feriado) ([]domain.Feriado, error) {
	cfg, err := st.FeriadosDoCliente(ctx, cliente)
	if err != nil {
		return nil, err
	}
	locais, err := st.FeriadosLocaisDoCliente(ctx, cliente)
	if err != nil {
		return nil, err
	}
	lista := append(slices.Clone(nacionais), locais...)
	return slices.DeleteFunc(lista, func(f domain.Feriado) bool {
		return f.Excluido || (f.Facultativo && !cfg.IncluirFacultativos)
	}), nil
}

// calcular devolve as mudanças nas linhas em aberto e o resumo com a
// vigência ajustada por ajustar (nil = como está no banco).
func (p preenchedor) calcular(ctx context.Context, st *store.Store, ajustar func(vigencia) vigencia) ([]domain.Lancamento, domain.ResultadoPreenchimento, error) {
	linhas, err := p.garantirAnos(ctx, st)
	if err != nil {
		return nil, domain.ResultadoPreenchimento{}, err
	}
	clienteDe, err := st.PlanilhasEmAberto(ctx, domain.Dia(p.agora()))
	if err != nil {
		return nil, domain.ResultadoPreenchimento{}, err
	}
	v, err := carregarVigencia(ctx, st)
	if err != nil {
		return nil, domain.ResultadoPreenchimento{}, err
	}
	if ajustar != nil {
		v = ajustar(v)
	}
	var mudancas []domain.Lancamento
	var r domain.ResultadoPreenchimento
	for i := 0; i < len(linhas); {
		j := i
		for j < len(linhas) && linhas[j].PlanilhaID == linhas[i].PlanilhaID {
			j++
		}
		m, rp := domain.Preencher(linhas[i:j], v.feriados[clienteDe[linhas[i].PlanilhaID]], v.ferias)
		mudancas = append(mudancas, m...)
		r.Somar(rp)
		i = j
	}
	return mudancas, r, nil
}

// aplicar preenche e limpa as linhas em aberto (RF26).
func (p preenchedor) aplicar(ctx context.Context, st *store.Store) (ResultadoFeriados, error) {
	mudancas, r, err := p.calcular(ctx, st, nil)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	if err := st.GravarPreenchimento(ctx, mudancas); err != nil {
		return ResultadoFeriados{}, err
	}
	return resultadoTela(r), nil
}

// ausenteNoDia diz se o dia é feriado vigente no cliente selecionado ou de
// férias (RN10), com os nacionais do ano já calculados.
func ausenteNoDia(ctx context.Context, banco *Banco, dia, agora time.Time) (bool, error) {
	st, err := banco.global()
	if err != nil {
		return false, err
	}
	if _, err := st.GarantirNacionais(ctx, dia.Year(), domain.FeriadosNacionais(dia.Year()), agora); err != nil {
		return false, err
	}
	nacionais, err := st.FeriadosNacionais(ctx)
	if err != nil {
		return false, err
	}
	feriados, err := feriadosVigentesDoCliente(ctx, st, banco.clienteSelecionado(), nacionais)
	if err != nil {
		return false, err
	}
	ferias, err := st.Ferias(ctx)
	if err != nil {
		return false, err
	}
	return domain.AusenteNoDia(dia, feriados, ferias), nil
}
