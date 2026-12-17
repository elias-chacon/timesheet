package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

var ctx = context.Background()

// abrir abre um banco novo e devolve o acesso ao cliente 1, criado pela
// migração 0003 (RN29).
func abrir(t *testing.T) (*Store, string) {
	t.Helper()
	caminho := filepath.Join(t.TempDir(), "sub", "timesheet.db")
	s, err := Abrir(ctx, caminho)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Fechar() })
	return s.DoCliente(1), caminho
}

func dia(texto string) time.Time {
	d, err := time.Parse(domain.FormatoData, texto)
	if err != nil {
		panic(err)
	}
	return d
}

func planilha(inicio, fim string) domain.Planilha {
	return domain.Planilha{
		Inicio: dia(inicio), Fim: dia(fim), Titulo: inicio + " a " + fim,
		Cabecalho:     domain.Cabecalho{Titulo: "Timesheet", Colaborador: "Fulano", Projeto: "ABC", Perfil: "Dev"},
		ColunaInicial: "B", Origem: domain.OrigemApp, CriadaEm: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}
}

func TestAbrirMigraUmaVezEReabre(t *testing.T) {
	s, caminho := abrir(t)
	arquivos, _ := fs.Glob(migracoes, "migracoes/*.sql")
	dados, _ := fs.Glob(migracoesDados, "migracoes-dados/*.sql")
	total := len(arquivos) + len(dados)
	var versoes int
	if err := s.db.QueryRow(`SELECT count(*) FROM schema_migracao`).Scan(&versoes); err != nil || versoes != total {
		t.Fatalf("versões = %d, %v", versoes, err)
	}
	s.Fechar()

	s2, err := Abrir(ctx, caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Fechar()
	if err := s2.db.QueryRow(`SELECT count(*) FROM schema_migracao`).Scan(&versoes); err != nil || versoes != total {
		t.Fatalf("reabrir aplicou de novo: %d, %v", versoes, err)
	}
	var fk int
	if err := s2.db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, %v", fk, err)
	}
}

func TestPlanilhaComLancamentos(t *testing.T) {
	s, _ := abrir(t)
	linhas := []domain.Lancamento{
		{Data: dia("2026-10-17"), Ordem: 1},
		{Data: dia("2026-10-16"), Ordem: 2, Ticket: "PROJ-2"},
		{Data: dia("2026-10-16"), Ordem: 1, Ticket: "PROJ-1", Ajuste: "+1h", ProjetoSistema: "ABC",
			ElementoPEP: "PEP", Atividade: "SR-1 - Algo", Tarefa: "Fiz"},
	}
	nova := planilha("2026-10-16", "2026-11-15")
	nova.LogoFundo = "#0B1641"
	id, err := s.CriarPlanilha(ctx, nova, linhas)
	if err != nil {
		t.Fatal(err)
	}

	p, err := s.Planilha(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Titulo != "2026-10-16 a 2026-11-15" || p.Cabecalho.Colaborador != "Fulano" || p.Origem != domain.OrigemApp ||
		!p.Inicio.Equal(dia("2026-10-16")) || p.LogoID != 0 || p.LogoFundo != "#0B1641" {
		t.Fatalf("planilha = %+v", p)
	}

	lista, err := s.Lancamentos(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 3 || lista[0].Ticket != "PROJ-1" || lista[1].Ticket != "PROJ-2" || !lista[2].Data.Equal(dia("2026-10-17")) {
		t.Fatalf("ordem por data e ordem errada: %+v", lista)
	}
	if l := lista[0]; l.Ajuste != "+1h" || l.ProjetoSistema != "ABC" || l.ElementoPEP != "PEP" || l.Atividade != "SR-1 - Algo" || l.Tarefa != "Fiz" {
		t.Fatalf("campos = %+v", l)
	}
}

func TestPeriodoDuplicadoEInvalido(t *testing.T) {
	s, _ := abrir(t)
	if _, err := s.CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), nil); !errors.Is(err, ErrDuplicado) {
		t.Fatalf("período repetido: %v", err)
	}
	if _, err := s.CriarPlanilha(ctx, planilha("2026-12-16", "2026-11-15"), nil); !errors.Is(err, ErrInvalido) {
		t.Fatalf("fim antes do início: %v", err)
	}
	ruim := []domain.Lancamento{{Data: dia("2027-01-16"), Ordem: 0}}
	if _, err := s.CriarPlanilha(ctx, planilha("2027-01-16", "2027-02-15"), ruim); !errors.Is(err, ErrInvalido) {
		t.Fatalf("ordem 0: %v", err)
	}
	lista, _ := s.Planilhas(ctx)
	if len(lista) != 1 {
		t.Fatalf("transação não desfez a planilha com linha inválida: %d planilhas", len(lista))
	}
}

func TestPlanilhasMaisRecentePrimeiro(t *testing.T) {
	s, _ := abrir(t)
	for _, inicio := range []string{"2026-09-16", "2026-11-16", "2026-10-16"} {
		if _, err := s.CriarPlanilha(ctx, planilha(inicio, "2027-12-31"), nil); err != nil {
			t.Fatal(err)
		}
	}
	lista, err := s.Planilhas(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ordem []string
	for _, p := range lista {
		ordem = append(ordem, p.Inicio.Format(domain.FormatoData))
	}
	if strings.Join(ordem, ",") != "2026-11-16,2026-10-16,2026-09-16" {
		t.Fatalf("ordem = %v", ordem)
	}
	if _, err := s.Planilha(ctx, 999); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("inexistente: %v", err)
	}
}

func TestSalvarEExcluirLancamento(t *testing.T) {
	s, _ := abrir(t)
	pid, _ := s.CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), nil)

	id, err := s.SalvarLancamento(ctx, domain.Lancamento{PlanilhaID: pid, Data: dia("2026-10-19"), Ordem: 1, Ticket: "A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SalvarLancamento(ctx, domain.Lancamento{ID: id, PlanilhaID: pid, Data: dia("2026-10-19"), Ordem: 1, Ticket: "B"}); err != nil {
		t.Fatal(err)
	}
	lista, _ := s.Lancamentos(ctx, pid)
	if len(lista) != 1 || lista[0].Ticket != "B" {
		t.Fatalf("atualização: %+v", lista)
	}
	if l, err := s.Lancamento(ctx, id); err != nil || l.Ticket != "B" || !l.Data.Equal(dia("2026-10-19")) {
		t.Fatalf("Lancamento = %+v, %v", l, err)
	}
	if _, err := s.SalvarLancamento(ctx, domain.Lancamento{ID: id, PlanilhaID: pid, Data: dia("2026-10-19"), Ordem: 1, Ticket: strings.Repeat("x", 51)}); !errors.Is(err, ErrInvalido) {
		t.Fatalf("ticket longo: %v", err)
	}
	if _, err := s.SalvarLancamento(ctx, domain.Lancamento{PlanilhaID: pid, Data: dia("2026-10-19"), Ordem: 1}); !errors.Is(err, ErrDuplicado) {
		t.Fatalf("mesma data e ordem: %v", err)
	}
	// Planilha inexistente ou de outro cliente: não encontrada (RN27).
	if _, err := s.SalvarLancamento(ctx, domain.Lancamento{PlanilhaID: 999, Data: dia("2026-10-19"), Ordem: 1}); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("planilha inexistente: %v", err)
	}
	if _, err := s.SalvarLancamento(ctx, domain.Lancamento{ID: 999, PlanilhaID: pid, Data: dia("2026-10-19"), Ordem: 2}); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("atualizar inexistente: %v", err)
	}
	if err := s.ExcluirLancamento(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := s.ExcluirLancamento(ctx, id); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("excluir de novo: %v", err)
	}
	if _, err := s.Lancamento(ctx, id); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("Lancamento excluído: %v", err)
	}
}

func TestDestinatarios(t *testing.T) {
	s, _ := abrir(t)
	um := s.Cliente()
	dois, err := s.CriarCliente(ctx, "Beta", 0)
	if err != nil {
		t.Fatal(err)
	}
	idB, err := s.SalvarDestinatario(ctx, domain.Destinatario{Nome: "beto", Email: "b@x.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SalvarDestinatario(ctx, domain.Destinatario{Nome: "Ana", Email: "a@x.com",
		Clientes: []domain.VinculoDestinatario{{ClienteID: dois}, {ClienteID: um, Principal: true}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SalvarDestinatario(ctx, domain.Destinatario{Nome: "Outro", Email: "A@X.COM"}); !errors.Is(err, ErrDuplicado) {
		t.Fatalf("e-mail repetido sem diferenciar maiúsculas: %v", err)
	}
	if _, err := s.SalvarDestinatario(ctx, domain.Destinatario{Nome: " ", Email: "c@x.com"}); !errors.Is(err, ErrInvalido) {
		t.Fatalf("nome vazio: %v", err)
	}
	// Cliente inexistente desfaz tudo: nem a pessoa fica.
	if _, err := s.SalvarDestinatario(ctx, domain.Destinatario{Nome: "Caio", Email: "c@x.com",
		Clientes: []domain.VinculoDestinatario{{ClienteID: 999}}}); !errors.Is(err, ErrInvalido) {
		t.Fatalf("cliente inexistente: %v", err)
	}
	if _, err := s.SalvarDestinatario(ctx, domain.Destinatario{ID: idB, Nome: "Beto", Email: "b@x.com",
		Clientes: []domain.VinculoDestinatario{{ClienteID: dois, Principal: true}}}); err != nil {
		t.Fatal(err)
	}
	lista, err := s.Destinatarios(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Por nome; clientes pelo nome do cliente ("Beta" antes de "Cliente 1").
	if len(lista) != 2 || lista[0].Nome != "Ana" || lista[1].Nome != "Beto" ||
		!reflect.DeepEqual(lista[0].Clientes, []domain.VinculoDestinatario{{ClienteID: dois}, {ClienteID: um, Principal: true}}) ||
		!reflect.DeepEqual(lista[1].Clientes, []domain.VinculoDestinatario{{ClienteID: dois, Principal: true}}) {
		t.Fatalf("lista = %+v", lista)
	}
	// Editar troca os vínculos; sem cliente a pessoa continua cadastrada.
	if _, err := s.SalvarDestinatario(ctx, domain.Destinatario{ID: idB, Nome: "Beto", Email: "b@x.com"}); err != nil {
		t.Fatal(err)
	}
	// Excluir o cliente tira só o vínculo.
	if err := s.ExcluirCliente(ctx, dois); err != nil {
		t.Fatal(err)
	}
	lista, _ = s.Destinatarios(ctx)
	if len(lista) != 2 || lista[1].Clientes == nil || len(lista[1].Clientes) != 0 ||
		!reflect.DeepEqual(lista[0].Clientes, []domain.VinculoDestinatario{{ClienteID: um, Principal: true}}) {
		t.Fatalf("após excluir cliente = %+v", lista)
	}
	if _, err := s.SalvarDestinatario(ctx, domain.Destinatario{ID: 999, Nome: "X", Email: "x@x.com"}); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("atualizar inexistente: %v", err)
	}
	if err := s.ExcluirDestinatario(ctx, idB); err != nil {
		t.Fatal(err)
	}
	if err := s.ExcluirDestinatario(ctx, idB); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("excluir de novo: %v", err)
	}
}

func TestProjetosSistemas(t *testing.T) {
	s, _ := abrir(t)
	nomes, err := s.ProjetosSistemas(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(nomes) != 0 {
		t.Fatalf("lista nova deveria vir vazia: %v", nomes)
	}
	if err := s.SalvarProjetosSistemas(ctx, []string{"QRS", "ABC"}); err != nil {
		t.Fatal(err)
	}
	if nomes, _ = s.ProjetosSistemas(ctx); strings.Join(nomes, ",") != "QRS,ABC" {
		t.Fatalf("após salvar = %v", nomes)
	}
	if err := s.SalvarProjetosSistemas(ctx, []string{"A", "A"}); !errors.Is(err, ErrDuplicado) {
		t.Fatalf("repetido: %v", err)
	}
	if nomes, _ = s.ProjetosSistemas(ctx); strings.Join(nomes, ",") != "QRS,ABC" {
		t.Fatalf("transação não desfeita: %v", nomes)
	}
}

func TestPadraoComLogo(t *testing.T) {
	s, _ := abrir(t)
	p, err := s.Padrao(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.Titulo != "Timesheet" || p.ColunaInicial != "B" || p.JornadaMin != 480 || p.Logo != nil || len(p.Rotulos) != 0 {
		t.Fatalf("padrão inicial = %+v", p)
	}

	p.Projeto, p.Rotulos, p.LogoFundo = "Fulano", map[string]string{"perfil": "Função"}, "#F58220"
	p.Logo = &domain.Logo{Conteudo: []byte("png"), Mime: "image/png"}
	if err := s.SalvarPadrao(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := s.SalvarPadrao(ctx, p); err != nil { // mesma logo: reaproveita
		t.Fatal(err)
	}
	lido, err := s.Padrao(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if lido.Projeto != "Fulano" || lido.Rotulos["perfil"] != "Função" || lido.Logo == nil || string(lido.Logo.Conteudo) != "png" ||
		lido.LogoFundo != "#F58220" {
		t.Fatalf("padrão salvo = %+v", lido)
	}
	var logos int
	s.db.QueryRow(`SELECT count(*) FROM logo`).Scan(&logos)
	if logos != 1 {
		t.Fatalf("logo duplicada: %d", logos)
	}

	lido.Logo, lido.Rotulos = nil, nil
	if err := s.SalvarPadrao(ctx, lido); err != nil {
		t.Fatal(err)
	}
	if sem, _ := s.Padrao(ctx); sem.Logo != nil {
		t.Fatal("logo deveria ter saído do padrão")
	}
	lido.ColunaInicial = "AA"
	if err := s.SalvarPadrao(ctx, lido); !errors.Is(err, ErrInvalido) {
		t.Fatalf("coluna inválida: %v", err)
	}
	if _, err := s.Logo(ctx, 999); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("logo inexistente: %v", err)
	}
}

func TestPreferencias(t *testing.T) {
	s, _ := abrir(t)
	p, err := s.Preferencias(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.LembreteModo != domain.LembreteDesligado || p.LembreteAdiarMin != 30 || p.IniciarComSistema || !p.MostrarBandeja ||
		!p.MinimizarParaBandeja || p.ClienteAtivo != 1 || p.ToastSegundos != 2 {
		t.Fatalf("padrões = %+v", p)
	}
	p.LembreteModo, p.LembreteHorario, p.ClienteAtivo, p.MostrarBandeja, p.ToastSegundos = domain.LembreteHorario, "09:30", 2, false, 5
	if err := s.SalvarPreferencias(ctx, p); err != nil {
		t.Fatal(err)
	}
	if lido, _ := s.Preferencias(ctx); lido != p {
		t.Fatalf("lido = %+v, esperado %+v", lido, p)
	}
	p.LembreteModo = "sempre"
	if err := s.SalvarPreferencias(ctx, p); !errors.Is(err, ErrInvalido) {
		t.Fatalf("modo inválido: %v", err)
	}
	p.LembreteModo, p.ToastSegundos = domain.LembreteDesligado, 31
	if err := s.SalvarPreferencias(ctx, p); !errors.Is(err, ErrInvalido) {
		t.Fatalf("toast 31 s: %v", err)
	}
}

func TestCaminhoPadraoETraduzir(t *testing.T) {
	caminho, err := CaminhoPadrao()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(caminho) != "timesheet.db" || filepath.Base(filepath.Dir(caminho)) != "Timesheet" {
		t.Fatalf("caminho = %s", caminho)
	}
	outro := errors.New("outro")
	if traduzir(outro) != outro {
		t.Fatal("erro que não é do SQLite deve passar igual")
	}
}

func TestSalvarPadraoEProjetos(t *testing.T) {
	s, _ := abrir(t)
	p, err := s.Padrao(ctx)
	if err != nil {
		t.Fatal(err)
	}
	p.Projeto = "Fulano"
	if _, err := s.SalvarPadraoEProjetos(ctx, p, []string{"ABC", "XYZ"}, dia("2026-10-20")); err != nil {
		t.Fatal(err)
	}
	lido, _ := s.Padrao(ctx)
	nomes, _ := s.ProjetosSistemas(ctx)
	if lido.Projeto != "Fulano" || strings.Join(nomes, ",") != "ABC,XYZ" {
		t.Fatalf("padrão = %+v, lista = %v", lido, nomes)
	}

	// Lista inválida desfaz também o padrão.
	p.Projeto = "Outro"
	if _, err := s.SalvarPadraoEProjetos(ctx, p, []string{"A", "A"}, dia("2026-10-20")); !errors.Is(err, ErrDuplicado) {
		t.Fatalf("duplicado = %v", err)
	}
	lido, _ = s.Padrao(ctx)
	if lido.Projeto != "Fulano" {
		t.Fatalf("padrão gravado mesmo com a lista recusada: %+v", lido)
	}
}

// Padrão salvo vale para a planilha em aberto; período encerrado mantém o cabeçalho (RN05).
func TestSalvarPadraoAtualizaPlanilhasEmAberto(t *testing.T) {
	s, _ := abrir(t)
	fechada, err := s.CriarPlanilha(ctx, planilha("2026-09-16", "2026-10-15"), nil)
	if err != nil {
		t.Fatal(err)
	}
	aberta, err := s.CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), nil)
	if err != nil {
		t.Fatal(err)
	}
	// O nome vem da aba Colaborador (RN43); gravado antes, sem mexer nas planilhas.
	if _, err := s.SalvarColaborador(ctx, domain.Colaborador{Nome: "Beltrano"}, dia("2099-01-01")); err != nil {
		t.Fatal(err)
	}
	p, _ := s.Padrao(ctx)
	p.Cabecalho = domain.Cabecalho{Titulo: "Novo", Colaborador: "Beltrano", Projeto: "XYZ", Perfil: "Analista"}
	p.ColunaInicial, p.LogoFundo = "C", "#F58220"
	p.Logo = &domain.Logo{Conteudo: []byte("PNG logo"), Mime: "image/png"}
	n, err := s.SalvarPadraoEProjetos(ctx, p, nil, dia("2026-10-20"))
	if err != nil || n != 1 {
		t.Fatalf("atualizadas = %d, %v", n, err)
	}
	a, _ := s.Planilha(ctx, aberta)
	if a.Cabecalho != p.Cabecalho || a.ColunaInicial != "C" || a.LogoFundo != "#F58220" || a.LogoID == 0 {
		t.Fatalf("aberta = %+v", a)
	}
	f, _ := s.Planilha(ctx, fechada)
	if f.Cabecalho.Colaborador != "Fulano" || f.Cabecalho.Titulo != "Timesheet" || f.LogoID != 0 {
		t.Fatalf("fechada mudou: %+v", f)
	}

	// Remover a logo do padrão também tira da planilha em aberto.
	p.Logo = nil
	if _, err := s.SalvarPadraoEProjetos(ctx, p, nil, dia("2026-11-15")); err != nil {
		t.Fatal(err)
	}
	if a, _ = s.Planilha(ctx, aberta); a.LogoID != 0 {
		t.Fatalf("logo ficou: %+v", a)
	}
}

func TestSalvarDirExportacao(t *testing.T) {
	s, _ := abrir(t)
	if err := s.SalvarDirExportacao(ctx, `C:\Planilhas`); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Padrao(ctx); p.DirExportacao != `C:\Planilhas` {
		t.Fatalf("dir = %q", p.DirExportacao)
	}
}

func TestLancamentosDaData(t *testing.T) {
	s, _ := abrir(t)
	nova := planilha("2026-10-16", "2026-11-15")
	linhas := []domain.Lancamento{
		{Data: dia("2026-10-20"), Ordem: 2, Ticket: "B"},
		{Data: dia("2026-10-20"), Ordem: 1, Ticket: "A"},
		{Data: dia("2026-10-21"), Ordem: 1, Ticket: "C"},
	}
	if _, err := s.CriarPlanilha(ctx, nova, linhas); err != nil {
		t.Fatal(err)
	}
	doDia, err := s.LancamentosDaData(ctx, dia("2026-10-20"))
	if err != nil || len(doDia) != 2 || doDia[0].Ticket != "A" || doDia[1].Ticket != "B" || !doDia[0].Data.Equal(dia("2026-10-20")) {
		t.Fatalf("do dia = %+v, %v", doDia, err)
	}
	if vazio, err := s.LancamentosDaData(ctx, dia("2026-12-25")); err != nil || len(vazio) != 0 {
		t.Fatalf("sem linhas = %+v, %v", vazio, err)
	}
}

// Colaborador é do app: o nome vai ao padrão de todos os clientes e às
// planilhas em aberto de todos eles; as encerradas ficam (RF33, RN43).
func TestColaborador(t *testing.T) {
	s, _ := abrir(t)
	if c, err := s.Colaborador(ctx); err != nil || c != (domain.Colaborador{}) {
		t.Fatalf("banco novo = %+v, %v", c, err)
	}
	beta, err := s.CriarCliente(ctx, "Beta", 0)
	if err != nil {
		t.Fatal(err)
	}
	fechada, _ := s.CriarPlanilha(ctx, planilha("2026-09-16", "2026-10-15"), nil)
	aberta, _ := s.CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), nil)
	abertaBeta, _ := s.DoCliente(beta).CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), nil)
	n, err := s.SalvarColaborador(ctx, domain.Colaborador{Nome: "Beltrano", Email: "b@exemplo.test"}, dia("2026-10-20"))
	if err != nil || n != 2 {
		t.Fatalf("atualizadas = %d, %v", n, err)
	}
	if c, _ := s.Colaborador(ctx); c.Nome != "Beltrano" || c.Email != "b@exemplo.test" {
		t.Fatalf("lido = %+v", c)
	}
	for _, caso := range []struct {
		st   *Store
		id   int64
		nome string
	}{{s, aberta, "Beltrano"}, {s.DoCliente(beta), abertaBeta, "Beltrano"}, {s, fechada, "Fulano"}} {
		if p, _ := caso.st.Planilha(ctx, caso.id); p.Cabecalho.Colaborador != caso.nome {
			t.Errorf("planilha %d: colaborador %q, quer %q", caso.id, p.Cabecalho.Colaborador, caso.nome)
		}
	}
	if p, _ := s.DoCliente(beta).Padrao(ctx); p.Colaborador != "Beltrano" {
		t.Errorf("padrão do Beta = %+v", p.Cabecalho)
	}
	// Mesmo nome de novo: nada a atualizar.
	if n, _ := s.SalvarColaborador(ctx, domain.Colaborador{Nome: "Beltrano"}, dia("2026-10-20")); n != 0 {
		t.Errorf("sem mudança = %d", n)
	}
}

// Como enviar: banco novo no cliente de e-mail do computador; SMTP gravado;
// valor fora do CHECK recusado pelo banco (RF34, RNF15).
func TestEnvio(t *testing.T) {
	s, _ := abrir(t)
	c, err := s.Envio(ctx)
	if err != nil || c != (domain.ConfigEnvio{Modo: "cliente", Porta: 587, Seguranca: "starttls"}) {
		t.Fatalf("banco novo = %+v, %v", c, err)
	}
	smtp := domain.ConfigEnvio{Modo: "smtp", Servidor: "smtp.exemplo.test", Porta: 465, Seguranca: "tls", Usuario: "u"}
	if err := s.SalvarEnvio(ctx, smtp); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Envio(ctx); c != smtp {
		t.Fatalf("lido = %+v", c)
	}
	if err := s.SalvarEnvio(ctx, domain.ConfigEnvio{Modo: "smtp", Porta: 587, Seguranca: "nenhuma"}); !errors.Is(err, ErrInvalido) {
		t.Fatalf("segurança fora do CHECK = %v", err)
	}
}
