package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/zalando/go-keyring"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/jira"
)

type fonteFalsa struct {
	mu        sync.Mutex
	tarefas   []domain.TarefaJira
	erro      error
	consultas int
	creds     []jira.Credencial
}

func (f *fonteFalsa) Conta(_ context.Context, cred jira.Credencial) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.creds = append(f.creds, cred)
	return "Fulano de Tal", f.erro
}

func (f *fonteFalsa) Tarefas(_ context.Context, cred jira.Credencial, jql string) ([]domain.TarefaJira, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.consultas++
	f.creds = append(f.creds, cred)
	return f.tarefas, f.erro
}

func (f *fonteFalsa) total() int { f.mu.Lock(); defer f.mu.Unlock(); return f.consultas }

type cofreFalso struct {
	CofreE2E
	erroLer, erroGravar, erroApagar error
}

func (c *cofreFalso) Ler(cliente int64) (string, error) {
	if c.erroLer != nil {
		return "", c.erroLer
	}
	return c.CofreE2E.Ler(cliente)
}
func (c *cofreFalso) Gravar(cliente int64, t string) error {
	if c.erroGravar != nil {
		return c.erroGravar
	}
	return c.CofreE2E.Gravar(cliente, t)
}
func (c *cofreFalso) Apagar(cliente int64) error {
	if c.erroApagar != nil {
		return c.erroApagar
	}
	return c.CofreE2E.Apagar(cliente)
}

type jiraTeste struct {
	s      *JiraService
	banco  *Banco
	fonte  *fonteFalsa
	cofre  *cofreFalso
	relog  *relogio
	urls   []string
	planil *PlanilhaService
}

func novoJira(t *testing.T) *jiraTeste {
	t.Helper()
	planilhas, banco := novoServico(t)
	jt := &jiraTeste{banco: banco, fonte: &fonteFalsa{}, cofre: &cofreFalso{}, relog: &relogio{}, planil: planilhas}
	jt.relog.ir("2026-10-20 09:00")
	jt.fonte.tarefas = []domain.TarefaJira{
		{Chave: "ABC-2", Resumo: "Revisar XYZ", Situacao: "A fazer", Categoria: domain.CategoriaAFazer},
		{Chave: "ABC-1", Resumo: "[SR-1- ABC] Ajustar relatório", Situacao: "Em andamento", Categoria: domain.CategoriaEmAndamento},
	}
	jt.s = NewJiraService(banco, jt.cofre, jt.fonte, jt.relog.agora, func(u string) error {
		jt.urls = append(jt.urls, u)
		return nil
	})
	return jt
}

func (jt *jiraTeste) ligar(t *testing.T) ConfigJira {
	t.Helper()
	c, err := jt.s.SalvarJira(context.Background(), ConfigJira{Ativo: true, URL: "empresa.atlassian.net/jira", Email: "a@b.com", Token: " segredo "})
	if err != nil {
		t.Fatal(err)
	}
	jt.s.emSegundo.Wait()
	return c
}

func TestJiraPadraoNaoConfigurado(t *testing.T) {
	jt := novoJira(t)
	ctx := context.Background()
	if err := jt.s.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := jt.s.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	c, err := jt.s.Jira(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.Ativo || c.TokenSalvo || c.JQL != domain.JQLPadrao || c.JQLPadrao != domain.JQLPadrao || c.Situacao.Estado != domain.JiraNaoConfigurado {
		t.Errorf("padrão = %+v", c)
	}
	if jt.fonte.total() != 0 {
		t.Error("desligado não consulta")
	}
	sug, err := jt.s.AtualizarSugestoes(ctx, true)
	if err != nil || len(sug.Jira) != 0 || sug.Situacao.Estado != domain.JiraNaoConfigurado {
		t.Errorf("sugestões desligado = %+v, %v", sug, err)
	}
}

func TestSalvarJiraEConsultar(t *testing.T) {
	jt := novoJira(t)
	ctx := context.Background()
	c := jt.ligar(t)
	if c.URL != "https://empresa.atlassian.net" || !c.TokenSalvo || c.Token != "" {
		t.Fatalf("salvo = %+v", c)
	}
	if token, _ := jt.cofre.Ler(1); token != "segredo" {
		t.Errorf("cofre = %q", token)
	}
	if c.Situacao.Estado != domain.JiraConectado && c.Situacao.Estado != JiraConsultando {
		t.Errorf("situação = %+v", c.Situacao)
	}
	if jt.fonte.total() != 1 || jt.fonte.creds[0] != (jira.Credencial{URL: "https://empresa.atlassian.net", Email: "a@b.com", Token: "segredo"}) {
		t.Fatalf("consulta = %d %+v", jt.fonte.total(), jt.fonte.creds)
	}

	// Projeto do resumo (RN18), atividade = resumo (RN19), em andamento primeiro (RN17).
	padrao := NewPadraoService(jt.banco, agoraTeste)
	if _, err := padrao.SalvarProjetosSistemas(ctx, []string{"ABC", "XYZ"}); err != nil {
		t.Fatal(err)
	}
	sug, err := jt.s.Sugestoes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sug.Jira) != 2 || sug.Jira[0].Ticket != "ABC-1" || sug.Jira[0].ProjetoSistema != "ABC" ||
		sug.Jira[0].Atividade != "[SR-1- ABC] Ajustar relatório" || sug.Jira[1].ProjetoSistema != "XYZ" {
		t.Errorf("sugestões = %+v", sug.Jira)
	}
	if sug.Situacao.Estado != domain.JiraConectado || sug.Situacao.UltimaBoa != "2026-10-20T09:00:00Z" {
		t.Errorf("situação = %+v", sug.Situacao)
	}

	// Menos de 15 min: abrir a edição não consulta; forçar consulta.
	jt.relog.ir("2026-10-20 09:10")
	if _, err := jt.s.AtualizarSugestoes(ctx, false); err != nil || jt.fonte.total() != 1 {
		t.Errorf("recente = %d, %v", jt.fonte.total(), err)
	}
	if _, err := jt.s.AtualizarSugestoes(ctx, true); err != nil || jt.fonte.total() != 2 {
		t.Errorf("forçado = %d, %v", jt.fonte.total(), err)
	}
	jt.relog.ir("2026-10-20 09:30")
	if _, err := jt.s.AtualizarSugestoes(ctx, false); err != nil || jt.fonte.total() != 3 {
		t.Errorf("passados 15 min = %d, %v", jt.fonte.total(), err)
	}

	// Salvar sem token novo mantém o salvo.
	if c, err := jt.s.SalvarJira(ctx, ConfigJira{Ativo: true, URL: "https://empresa.atlassian.net", Email: "a@b.com", JQL: "project = ABC"}); err != nil || !c.TokenSalvo || c.JQL != "project = ABC" {
		t.Errorf("sem token novo = %+v, %v", c, err)
	}
	jt.s.emSegundo.Wait()
}

func TestJiraSemRespostaGuardaUltimaBoa(t *testing.T) {
	jt := novoJira(t)
	ctx := context.Background()
	jt.ligar(t)
	jt.fonte.erro = errors.New("Jira sem resposta (tempo limite)")
	jt.fonte.erro = errors.Join(domain.ErrJiraSemResposta)
	jt.relog.ir("2026-10-20 11:00")
	sug, err := jt.s.AtualizarSugestoes(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if sug.Situacao.Estado != domain.JiraSemResposta || sug.Situacao.UltimaBoa != "2026-10-20T09:00:00Z" || sug.Situacao.Em != "2026-10-20T11:00:00Z" {
		t.Errorf("situação = %+v", sug.Situacao)
	}
	if len(sug.Jira) != 2 {
		t.Errorf("última consulta guardada some: %+v", sug.Jira)
	}
	jt.fonte.erro = domain.ErrJiraTokenInvalido
	if sug, _ := jt.s.AtualizarSugestoes(ctx, true); sug.Situacao.Estado != domain.JiraTokenInvalido {
		t.Errorf("401 = %+v", sug.Situacao)
	}
}

func TestTestarConexao(t *testing.T) {
	jt := novoJira(t)
	ctx := context.Background()
	if _, err := jt.s.TestarConexao(ctx, ConfigJira{URL: "x.net", Email: "a@b.com"}); !errors.Is(err, domain.ErrJiraIncompleto) {
		t.Errorf("sem token = %v", err)
	}
	if _, err := jt.s.TestarConexao(ctx, ConfigJira{URL: "http://x.net"}); !errors.Is(err, domain.ErrURLJiraHTTP) {
		t.Errorf("http = %v", err)
	}
	msg, err := jt.s.TestarConexao(ctx, ConfigJira{URL: "x.net", Email: "a@b.com", Token: "novo"})
	if err != nil || msg != "Conectado como Fulano de Tal" || jt.fonte.creds[0].Token != "novo" {
		t.Fatalf("TestarConexao = %q, %v", msg, err)
	}
	jt.ligar(t)
	casos := []struct {
		erro  error
		texto string
	}{
		{domain.ErrJiraTokenInvalido, "Token inválido ou expirado"},
		{domain.ErrJiraSemAcesso, "Sem acesso ao site"},
		{errors.Join(domain.ErrJiraSemResposta), "Jira sem resposta"},
	}
	for _, c := range casos {
		jt.fonte.erro = c.erro
		_, err := jt.s.TestarConexao(ctx, ConfigJira{URL: "x.net", Email: "a@b.com"}) // usa o token salvo
		if err == nil || !strings.HasPrefix(err.Error(), c.texto) || strings.Contains(err.Error(), "segredo") {
			t.Errorf("%v = %v", c.erro, err)
		}
	}
	if got := erroParaTela(errFmt("Jira sem resposta (tempo limite)")); got.Error() != "Jira sem resposta (tempo limite)" {
		t.Errorf("detalhe = %v", got)
	}
	c, _ := jt.s.Jira(ctx)
	if c.Situacao.Estado != domain.JiraSemResposta {
		t.Errorf("situação após teste = %+v", c.Situacao)
	}
}

type erroTexto string

func (e erroTexto) Error() string { return string(e) }
func errFmt(s string) error       { return erroTexto(s) }

func TestRemoverTokenEFalhasDoCofre(t *testing.T) {
	jt := novoJira(t)
	ctx := context.Background()
	jt.ligar(t)
	c, err := jt.s.RemoverToken(ctx)
	if err != nil || c.TokenSalvo || c.Ativo || c.Situacao.Estado != domain.JiraNaoConfigurado {
		t.Fatalf("RemoverToken = %+v, %v", c, err)
	}
	jt.cofre.erroApagar = errors.New("negado")
	if _, err := jt.s.RemoverToken(ctx); err == nil {
		t.Error("falha ao apagar")
	}
	jt.cofre.erroGravar = errors.New("negado")
	if _, err := jt.s.SalvarJira(ctx, ConfigJira{Ativo: true, URL: "x.net", Email: "a@b.com", Token: "t"}); err == nil {
		t.Error("falha ao gravar")
	}
	if c, _ := jt.s.Jira(ctx); c.Ativo {
		t.Error("falha ao gravar o token não pode ligar o Jira")
	}
	if _, err := jt.s.SalvarJira(ctx, ConfigJira{Ativo: true, URL: "x.net", Email: "a@b.com"}); !errors.Is(err, domain.ErrJiraIncompleto) {
		t.Errorf("ligado sem token = %v", err)
	}
	jt.cofre.erroLer = errors.New("cofre trancado")
	if _, err := jt.s.Jira(ctx); err == nil {
		t.Error("Jira com cofre ilegível")
	}
	if _, err := jt.s.SalvarJira(ctx, ConfigJira{}); err == nil {
		t.Error("SalvarJira com cofre ilegível")
	}
	if _, err := jt.s.TestarConexao(ctx, ConfigJira{URL: "x.net", Email: "a@b.com"}); err == nil {
		t.Error("TestarConexao com cofre ilegível")
	}
	if sug, err := jt.s.Sugestoes(ctx); err != nil || sug.Situacao.Estado != domain.JiraNaoConfigurado {
		t.Errorf("Sugestões com cofre ilegível não trava: %+v, %v", sug, err)
	}
	if err := jt.s.consultar(ctx); err == nil {
		t.Error("consultar com cofre ilegível")
	}
	if err := jt.s.AbrirPaginaTokens(); err != nil || jt.urls[0] != domain.PaginaTokensAtlassian {
		t.Errorf("AbrirPaginaTokens = %v %v", jt.urls, err)
	}
}

func TestJiraRecentesEBancoFechado(t *testing.T) {
	jt := novoJira(t)
	ctx := context.Background()
	nova, err := jt.planil.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	linha := painelDe(t, jt.planil, nova.ID).Linhas[0]
	linha.Ticket, linha.ProjetoSistema, linha.Atividade = "ABC-1", "Portal", "Reunião"
	if _, err := jt.planil.SalvarLinha(ctx, linha); err != nil {
		t.Fatal(err)
	}
	jt.fonte.tarefas[1].Resumo = "sem projeto no resumo"
	jt.ligar(t)
	sug, err := jt.s.Sugestoes(ctx)
	if err != nil || len(sug.Recentes) != 1 || sug.Recentes[0] != (SugestaoTicket{Ticket: "ABC-1", Resumo: "Reunião", ProjetoSistema: "Portal", Atividade: "Reunião"}) {
		t.Fatalf("recentes = %+v, %v", sug.Recentes, err)
	}
	if sug.Jira[0].ProjetoSistema != "Portal" {
		t.Errorf("sem termo no resumo, último usado com o ticket (RN18): %+v", sug.Jira[0])
	}

	fechado := NewJiraService(NewBanco(nil), &CofreE2E{}, &fonteFalsa{}, time.Now, nil)
	if _, err := fechado.Jira(ctx); !errors.Is(err, errBancoFechado) {
		t.Errorf("Jira = %v", err)
	}
	if _, err := fechado.Sugestoes(ctx); !errors.Is(err, errBancoFechado) {
		t.Errorf("Sugestoes = %v", err)
	}
	if err := fechado.consultar(ctx); !errors.Is(err, errBancoFechado) {
		t.Errorf("consultar = %v", err)
	}
	fechado.AtualizarEmSegundoPlano()
	fechado.emSegundo.Wait()
}

type chaveiroFalso struct {
	dados map[string]string
	erro  error
}

func (c *chaveiroFalso) Get(s, k string) (string, error) {
	if c.erro != nil {
		return "", c.erro
	}
	v, ok := c.dados[s+"/"+k]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}
func (c *chaveiroFalso) Set(s, k, v string) error { c.dados[s+"/"+k] = v; return c.erro }
func (c *chaveiroFalso) Delete(s, k string) error {
	if _, ok := c.dados[s+"/"+k]; !ok {
		return keyring.ErrNotFound
	}
	delete(c.dados, s+"/"+k)
	return c.erro
}

func TestCofreKeyring(t *testing.T) {
	ch := &chaveiroFalso{dados: map[string]string{}}
	c := &CofreKeyring{cofre: ch}
	if v, err := c.Ler(1); v != "" || err != nil {
		t.Fatalf("vazio = %q, %v", v, err)
	}
	// Cliente 1 na conta de antes dos clientes (RN29); os outros, cada um na sua.
	if err := c.Gravar(1, "segredo"); err != nil || ch.dados["Timesheet/jira"] != "segredo" {
		t.Fatalf("Gravar = %v %v", err, ch.dados)
	}
	if err := c.Gravar(2, "outro"); err != nil || ch.dados["Timesheet/jira-cliente-2"] != "outro" {
		t.Fatalf("Gravar cliente 2 = %v %v", err, ch.dados)
	}
	if v, _ := c.Ler(1); v != "segredo" {
		t.Errorf("Ler = %q", v)
	}
	if err := c.Apagar(1); err != nil {
		t.Fatal(err)
	}
	if err := c.Apagar(1); err != nil {
		t.Errorf("apagar de novo = %v", err)
	}
	if v, _ := c.Ler(2); v != "outro" {
		t.Errorf("apagar o cliente 1 mexeu no 2: %q", v)
	}
	ch.erro = errors.New("negado")
	if _, err := c.Ler(1); err == nil {
		t.Error("erro ao ler")
	}
	ch.dados["Timesheet/jira"] = "x"
	if err := c.Apagar(1); err == nil {
		t.Error("erro ao apagar")
	}
	if NewCofreKeyring() == nil {
		t.Error("NewCofreKeyring")
	}
}

func TestFonteJiraE2E(t *testing.T) {
	f := FonteJiraE2E{Agora: agoraTeste}
	ctx := context.Background()
	if nome, err := f.Conta(ctx, jira.Credencial{Token: TokenE2EValido}); err != nil || nome != "Pessoa E2E" {
		t.Errorf("Conta = %q, %v", nome, err)
	}
	tarefas, err := f.Tarefas(ctx, jira.Credencial{Token: TokenE2EValido}, "")
	if err != nil || len(tarefas) != 3 || tarefas[0].Chave != "E2E-1" {
		t.Errorf("Tarefas = %+v, %v", tarefas, err)
	}
	if _, err := f.Conta(ctx, jira.Credencial{Token: TokenE2EVencido}); !errors.Is(err, domain.ErrJiraTokenInvalido) {
		t.Errorf("vencido = %v", err)
	}
	if _, err := f.Tarefas(ctx, jira.Credencial{Token: "outro"}, ""); !errors.Is(err, domain.ErrJiraSemResposta) {
		t.Errorf("outro = %v", err)
	}
}
