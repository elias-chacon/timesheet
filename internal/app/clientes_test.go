package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

func TestClientesSeparamTudo(t *testing.T) {
	jt := novoJira(t)
	ctx := context.Background()
	clientes := NewClienteService(jt.banco, jt.s)
	padrao := NewPadraoService(jt.banco, agoraTeste)

	inicial, err := clientes.Clientes(ctx)
	if err != nil || len(inicial.Clientes) != 1 || inicial.Selecionado != 1 {
		t.Fatalf("inicial = %+v, %v", inicial, err)
	}
	// Cliente 1 com padrão, planilha com ticket e Jira ligado.
	c, _ := padrao.Padrao(ctx)
	nomearColaborador(t, jt.banco, "Fulano")
	c.Projeto, c.Perfil, c.ProjetosSistemas = "ABC", "Dev", []string{"ABC"}
	if _, err := padrao.SalvarPadrao(ctx, c); err != nil {
		t.Fatal(err)
	}
	p1, _ := jt.planil.NovaPlanilha(ctx)
	linha := painelDe(t, jt.planil, p1.ID).Linhas[4]
	linha.Ticket = "ABC-1"
	if _, err := jt.planil.SalvarLinha(ctx, linha); err != nil {
		t.Fatal(err)
	}
	jt.ligar(t)

	xyz, err := clientes.Criar(ctx, "  XYZ  ", true)
	if err != nil {
		t.Fatal(err)
	}
	if lista, _ := clientes.Clientes(ctx); lista.Selecionado != 1 || len(lista.Clientes) != 2 || lista.Clientes[0].Planilhas != 1 {
		t.Fatalf("criar não troca o selecionado: %+v", lista)
	}
	if _, err := clientes.Selecionar(ctx, xyz); err != nil {
		t.Fatal(err)
	}

	// No XYZ: padrão copiado, mas sem planilhas, Projetos/Sistemas, Recentes nem Jira.
	if c, _ := padrao.Padrao(ctx); c.Projeto != "ABC" || len(c.ProjetosSistemas) != 0 {
		t.Errorf("padrão do XYZ = %+v", c)
	}
	if ps, _ := jt.planil.Planilhas(ctx); len(ps) != 0 {
		t.Errorf("planilhas do XYZ = %+v", ps)
	}
	if _, err := jt.planil.Painel(ctx, p1.ID); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Errorf("painel da planilha do cliente 1 pelo XYZ: %v", err)
	}
	if j, _ := jt.s.Jira(ctx); j.Ativo || j.TokenSalvo || j.Situacao.Estado != domain.JiraNaoConfigurado {
		t.Errorf("Jira do XYZ = %+v", j)
	}
	if sug, _ := jt.s.Sugestoes(ctx); len(sug.Recentes) != 0 || len(sug.Jira) != 0 {
		t.Errorf("sugestões do XYZ = %+v", sug)
	}
	// Mesmo período no XYZ.
	if p2, err := jt.planil.NovaPlanilha(ctx); err != nil || p2.Inicio != p1.Inicio {
		t.Fatalf("mesmo período no XYZ: %+v, %v", p2, err)
	}

	// De volta ao cliente 1: tudo como estava.
	if _, err := clientes.Selecionar(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if l := linhaDe(t, painelDe(t, jt.planil, p1.ID), linha.Data); l[0].Ticket != "ABC-1" {
		t.Errorf("linha do cliente 1 = %+v", l)
	}
	if j, _ := jt.s.Jira(ctx); !j.Ativo || !j.TokenSalvo {
		t.Errorf("Jira do cliente 1 = %+v", j)
	}
	if _, err := clientes.Selecionar(ctx, 999); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Errorf("selecionar inexistente: %v", err)
	}
}

func TestClienteLembradoAoAbrir(t *testing.T) {
	ctx := context.Background()
	caminho := filepath.Join(t.TempDir(), "timesheet.db")
	abrir := func() *Banco {
		b := NewBanco(func(ctx context.Context) (*store.Store, error) { return store.Abrir(ctx, caminho) })
		if err := b.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
			t.Fatal(err)
		}
		return b
	}
	b := abrir()
	clientes := NewClienteService(b, nil)
	xyz, err := clientes.Criar(ctx, "XYZ", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := clientes.Selecionar(ctx, xyz); err != nil {
		t.Fatal(err)
	}
	b.ServiceShutdown()

	b = abrir()
	if b.clienteSelecionado() != xyz {
		t.Fatalf("reabrir voltou ao cliente %d, esperado %d", b.clienteSelecionado(), xyz)
	}
	// Preferência apontando para cliente que não existe mais: o primeiro da lista.
	g, _ := b.global()
	p, _ := g.Preferencias(ctx)
	p.ClienteAtivo = 999
	if err := g.SalvarPreferencias(ctx, p); err != nil {
		t.Fatal(err)
	}
	b.ServiceShutdown()
	b = abrir()
	defer b.ServiceShutdown()
	if b.clienteSelecionado() != 1 {
		t.Fatalf("cliente inexistente: selecionado %d", b.clienteSelecionado())
	}
	if g, _ := b.global(); g != nil {
		if p, _ := g.Preferencias(ctx); p.ClienteAtivo != 1 {
			t.Errorf("preferência não corrigida: %d", p.ClienteAtivo)
		}
	}
}

func TestCriarRenomearExcluirCliente(t *testing.T) {
	jt := novoJira(t)
	ctx := context.Background()
	clientes := NewClienteService(jt.banco, jt.s)

	if _, err := clientes.Criar(ctx, " ", false); !errors.Is(err, domain.ErrNomeCliente) {
		t.Errorf("nome vazio: %v", err)
	}
	xyz, err := clientes.Criar(ctx, "XYZ", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := clientes.Criar(ctx, "xyz", false); !errors.Is(err, ErrClienteRepetido) {
		t.Errorf("nome repetido: %v", err)
	}
	if err := clientes.Renomear(ctx, xyz, "Cliente 1"); !errors.Is(err, ErrClienteRepetido) {
		t.Errorf("renomear para nome de outro: %v", err)
	}
	if err := clientes.Renomear(ctx, xyz, " Empresa  XYZ "); err != nil {
		t.Fatal(err)
	}

	// Token do XYZ no cofre; excluir o XYZ selecionado apaga o token e volta ao cliente 1.
	if _, err := clientes.Selecionar(ctx, xyz); err != nil {
		t.Fatal(err)
	}
	jt.ligar(t)
	if tk, _ := jt.cofre.Ler(xyz); tk != "segredo" {
		t.Fatalf("token do XYZ = %q", tk)
	}
	lista, err := clientes.Excluir(ctx, xyz)
	if err != nil {
		t.Fatal(err)
	}
	if lista.Selecionado != 1 || len(lista.Clientes) != 1 || jt.banco.clienteSelecionado() != 1 {
		t.Fatalf("depois de excluir = %+v", lista)
	}
	if tk, _ := jt.cofre.Ler(xyz); tk != "" {
		t.Errorf("token do cliente excluído ficou no cofre")
	}
	if _, err := clientes.Excluir(ctx, 1); !errors.Is(err, ErrUltimoCliente) {
		t.Errorf("excluir o último: %v", err)
	}

	// Falha ao apagar o token: o cliente sai e o erro avisa.
	outro, _ := clientes.Criar(ctx, "Outro", false)
	jt.cofre.erroApagar = errors.New("negado")
	if _, err := clientes.Excluir(ctx, outro); err == nil {
		t.Error("falha do cofre deveria avisar")
	}
	if lista, _ := clientes.Clientes(ctx); len(lista.Clientes) != 1 {
		t.Errorf("cliente deveria ter saído: %+v", lista)
	}
}

func TestExportarComVariosClientes(t *testing.T) {
	s, _, escolha, _, id := novaExportacao(t)
	ctx := context.Background()
	clientes := NewClienteService(s.banco, nil)
	if err := clientes.Renomear(ctx, 1, "Empresa ABC"); err != nil {
		t.Fatal(err)
	}
	if _, err := clientes.Criar(ctx, "XYZ", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ExportarPlanilha(ctx, id, false, 0); err != nil {
		t.Fatal(err)
	}
	if escolha.nome != "timesheet-empresa-abc-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx" {
		t.Fatalf("nome com cliente = %q", escolha.nome)
	}
}

func TestClienteBancoFechado(t *testing.T) {
	s := NewClienteService(NewBanco(nil), nil)
	ctx := context.Background()
	if _, err := s.Clientes(ctx); !errors.Is(err, errBancoFechado) {
		t.Errorf("Clientes = %v", err)
	}
	if _, err := s.Criar(ctx, "X", false); !errors.Is(err, errBancoFechado) {
		t.Errorf("Criar = %v", err)
	}
	if err := s.Renomear(ctx, 1, "X"); !errors.Is(err, errBancoFechado) {
		t.Errorf("Renomear = %v", err)
	}
	if _, err := s.Excluir(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Errorf("Excluir = %v", err)
	}
	if _, err := s.Selecionar(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Errorf("Selecionar = %v", err)
	}
}

// RN30: cada projeto (cliente) com a sua nomenclatura; sem modelo, a RN08.
func TestExportarComModeloDoCliente(t *testing.T) {
	s, _, escolha, _, id := novaExportacao(t)
	ctx := context.Background()
	if err := NewClienteService(s.banco, nil).Renomear(ctx, 1, "Projeto A"); err != nil {
		t.Fatal(err)
	}
	padrao := NewPadraoService(s.banco, agoraTeste)
	c, _ := padrao.Padrao(ctx)
	c.ModeloArquivo = "TS_{colaborador:_}_{inicio:aaaamm}_{cliente:slug}"
	if _, err := padrao.SalvarPadrao(ctx, c); err != nil {
		t.Fatal(err)
	}
	if lido, _ := padrao.Padrao(ctx); lido.ModeloArquivo != c.ModeloArquivo {
		t.Fatalf("modelo lido = %q", lido.ModeloArquivo)
	}
	if _, err := s.ExportarPlanilha(ctx, id, false, 0); err != nil {
		t.Fatal(err)
	}
	// Um cliente só: o modelo usa o nome mesmo assim (a RN08 o omitiria).
	if escolha.nome != "TS_Fulano_de_Tal_202610_projeto-a.xlsx" {
		t.Fatalf("nome pelo modelo = %q", escolha.nome)
	}
	previa, err := s.PreviaDoNome(ctx, "{cliente}-{fim:mm-aaaa}")
	if err != nil || previa != "Projeto A-11-2026.xlsx" {
		t.Errorf("prévia = %q, %v", previa, err)
	}
	if previa, err := s.PreviaDoNome(ctx, ""); err != nil || previa != "timesheet-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx" {
		t.Errorf("prévia sem modelo = %q, %v", previa, err)
	}
	if _, err := s.PreviaDoNome(ctx, "{nada}"); !errors.Is(err, domain.ErrModeloArquivo) {
		t.Errorf("prévia com modelo inválido = %v", err)
	}
	c.ModeloArquivo = "a/b"
	if _, err := padrao.SalvarPadrao(ctx, c); !errors.Is(err, domain.ErrModeloArquivo) {
		t.Errorf("salvar modelo inválido = %v", err)
	}

	// Cliente novo, sem planilha: prévia com o período de hoje e o cabeçalho copiado.
	b, err := NewClienteService(s.banco, nil).Criar(ctx, "Projeto B", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewClienteService(s.banco, nil).Selecionar(ctx, b); err != nil {
		t.Fatal(err)
	}
	previa, err = s.PreviaDoNome(ctx, "{cliente:_}-{colaborador:slug}-{inicio}")
	if err != nil || previa != "Projeto_B-fulano-de-tal-"+domain.PeriodoNoDia(agoraTeste(), 16).Inicio.Format("2006-01-02")+".xlsx" {
		t.Errorf("prévia sem planilha = %q, %v", previa, err)
	}
}
