package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/jira"
	"github.com/elias-chacon/timesheet/internal/store"
)

// JiraConsultando é a situação enquanto a primeira consulta da sessão não volta.
const JiraConsultando = "consultando"

// intervaloSugestoes: abrir a edição só consulta de novo depois disso (DT-10).
const intervaloSugestoes = 15 * time.Minute

// maxRecentes é o tamanho do grupo Recentes (RF19).
const maxRecentes = 10

// Cofre guarda o token do Jira no cofre de senhas do sistema (RN20).
type Cofre interface {
	Ler() (string, error) // "" = sem token
	Gravar(token string) error
	Apagar() error
}

// FonteJira consulta o Jira (internal/jira; dublê no e2e).
type FonteJira interface {
	Conta(ctx context.Context, cred jira.Credencial) (string, error)
	Tarefas(ctx context.Context, cred jira.Credencial, jql string) ([]domain.TarefaJira, error)
}

// SituacaoJira é a situação mostrada na aba Jira e nas sugestões (RN22).
type SituacaoJira struct {
	Estado    string `json:"estado"`    // domain.Jira* ou JiraConsultando
	Em        string `json:"em"`        // RFC3339 da última tentativa; "" = nenhuma
	UltimaBoa string `json:"ultimaBoa"` // RFC3339 da última consulta guardada
	Detalhe   string `json:"detalhe"`   // motivo técnico curto, sem segredo
}

// ConfigJira é a aba Jira (RF18). Token só vem da tela; nunca volta para ela.
type ConfigJira struct {
	Ativo      bool         `json:"ativo"`
	URL        string       `json:"url"`
	Email      string       `json:"email"`
	JQL        string       `json:"jql"`
	Token      string       `json:"token"` // entrada: novo token; vazio = manter o salvo
	TokenSalvo bool         `json:"tokenSalvo"`
	JQLPadrao  string       `json:"jqlPadrao"`
	Situacao   SituacaoJira `json:"situacao"`
}

// SugestaoTicket é uma opção do campo Ticket (RF19).
type SugestaoTicket struct {
	Ticket         string `json:"ticket"`
	Resumo         string `json:"resumo"`
	Situacao       string `json:"situacao"`
	Categoria      string `json:"categoria"`
	ProjetoSistema string `json:"projetoSistema"` // RN18
	Atividade      string `json:"atividade"`      // RN19
}

// Sugestoes são os grupos Jira e Recentes do campo Ticket (RF19).
type Sugestoes struct {
	Situacao SituacaoJira     `json:"situacao"`
	Jira     []SugestaoTicket `json:"jira"`
	Recentes []SugestaoTicket `json:"recentes"`
}

// JiraService liga a aba Jira e as sugestões do Ticket (RF18–RF20, DT-10).
// Nada aqui trava a tela: a consulta tem tempo limite e falha vira situação (RN21).
type JiraService struct {
	banco    *Banco
	cofre    Cofre
	fonte    FonteJira
	agora    func() time.Time
	abrirURL func(string) error

	mu        sync.Mutex
	estado    string
	em        time.Time
	detalhe   string
	consulta  sync.Mutex // uma consulta por vez
	emSegundo sync.WaitGroup
}

// NewJiraService cria o serviço; produção passa o go-keyring, internal/jira e
// o navegador padrão do Wails.
func NewJiraService(banco *Banco, cofre Cofre, fonte FonteJira, agora func() time.Time, abrirURL func(string) error) *JiraService {
	return &JiraService{banco: banco, cofre: cofre, fonte: fonte, agora: agora, abrirURL: abrirURL}
}

// ServiceStartup consulta o Jira em segundo plano ao abrir o app (depois do banco).
func (s *JiraService) ServiceStartup(context.Context, application.ServiceOptions) error {
	s.AtualizarEmSegundoPlano()
	return nil
}

// ServiceShutdown espera a consulta em andamento (no máximo o tempo limite).
func (s *JiraService) ServiceShutdown() error {
	s.emSegundo.Wait()
	return nil
}

// Jira devolve a aba Jira com a situação atual (RF18, RN22).
func (s *JiraService) Jira(ctx context.Context) (ConfigJira, error) {
	st, err := s.banco.store()
	if err != nil {
		return ConfigJira{}, err
	}
	p, err := st.Preferencias(ctx)
	if err != nil {
		return ConfigJira{}, err
	}
	token, err := s.cofre.Ler()
	if err != nil {
		return ConfigJira{}, fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
	}
	situacao, err := s.situacao(ctx, st, p, token != "")
	if err != nil {
		return ConfigJira{}, err
	}
	return ConfigJira{Ativo: p.JiraAtivo, URL: p.JiraURL, Email: p.JiraEmail, JQL: p.JiraJQL,
		TokenSalvo: token != "", JQLPadrao: domain.JQLPadrao, Situacao: situacao}, nil
}

// SalvarJira valida (RN23), grava o token novo no cofre (RN20) e as
// preferências; ligado, consulta em segundo plano.
func (s *JiraService) SalvarJira(ctx context.Context, c ConfigJira) (ConfigJira, error) {
	salvo, err := s.cofre.Ler()
	if err != nil {
		return ConfigJira{}, fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
	}
	novo := strings.TrimSpace(c.Token)
	_, err = s.banco.atualizarPreferencias(ctx, func(p domain.Preferencias) (domain.Preferencias, error) {
		p.JiraAtivo, p.JiraURL, p.JiraEmail, p.JiraJQL = c.Ativo, c.URL, c.Email, c.JQL
		p, err := domain.PrepararJira(p, novo != "" || salvo != "")
		if err != nil {
			return p, err
		}
		if novo != "" {
			if err := s.cofre.Gravar(novo); err != nil {
				return p, fmt.Errorf("não foi possível gravar o token no cofre de senhas: %w", err)
			}
		}
		return p, nil
	})
	if err != nil {
		return ConfigJira{}, err
	}
	if novo != "" {
		s.marcar("", time.Time{}, "") // token novo: situação anterior não vale
	}
	s.AtualizarEmSegundoPlano()
	return s.Jira(ctx)
}

// RemoverToken apaga o token do cofre e desliga o Jira (ligado exige token, RF18).
func (s *JiraService) RemoverToken(ctx context.Context) (ConfigJira, error) {
	if err := s.cofre.Apagar(); err != nil {
		return ConfigJira{}, fmt.Errorf("não foi possível apagar o token do cofre de senhas: %w", err)
	}
	if _, err := s.banco.atualizarPreferencias(ctx, func(p domain.Preferencias) (domain.Preferencias, error) {
		p.JiraAtivo = false
		return p, nil
	}); err != nil {
		return ConfigJira{}, err
	}
	s.marcar("", time.Time{}, "")
	return s.Jira(ctx)
}

// TestarConexao confere URL, e-mail e token da tela (ou o token salvo) e diz
// de quem é a conta (RF18); falha vira a mensagem da situação (RN22).
func (s *JiraService) TestarConexao(ctx context.Context, c ConfigJira) (string, error) {
	url, err := domain.NormalizarURLJira(c.URL)
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(c.Token)
	if token == "" {
		if token, err = s.cofre.Ler(); err != nil {
			return "", fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
		}
	}
	email := strings.TrimSpace(c.Email)
	if url == "" || email == "" || token == "" {
		return "", domain.ErrJiraIncompleto
	}
	ctx, cancelar := context.WithTimeout(ctx, jira.TempoLimite)
	defer cancelar()
	nome, err := s.fonte.Conta(ctx, jira.Credencial{URL: url, Email: email, Token: token})
	s.marcar(domain.SituacaoDoErro(err), s.agora(), detalhe(err))
	if err != nil {
		return "", erroParaTela(err)
	}
	return "Conectado como " + nome, nil
}

// Sugestoes devolve na hora o que está guardado: última consulta e Recentes (RN21).
func (s *JiraService) Sugestoes(ctx context.Context) (Sugestoes, error) {
	st, err := s.banco.store()
	if err != nil {
		return Sugestoes{}, err
	}
	p, err := st.Preferencias(ctx)
	if err != nil {
		return Sugestoes{}, err
	}
	token, _ := s.cofre.Ler() // cofre ilegível = sem Jira, sem travar a edição
	situacao, err := s.situacao(ctx, st, p, token != "")
	if err != nil {
		return Sugestoes{}, err
	}
	projetos, err := st.ProjetosSistemas(ctx)
	if err != nil {
		return Sugestoes{}, err
	}
	recentes, err := st.TicketsRecentes(ctx, maxRecentes)
	if err != nil {
		return Sugestoes{}, err
	}
	ultimo := map[string]string{}
	r := Sugestoes{Situacao: situacao, Jira: []SugestaoTicket{}, Recentes: []SugestaoTicket{}}
	for _, t := range recentes {
		ultimo[t.Ticket] = t.ProjetoSistema
		r.Recentes = append(r.Recentes, SugestaoTicket{Ticket: t.Ticket, Resumo: t.Atividade,
			ProjetoSistema: t.ProjetoSistema, Atividade: t.Atividade})
	}
	if domain.JiraLigado(p, token != "") {
		tarefas, _, err := st.TarefasJira(ctx)
		if err != nil {
			return Sugestoes{}, err
		}
		for _, t := range tarefas {
			r.Jira = append(r.Jira, SugestaoTicket{Ticket: t.Chave, Resumo: t.Resumo, Situacao: t.Situacao,
				Categoria: t.Categoria, ProjetoSistema: domain.ProjetoSugerido(t.Resumo, projetos, ultimo[t.Chave]),
				Atividade: t.Resumo})
		}
	}
	return r, nil
}

// AtualizarSugestoes consulta o Jira (forcar = botão Atualizar; senão só se
// a última tentativa passou de 15 min) e devolve as sugestões (RF19).
func (s *JiraService) AtualizarSugestoes(ctx context.Context, forcar bool) (Sugestoes, error) {
	s.mu.Lock()
	recente := !s.em.IsZero() && s.agora().Sub(s.em) < intervaloSugestoes
	s.mu.Unlock()
	if forcar || !recente {
		if err := s.consultar(ctx); err != nil && !errors.Is(err, errSemJira) {
			log.Printf("jira: %v", err)
		}
	}
	return s.Sugestoes(ctx)
}

// AtualizarEmSegundoPlano consulta sem ninguém esperar (toast, salvar a aba, abrir o app).
func (s *JiraService) AtualizarEmSegundoPlano() {
	s.emSegundo.Add(1)
	go func() {
		defer s.emSegundo.Done()
		if err := s.consultar(context.Background()); err != nil && !errors.Is(err, errSemJira) {
			log.Printf("jira: %v", err)
		}
	}()
}

// AbrirPaginaTokens abre a página de tokens da Atlassian no navegador padrão (RF20, RN24).
func (s *JiraService) AbrirPaginaTokens() error {
	return s.abrirURL(domain.PaginaTokensAtlassian)
}

var errSemJira = errors.New("jira desligado ou incompleto")

// consultar busca as tasks com tempo limite e guarda o resultado (RN21).
func (s *JiraService) consultar(ctx context.Context) error {
	s.consulta.Lock()
	defer s.consulta.Unlock()
	st, err := s.banco.store()
	if err != nil {
		return err
	}
	p, err := st.Preferencias(ctx)
	if err != nil {
		return err
	}
	token, err := s.cofre.Ler()
	if err != nil {
		return err
	}
	if !domain.JiraLigado(p, token != "") {
		return errSemJira
	}
	ctx, cancelar := context.WithTimeout(ctx, jira.TempoLimite)
	defer cancelar()
	tarefas, err := s.fonte.Tarefas(ctx, jira.Credencial{URL: p.JiraURL, Email: p.JiraEmail, Token: token}, p.JiraJQL)
	agora := s.agora()
	s.marcar(domain.SituacaoDoErro(err), agora, detalhe(err))
	if err != nil {
		return err
	}
	return st.SubstituirTarefasJira(context.Background(), tarefas, agora)
}

func (s *JiraService) marcar(estado string, em time.Time, detalhe string) {
	s.mu.Lock()
	s.estado, s.em, s.detalhe = estado, em, detalhe
	s.mu.Unlock()
}

// situacao junta a última tentativa da sessão com a última consulta guardada (RN22).
func (s *JiraService) situacao(ctx context.Context, st *store.Store, p domain.Preferencias, temToken bool) (SituacaoJira, error) {
	_, guardada, err := st.TarefasJira(ctx)
	if err != nil {
		return SituacaoJira{}, err
	}
	r := SituacaoJira{UltimaBoa: rfc3339(guardada)}
	if !domain.JiraLigado(p, temToken) {
		r.Estado = domain.JiraNaoConfigurado
		return r, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r.Estado, r.Em, r.Detalhe = s.estado, rfc3339(s.em), s.detalhe
	if r.Estado == "" {
		r.Estado = JiraConsultando
	}
	return r, nil
}

func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// detalhe é o motivo técnico depois da situação (ex.: "tempo limite"), sem segredo.
func detalhe(err error) string {
	if err == nil {
		return ""
	}
	texto := err.Error()
	if i := strings.Index(texto, " ("); i >= 0 && strings.HasSuffix(texto, ")") {
		return texto[i+2 : len(texto)-1]
	}
	return ""
}

// erroParaTela troca os erros do Jira pelo texto da situação (RN22).
func erroParaTela(err error) error {
	switch domain.SituacaoDoErro(err) {
	case domain.JiraTokenInvalido:
		return errors.New("Token inválido ou expirado")
	case domain.JiraSemAcesso:
		return errors.New("Sem acesso ao site: confira a URL do Jira e se a conta tem acesso")
	}
	if d := detalhe(err); d != "" {
		return fmt.Errorf("Jira sem resposta (%s)", d)
	}
	return errors.New("Jira sem resposta")
}
