package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/localizacao"
)

const (
	ibgeCuritiba = 4106902
	ibgeLondrina = 4113700
	ibgeSaoPaulo = 3550308
)

func detectarFixo(l localizacao.Lugar, err error) func(context.Context) (localizacao.Lugar, error) {
	return func(context.Context) (localizacao.Lugar, error) { return l, err }
}

func TestDetectarLocalizacao(t *testing.T) {
	_, banco := novoServico(t)
	ctx := context.Background()
	casos := []struct {
		nome     string
		lugar    localizacao.Lugar
		err      error
		ibge     int
		mensagem string
	}{
		{"sistema", localizacao.Lugar{Cidade: "Curitiba", UF: "PR", Fonte: localizacao.FonteSistema}, nil, ibgeCuritiba,
			"Detectado pela localização do sistema"},
		{"IP sem sigla", localizacao.Lugar{Cidade: "SAO PAULO", Estado: "São Paulo", Fonte: localizacao.FonteIP}, nil,
			ibgeSaoPaulo, "Detectado pelo IP (aproximado)"},
		{"fora da lista", localizacao.Lugar{Cidade: "Atlântida", UF: "PR", Fonte: localizacao.FonteIP}, nil, 0,
			"Não achei Atlântida/PR na lista"},
		{"falhou", localizacao.Lugar{}, localizacao.ErrIndisponivel, 0, "Não foi possível detectar"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			s := NewLocalizacaoService(banco, agoraTeste, detectarFixo(c.lugar, c.err))
			d, err := s.DetectarLocalizacao(ctx)
			if err != nil || d.Municipio.IBGE != c.ibge || !strings.Contains(d.Mensagem, c.mensagem) {
				t.Fatalf("detecção = %+v, %v", d, err)
			}
		})
	}
	s := NewLocalizacaoService(banco, agoraTeste, nil)
	lista, err := s.Municipios(ctx, "PR", "curit")
	if err != nil || len(lista) == 0 || lista[0] != (MunicipioTela{IBGE: ibgeCuritiba, Nome: "Curitiba", UF: "PR"}) {
		t.Fatalf("municípios = %+v, %v", lista, err)
	}
	// Detectar não grava nada (RN40).
	if aba := mustAba(t, NewFeriadoService(banco, agoraTeste), 2026); aba.Localizacao.IBGE != 0 {
		t.Fatalf("detectar gravou: %+v", aba.Localizacao)
	}
}

// manuais tira os de referência (feriadosapi), que dependem da migração do ano.
func manuais(locais []FeriadoLocalTela) []FeriadoLocalTela {
	return slices.DeleteFunc(slices.Clone(locais), func(f FeriadoLocalTela) bool { return f.Origem == "referencia" })
}

func manuaisDif(l []FeriadoDiferenca) []FeriadoDiferenca {
	return slices.DeleteFunc(slices.Clone(l), func(f FeriadoDiferenca) bool { return f.Origem == "referencia" })
}

func colaboradorEm(ibge int) PedidoLocalizacao {
	return PedidoLocalizacao{Alvo: alvoColaborador, IBGE: ibge}
}

// Feriados locais por cliente com associação, replicação, exclusão só no
// cliente e a janela de diferenças (RF22, RF23, RF30, RF31, RF32, RN41).
func TestFeriadosLocaisPorCliente(t *testing.T) {
	planilhas, banco := novoServico(t)
	ctx := context.Background()
	feriados := NewFeriadoService(banco, agoraTeste)
	loc := NewLocalizacaoService(banco, agoraTeste, nil)
	abc, err := planilhas.NovaPlanilha(ctx) // cliente 1: 16-10 a 15-11-2026
	if err != nil {
		t.Fatal(err)
	}
	st, _ := banco.global()
	xyz, err := st.CriarCliente(ctx, "XYZ", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := banco.selecionarCliente(ctx, xyz); err != nil {
		t.Fatal(err)
	}
	pXYZ, err := planilhas.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := banco.selecionarCliente(ctx, 1); err != nil {
		t.Fatal(err)
	}

	// Sem localização (RN31).
	padroeira := FeriadoLocalTela{Data: "2026-11-03", Motivo: "Padroeira", Abrangencia: "municipal"}
	if _, err := feriados.SalvarFeriadoLocal(ctx, padroeira, nil); !errors.Is(err, ErrSemLocalizacao) {
		t.Fatalf("sem localização = %v", err)
	}
	aba := mustAba(t, feriados, 2026)
	if len(aba.Estados) != 27 || aba.Localizacao.IBGE != 0 || aba.Cliente.Efetiva.IBGE != 0 || !aba.VariosClientes ||
		aba.Cliente.Fonte != "colaborador" {
		t.Fatalf("aba sem localização = %+v", aba.Cliente)
	}

	// Primeira localização: sem janela.
	d, err := loc.PreverLocalizacao(ctx, colaboradorEm(ibgeCuritiba), 2026)
	if err != nil || d.Abre || d.Para != "Curitiba/PR" {
		t.Fatalf("primeira = %+v, %v", d, err)
	}
	if _, err := loc.SalvarLocalizacao(ctx, colaboradorEm(ibgeCuritiba), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := loc.SalvarLocalizacao(ctx, colaboradorEm(1), nil); !errors.Is(err, domain.ErrLocalizacaoInvalida) {
		t.Fatalf("município inexistente = %v", err)
	}

	// Incluir no ABC replicando no XYZ (mesma cidade: sem nota).
	ops, err := feriados.OpcoesReplicacao(ctx, padroeira)
	if err != nil || len(ops) != 1 || ops[0] != (OpcaoReplicacao{ClienteID: xyz, Nome: "XYZ"}) {
		t.Fatalf("opções = %+v, %v", ops, err)
	}
	r, err := feriados.SalvarFeriadoLocal(ctx, padroeira, []int64{xyz})
	if err != nil || r.Preenchidos != 2 {
		t.Fatalf("incluir = %+v, %v", r, err)
	}
	if l := linhaNoDia(t, planilhas, abc.ID, "2026-11-03"); l.Atividade != "Feriado" || l.Tarefa != "Padroeira" {
		t.Fatalf("ABC 03/11 = %+v", l)
	}
	// Os de referência de Curitiba (migração do build) entram junto; aqui contam só os manuais.
	aba = mustAba(t, feriados, 2026)
	locais := manuais(aba.Locais)
	if len(locais) != 1 || locais[0].Local != "Curitiba/PR" || !slices.Equal(locais[0].Clientes, []string{"XYZ"}) {
		t.Fatalf("locais = %+v", aba.Locais)
	}
	id := locais[0].ID
	// Na edição a opção vem marcada; outro local na mesma data bloqueia.
	edicao := locais[0]
	if ops, _ := feriados.OpcoesReplicacao(ctx, edicao); !ops[0].Marcado {
		t.Fatalf("edição = %+v", ops)
	}
	outro := FeriadoLocalTela{Data: "2026-11-03", Motivo: "Outro", Abrangencia: "estadual"}
	if _, err := feriados.SalvarFeriadoLocal(ctx, outro, nil); !errors.Is(err, domain.ErrFeriadoRepetido) {
		t.Fatalf("dois locais no mesmo dia = %v", err)
	}
	// Mesma data e motivo na mesma cidade associa em vez de duplicar.
	if _, err := feriados.SalvarFeriadoLocal(ctx, padroeira, []int64{xyz}); err != nil {
		t.Fatalf("incluir igual = %v", err)
	}
	if todos, _ := st.FeriadosLocais(ctx); len(slices.DeleteFunc(todos, func(f domain.Feriado) bool { return f.IDAPI != "" })) != 1 {
		t.Fatalf("duplicou: %+v", todos)
	}

	// Excluir só no ABC: o XYZ continua com o dia preenchido (RN41).
	if r, err = feriados.ExcluirFeriadoLocal(ctx, id); err != nil || r.Limpos != 1 {
		t.Fatalf("excluir = %+v, %v", r, err)
	}
	if l := linhaNoDia(t, planilhas, abc.ID, "2026-11-03"); l.Atividade != "" {
		t.Fatalf("ABC depois = %+v", l)
	}
	if _, err := feriados.ExcluirFeriadoLocal(ctx, id); err == nil {
		t.Fatal("excluir de novo passou")
	}

	// XYZ passa a usar a localização própria (São Paulo): janela com o que sai.
	if err := banco.selecionarCliente(ctx, xyz); err != nil {
		t.Fatal(err)
	}
	if l := linhaNoDia(t, planilhas, pXYZ.ID, "2026-11-03"); l.Tarefa != "Padroeira" {
		t.Fatalf("XYZ 03/11 = %+v", l)
	}
	sp := PedidoLocalizacao{Alvo: alvoCliente, Fonte: "cliente", IBGE: ibgeSaoPaulo}
	d, err = loc.PreverLocalizacao(ctx, sp, 2020)
	if err != nil || !d.Abre || d.De != "Curitiba/PR" || d.Para != "São Paulo/SP" || d.Ano != 2026 ||
		len(manuaisDif(d.Saem)) != 1 || manuaisDif(d.Saem)[0].Motivo != "Padroeira" || d.Limpos != 1 ||
		!slices.Equal(d.Clientes, []string{"XYZ"}) || !slices.ContainsFunc(d.Entram, func(f FeriadoDiferenca) bool {
		return f.Origem == "referencia" && f.Local == "SP"
	}) {
		t.Fatalf("diferenças = %+v, %v", d, err)
	}
	// Manter o manual: continua no XYZ mesmo em São Paulo.
	if r, err = loc.SalvarLocalizacao(ctx, sp, []int64{id}); err != nil || r.Limpos != 0 {
		t.Fatalf("salvar mantendo = %+v, %v", r, err)
	}
	aba = mustAba(t, feriados, 2026)
	if aba.Cliente.Efetiva.IBGE != ibgeSaoPaulo || len(manuais(aba.Locais)) != 1 {
		t.Fatalf("XYZ em SP = %+v %+v", aba.Cliente, aba.Locais)
	}
	// Voltar a Curitiba sem manter nada: o dia é limpo.
	volta := PedidoLocalizacao{Alvo: alvoCliente, Fonte: "colaborador"}
	if d, _ := loc.PreverLocalizacao(ctx, volta, 2026); len(manuaisDif(d.Ficam)) != 1 || len(manuaisDif(d.Saem)) != 0 {
		t.Fatalf("volta: Padroeira é de Curitiba e fica = %+v", d)
	}
	if _, err := loc.PreverLocalizacao(ctx, PedidoLocalizacao{Alvo: alvoCliente, Fonte: "cliente"}, 2026); !errors.Is(err, domain.ErrLocalizacaoInvalida) {
		t.Fatalf("cliente sem município = %v", err)
	}
	if _, err := loc.PreverLocalizacao(ctx, PedidoLocalizacao{Alvo: "outro"}, 2026); !errors.Is(err, domain.ErrLocalizacaoInvalida) {
		t.Fatalf("alvo inválido = %v", err)
	}
	if r, err = loc.SalvarLocalizacao(ctx, sp, nil); err != nil || r.Limpos != 0 {
		t.Fatalf("SP de novo (nada muda) = %+v, %v", r, err)
	}

	// O colaborador muda para Londrina: o ABC (do colaborador) é afetado; o XYZ (SP) não.
	if err := banco.selecionarCliente(ctx, 1); err != nil {
		t.Fatal(err)
	}
	natal := FeriadoLocalTela{Data: "2026-11-04", Motivo: "Aniversário", Abrangencia: "municipal", Repete: true}
	if _, err := feriados.SalvarFeriadoLocal(ctx, natal, nil); err != nil {
		t.Fatal(err)
	}
	d, err = loc.PreverLocalizacao(ctx, colaboradorEm(ibgeLondrina), 2027)
	if err != nil || !d.Abre || !slices.Equal(d.Clientes, []string{"Cliente 1"}) || len(d.Saem) != 1 ||
		d.Saem[0].Data != "2027-11-04" || d.Limpos != 1 {
		t.Fatalf("colaborador → Londrina = %+v, %v", d, err)
	}
	if r, err = loc.SalvarLocalizacao(ctx, colaboradorEm(ibgeLondrina), nil); err != nil || r.Limpos != 1 {
		t.Fatalf("salvar Londrina = %+v, %v", r, err)
	}
	if l := linhaNoDia(t, planilhas, abc.ID, "2026-11-04"); l.Atividade != "" {
		t.Fatalf("ABC 04/11 = %+v", l)
	}
	if aba := mustAba(t, feriados, 2026); len(aba.Locais) != 0 || aba.Localizacao.IBGE != ibgeLondrina {
		t.Fatalf("ABC em Londrina = %+v", aba)
	}
}

// Pontos facultativos por cliente (P30, RN41).
func TestFacultativosPorCliente(t *testing.T) {
	planilhas, banco := novoServico(t)
	ctx := context.Background()
	for range 5 { // até 16-02-2027 a 15-03-2027: Carnaval 08 e 09/02, Cinzas 10/02 caem na de 16-01 a 15-02
		if _, err := planilhas.NovaPlanilha(ctx); err != nil {
			t.Fatal(err)
		}
	}
	loc := NewLocalizacaoService(banco, agoraTeste, nil)
	r, err := loc.SalvarLocalizacao(ctx, PedidoLocalizacao{Alvo: alvoCliente, Fonte: "colaborador", IncluirFacultativos: true}, nil)
	if err != nil || r.Preenchidos != 3 {
		t.Fatalf("incluir facultativos = %+v, %v", r, err)
	}
	r, err = loc.SalvarLocalizacao(ctx, PedidoLocalizacao{Alvo: alvoCliente, Fonte: "colaborador"}, nil)
	if err != nil || r.Limpos != 3 {
		t.Fatalf("tirar facultativos = %+v, %v", r, err)
	}
}

func TestLocalizacaoBancoFechado(t *testing.T) {
	s := NewLocalizacaoService(NewBanco(nil), agoraTeste, nil)
	ctx := context.Background()
	if _, err := s.Municipios(ctx, "PR", "x"); !errors.Is(err, errBancoFechado) {
		t.Errorf("municípios = %v", err)
	}
	if _, err := s.DetectarLocalizacao(ctx); !errors.Is(err, errBancoFechado) {
		t.Errorf("detectar = %v", err)
	}
	if _, err := s.PreverLocalizacao(ctx, PedidoLocalizacao{}, 2026); !errors.Is(err, errBancoFechado) {
		t.Errorf("prever = %v", err)
	}
	if _, err := s.SalvarLocalizacao(ctx, PedidoLocalizacao{}, nil); !errors.Is(err, errBancoFechado) {
		t.Errorf("salvar = %v", err)
	}
	f := NewFeriadoService(NewBanco(nil), agoraTeste)
	if _, err := f.OpcoesReplicacao(ctx, FeriadoLocalTela{}); !errors.Is(err, errBancoFechado) {
		t.Errorf("opções = %v", err)
	}
	if _, err := f.SalvarFeriadoLocal(ctx, FeriadoLocalTela{}, nil); !errors.Is(err, errBancoFechado) {
		t.Errorf("salvar local = %v", err)
	}
	if _, err := f.ExcluirFeriadoLocal(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Errorf("excluir local = %v", err)
	}
}
