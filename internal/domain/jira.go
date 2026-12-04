package domain

import (
	"cmp"
	"errors"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// JQLPadrao são as tasks atribuídas ao usuário, em qualquer situação,
// atualizadas nos últimos 30 dias (RN17).
const JQLPadrao = "assignee = currentUser() AND updated >= -30d ORDER BY updated DESC"

// MaxTarefasJira é o máximo de tasks guardadas por consulta (RN17).
const MaxTarefasJira = 50

// PaginaTokensAtlassian é onde o usuário cria o token de API (RF20, RN24).
const PaginaTokensAtlassian = "https://id.atlassian.com/manage-profile/security/api-tokens"

// Erros da aba Jira (RF18, RN23).
var (
	ErrURLJira        = errors.New("URL do Jira inválida: use o endereço do site, ex.: https://empresa.atlassian.net")
	ErrURLJiraHTTP    = errors.New("a URL do Jira precisa usar https://")
	ErrJiraIncompleto = errors.New("para usar o Jira, informe URL, e-mail e token")
	ErrEmailJira      = errors.New("e-mail da conta Atlassian inválido")
)

// Categorias de situação do Jira (statusCategory.key), na ordem da lista (RN17).
const (
	CategoriaEmAndamento = "indeterminate"
	CategoriaAFazer      = "new"
	CategoriaConcluida   = "done"
)

// TarefaJira é uma task atribuída ao usuário, guardada em jira_tarefa_cache.
type TarefaJira struct {
	Chave        string
	Resumo       string
	Situacao     string
	Categoria    string
	Tipo         string
	AtualizadoEm time.Time
}

// NormalizarURLJira deixa só o site, com https (RN23): sem caminho, consulta
// nem barra final; site digitado sem protocolo ganha https://.
func NormalizarURLJira(texto string) (string, error) {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return "", nil
	}
	if !strings.Contains(texto, "://") {
		texto = "https://" + texto
	}
	u, err := url.Parse(texto)
	if err != nil || u.Host == "" || strings.ContainsAny(u.Host, " @") {
		return "", ErrURLJira
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", ErrURLJiraHTTP
	}
	return "https://" + strings.ToLower(u.Host), nil
}

// PrepararJira valida a aba Jira (RF18, RN23): URL normalizada, e-mail no
// formato e JQL padrão quando vazio; ligado exige URL, e-mail e token salvo.
func PrepararJira(p Preferencias, temToken bool) (Preferencias, error) {
	var err error
	if p.JiraURL, err = NormalizarURLJira(p.JiraURL); err != nil {
		return p, err
	}
	p.JiraEmail = strings.TrimSpace(p.JiraEmail)
	if p.JiraEmail != "" {
		if e, err := mail.ParseAddress(p.JiraEmail); err != nil || e.Address != p.JiraEmail {
			return p, ErrEmailJira
		}
	}
	p.JiraJQL = strings.TrimSpace(p.JiraJQL)
	if p.JiraJQL == "" {
		p.JiraJQL = JQLPadrao
	}
	if p.JiraAtivo && (p.JiraURL == "" || p.JiraEmail == "" || !temToken) {
		return p, ErrJiraIncompleto
	}
	return p, nil
}

// CategoriaConhecida troca categoria desconhecida do Jira por "a fazer".
func CategoriaConhecida(c string) string {
	switch c {
	case CategoriaEmAndamento, CategoriaAFazer, CategoriaConcluida:
		return c
	}
	return CategoriaAFazer
}

func ordemCategoria(c string) int {
	switch c {
	case CategoriaEmAndamento:
		return 0
	case CategoriaAFazer:
		return 1
	}
	return 2
}

// OrdenarTarefas põe em andamento primeiro, depois a fazer, depois
// concluídas; em cada grupo, a atualizada mais recentemente antes (RN17).
func OrdenarTarefas(tarefas []TarefaJira) {
	slices.SortStableFunc(tarefas, func(a, b TarefaJira) int {
		if c := cmp.Compare(ordemCategoria(a.Categoria), ordemCategoria(b.Categoria)); c != 0 {
			return c
		}
		return b.AtualizadoEm.Compare(a.AtualizadoEm)
	})
}

// ProjetoSugerido escolhe o Projeto/Sistema pelo resumo da task (RN18): o
// nome cadastrado que aparece como termo inteiro, do mais longo ao mais curto;
// sem nenhum, o último usado com o ticket. Sem regex (Diretriz 1.6).
func ProjetoSugerido(resumo string, projetos []string, ultimoDoTicket string) string {
	ordem := slices.Clone(projetos)
	slices.SortStableFunc(ordem, func(a, b string) int {
		return cmp.Compare(utf8.RuneCountInString(b), utf8.RuneCountInString(a))
	})
	texto := strings.ToUpper(resumo)
	for _, p := range ordem {
		if p = strings.TrimSpace(p); p != "" && temTermo(texto, strings.ToUpper(p)) {
			return p
		}
	}
	return ultimoDoTicket
}

// temTermo diz se termo aparece em texto sem letra ou dígito colado antes ou depois.
func temTermo(texto, termo string) bool {
	for inicio := 0; inicio <= len(texto)-len(termo); {
		i := strings.Index(texto[inicio:], termo)
		if i < 0 {
			return false
		}
		i += inicio
		antes, _ := utf8.DecodeLastRuneInString(texto[:i])
		depois, _ := utf8.DecodeRuneInString(texto[i+len(termo):])
		if !letraOuDigito(antes) && !letraOuDigito(depois) {
			return true
		}
		inicio = i + 1
	}
	return false
}

func letraOuDigito(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// Situações do Jira mostradas na aba e na lista de sugestões (RN22).
const (
	JiraNaoConfigurado = "nao-configurado"
	JiraConectado      = "conectado"
	JiraTokenInvalido  = "token-invalido"
	JiraSemAcesso      = "sem-acesso"
	JiraSemResposta    = "sem-resposta"
)

// Erros da consulta ao Jira que viram situação (RN20, RN22).
var (
	ErrJiraTokenInvalido = errors.New("token inválido ou expirado")
	ErrJiraSemAcesso     = errors.New("sem acesso ao site do Jira")
	ErrJiraSemResposta   = errors.New("Jira sem resposta")
)

// SituacaoDoErro traduz o resultado de uma consulta na situação (RN22).
func SituacaoDoErro(err error) string {
	switch {
	case err == nil:
		return JiraConectado
	case errors.Is(err, ErrJiraTokenInvalido):
		return JiraTokenInvalido
	case errors.Is(err, ErrJiraSemAcesso):
		return JiraSemAcesso
	}
	return JiraSemResposta
}

// JiraLigado diz se o app deve consultar o Jira.
func JiraLigado(p Preferencias, temToken bool) bool {
	return p.JiraAtivo && p.JiraURL != "" && p.JiraEmail != "" && temToken
}
