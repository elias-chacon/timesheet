package store

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// doisClientes devolve o cliente 1 (da migração) e um "XYZ" com o padrão copiado.
func doisClientes(t *testing.T) (*Store, *Store) {
	t.Helper()
	abc, _ := abrir(t)
	id, err := abc.CriarCliente(ctx, "XYZ", abc.Cliente())
	if err != nil {
		t.Fatal(err)
	}
	return abc, abc.DoCliente(id)
}

func TestClientesSeparados(t *testing.T) {
	abc, xyz := doisClientes(t)

	// Mesmo período nos dois (era UNIQUE(inicio) antes, RN27).
	pa, err := abc.CriarPlanilha(ctx, planilha("2026-11-16", "2026-12-15"), []domain.Lancamento{{Data: dia("2026-11-16"), Ordem: 1, Ticket: "ABC-1"}})
	if err != nil {
		t.Fatal(err)
	}
	px, err := xyz.CriarPlanilha(ctx, planilha("2026-11-16", "2026-12-15"), []domain.Lancamento{{Data: dia("2026-11-16"), Ordem: 1}})
	if err != nil {
		t.Fatalf("mesmo período em outro cliente: %v", err)
	}
	if _, err := abc.CriarPlanilha(ctx, planilha("2026-11-16", "2026-12-15"), nil); !errors.Is(err, ErrDuplicado) {
		t.Fatalf("mesmo período no mesmo cliente: %v", err)
	}
	if ps, _ := xyz.Planilhas(ctx); len(ps) != 1 || ps[0].ID != px {
		t.Fatalf("planilhas de XYZ = %+v", ps)
	}

	// Nada do ABC é visível ou alterável pelo XYZ.
	linhas, _ := abc.Lancamentos(ctx, pa)
	la := linhas[0]
	if _, err := xyz.Planilha(ctx, pa); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("planilha de outro cliente: %v", err)
	}
	if l, _ := xyz.Lancamentos(ctx, pa); len(l) != 0 {
		t.Errorf("lançamentos de outro cliente: %v", l)
	}
	if _, err := xyz.Lancamento(ctx, la.ID); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("lançamento de outro cliente: %v", err)
	}
	la.Ticket = "INVASOR"
	if _, err := xyz.SalvarLancamento(ctx, la); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("alterar lançamento de outro cliente: %v", err)
	}
	if _, err := xyz.SalvarLancamento(ctx, domain.Lancamento{PlanilhaID: pa, Data: dia("2026-11-17"), Ordem: 1}); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("inserir em planilha de outro cliente: %v", err)
	}
	if err := xyz.ExcluirLancamento(ctx, la.ID); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("excluir lançamento de outro cliente: %v", err)
	}
	if l, _ := abc.Lancamento(ctx, la.ID); l.Ticket != "ABC-1" {
		t.Errorf("lançamento do ABC mudou: %+v", l)
	}
	if err := xyz.Importar(ctx, Importacao{Dias: []DiaImportado{{PlanilhaID: pa,
		Lancamentos: []domain.Lancamento{{Data: dia("2026-11-16"), Ordem: 1}}}}}); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("importar dia em planilha de outro cliente: %v", err)
	}

	// Recentes, listas e Jira por cliente.
	if r, _ := xyz.TicketsRecentes(ctx, 10); len(r) != 0 {
		t.Errorf("recentes de XYZ com tickets do ABC: %+v", r)
	}
	if err := abc.SalvarProjetosSistemas(ctx, []string{"ABC"}); err != nil {
		t.Fatal(err)
	}
	if err := xyz.SalvarProjetosSistemas(ctx, []string{"ABC", "XYZ"}); err != nil {
		t.Fatalf("mesmo nome de projeto em outro cliente: %v", err)
	}
	if n, _ := abc.ProjetosSistemas(ctx); len(n) != 1 {
		t.Errorf("projetos do ABC = %v", n)
	}
	// Destinatário é do app: a mesma pessoa amarrada aos dois clientes, principal
	// só no ABC (DT-24); a lista não muda com o cliente selecionado.
	d := domain.Destinatario{Nome: "Gestor", Email: "gestor@exemplo.test", Clientes: []domain.VinculoDestinatario{
		{ClienteID: abc.Cliente(), Principal: true}, {ClienteID: xyz.Cliente()}}}
	if _, err := abc.SalvarDestinatario(ctx, d); err != nil {
		t.Fatal(err)
	}
	if _, err := xyz.SalvarDestinatario(ctx, domain.Destinatario{Nome: "Outro", Email: "GESTOR@exemplo.test"}); !errors.Is(err, ErrDuplicado) {
		t.Errorf("mesmo e-mail por outro cliente: %v", err)
	}
	da, _ := abc.Destinatarios(ctx)
	dx, _ := xyz.Destinatarios(ctx)
	if !reflect.DeepEqual(da, dx) || len(da) != 1 || len(da[0].Clientes) != 2 {
		t.Errorf("destinatários por cliente: ABC %+v, XYZ %+v", da, dx)
	}
	if err := abc.SalvarConfigJira(ctx, domain.ConfigJira{Ativo: true, URL: "https://abc.atlassian.net", Email: "a@b.com", JQL: "x"}); err != nil {
		t.Fatal(err)
	}
	if c, _ := xyz.ConfigJira(ctx); c.Ativo || c.URL != "" || c.JQL != domain.JQLPadrao {
		t.Errorf("Jira do XYZ = %+v", c)
	}
	if err := abc.SubstituirTarefasJira(ctx, []domain.TarefaJira{{Chave: "ABC-1", Categoria: "new"}}, dia("2026-12-01")); err != nil {
		t.Fatal(err)
	}
	if tarefas, _, _ := xyz.TarefasJira(ctx); len(tarefas) != 0 {
		t.Errorf("cache do Jira do XYZ = %v", tarefas)
	}

	// Ausência é da pessoa: o lembrete vê as linhas do dia de todos os clientes (RN27).
	if l, _ := xyz.LancamentosDaData(ctx, dia("2026-11-16")); len(l) != 2 {
		t.Errorf("linhas do dia em todos os clientes = %d", len(l))
	}
}

func TestCriarClienteCopiaPadrao(t *testing.T) {
	abc, _ := abrir(t)
	p, _ := abc.Padrao(ctx)
	p.Colaborador, p.DiaInicio, p.Logo = "Fulano", 1, &domain.Logo{Conteudo: []byte("png"), Mime: "image/png"}
	p.ModeloArquivo = "{cliente}-{inicio:aaaamm}"
	if err := abc.SalvarPadrao(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := abc.SalvarExportarAno(ctx, true); err != nil {
		t.Fatal(err)
	}
	if q, _ := abc.Padrao(ctx); !q.ExportarAno {
		t.Fatal("exportar ano não gravou")
	}
	if err := abc.SalvarPadrao(ctx, p); err != nil { // salvar o padrão não mexe na escolha do modal
		t.Fatal(err)
	}
	if _, err := abc.SalvarColaborador(ctx, domain.Colaborador{Nome: "Fulano"}, dia("2099-01-01")); err != nil {
		t.Fatal(err)
	}
	copia, err := abc.CriarCliente(ctx, "Cópia", abc.Cliente())
	if err != nil {
		t.Fatal(err)
	}
	if q, _ := abc.DoCliente(copia).Padrao(ctx); q.Colaborador != "Fulano" || q.DiaInicio != 1 || q.Logo == nil ||
		q.ModeloArquivo != "{cliente}-{inicio:aaaamm}" || !q.ExportarAno {
		t.Errorf("padrão copiado = %+v", q)
	}
	vazio, err := abc.CriarCliente(ctx, "Vazio", 0)
	if err != nil {
		t.Fatal(err)
	}
	if q, _ := abc.DoCliente(vazio).Padrao(ctx); q.Titulo != "Timesheet" || q.Colaborador != "Fulano" || q.Projeto != "" || q.DiaInicio != 16 || q.Logo != nil ||
		q.ModeloArquivo != "" || q.ExportarAno {
		t.Errorf("padrão em branco = %+v", q)
	}
	if _, err := abc.CriarCliente(ctx, "CÓPIA", 0); !errors.Is(err, ErrDuplicado) {
		t.Errorf("nome repetido ignorando maiúsculas: %v", err)
	}
	if _, err := abc.CriarCliente(ctx, "Outro", 999); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("copiar de cliente inexistente: %v", err)
	}
	if lista, _ := abc.Clientes(ctx); len(lista) != 3 {
		t.Errorf("clientes = %+v (criar que falhou não pode deixar cliente)", lista)
	}
	if err := abc.RenomearCliente(ctx, vazio, "Vazio"); err != nil {
		t.Errorf("renomear para o mesmo nome: %v", err)
	}
	if err := abc.RenomearCliente(ctx, vazio, "CÓPIA"); !errors.Is(err, ErrDuplicado) {
		t.Errorf("renomear para nome existente: %v", err)
	}
	if err := abc.RenomearCliente(ctx, 999, "X"); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("renomear inexistente: %v", err)
	}
}

func TestExcluirCliente(t *testing.T) {
	abc, xyz := doisClientes(t)
	px, _ := xyz.CriarPlanilha(ctx, planilha("2026-11-16", "2026-12-15"), []domain.Lancamento{{Data: dia("2026-11-16"), Ordem: 1}})
	xyz.SalvarProjetosSistemas(ctx, []string{"XYZ"})
	if n, _ := abc.PlanilhasDoCliente(ctx, xyz.Cliente()); n != 1 {
		t.Fatalf("planilhas do XYZ = %d", n)
	}
	if err := abc.ExcluirCliente(ctx, xyz.Cliente()); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`SELECT count(*) FROM planilha WHERE cliente_id = 2`, `SELECT count(*) FROM lancamento WHERE planilha_id = ` + strconv.FormatInt(px, 10),
		`SELECT count(*) FROM padrao WHERE cliente_id = 2`, `SELECT count(*) FROM projeto_sistema WHERE cliente_id = 2`,
		`SELECT count(*) FROM jira_config WHERE cliente_id = 2`,
	} {
		if got := dump(t, abc.db, q); got[0] != "0" {
			t.Errorf("%s = %v", q, got)
		}
	}
	if err := abc.ExcluirCliente(ctx, abc.Cliente()); !errors.Is(err, ErrUltimoCliente) {
		t.Fatalf("último cliente: %v", err)
	}
}
