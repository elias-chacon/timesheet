package domain

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limites do padrão da planilha (RF11).
const (
	maxCampoCabecalho   = 100
	maxRotulo           = 40
	maxProjetoSistema   = 50
	maxProjetosSistemas = 200
	// MaxLogoBytes é o tamanho máximo da logo (2 MB).
	MaxLogoBytes = 2 << 20
)

var (
	// ErrCampoObrigatorio indica campo do cabeçalho vazio.
	ErrCampoObrigatorio = errors.New("campo obrigatório")
	// ErrColunaInvalida indica coluna inicial fora de A–Z (RN06).
	ErrColunaInvalida = errors.New("coluna inicial deve ser uma letra de A a Z")
	// ErrJornadaInvalida indica jornada diária fora de 00:01–24:00.
	ErrJornadaInvalida = errors.New("jornada inválida: use hh:mm entre 00:01 e 24:00")
	// ErrDiaInicioInvalido indica dia de início do período fora de 1–28 (RN28).
	ErrDiaInicioInvalido = errors.New("dia de início do período inválido: use de 1 a 28")
	// ErrProjetoRepetido indica nome repetido na lista de Projetos/Sistemas.
	ErrProjetoRepetido = errors.New("Projeto/Sistema repetido")
	// ErrLogoInvalida indica logo que não é PNG nem JPG ou passa de MaxLogoBytes.
	ErrLogoInvalida = errors.New("logo deve ser PNG ou JPG de até 2 MB")
	// ErrCorInvalida indica cor de fundo da logo fora do formato #RRGGBB.
	ErrCorInvalida = errors.New("cor de fundo da logo inválida: use #RRGGBB")
)

// Rotulo é um texto da planilha que o padrão pode trocar (RF11): rótulos das
// linhas do cabeçalho e das colunas da tabela (Padrão da Planilha).
type Rotulo struct {
	Chave  string
	Grupo  string // "cabecalho" ou "tabela"
	Padrao string
}

// Rotulos lista os rótulos na ordem da planilha, com o texto da planilha de referência.
var Rotulos = []Rotulo{
	{"colaborador", "cabecalho", "Colaborador"},
	{"projeto", "cabecalho", "Projeto"},
	{"perfil", "cabecalho", "Perfil"},
	{"data", "tabela", "Data"},
	{"dia", "tabela", "Dia"},
	{"horas", "tabela", "Horas"},
	{"ajuste", "tabela", ""},
	{"projetoSistema", "tabela", "Projeto/Sistema"},
	{"ticket", "tabela", "Ticket"},
	{"elementoPep", "tabela", "Elemento PEP"},
	{"atividade", "tabela", "Atividade"},
	{"tarefa", "tabela", "Tarefa"},
}

// Rotulo devolve o texto do rótulo: o do padrão quando trocado, senão o original.
func (p Padrao) Rotulo(chave string) string {
	if v, ok := p.Rotulos[chave]; ok {
		return v
	}
	for _, r := range Rotulos {
		if r.Chave == chave {
			return r.Padrao
		}
	}
	return ""
}

// PrepararPadrao normaliza e valida o padrão antes de gravar (RF11): título,
// projeto e perfil obrigatórios (o colaborador vem da aba Colaborador, RN43), coluna inicial A–Z, jornada positiva até 24h, dia de
// início do período 1–28 (0 = 16, RN28), rótulos
// conhecidos (só guarda os trocados), logo PNG/JPG e modelo do nome do
// arquivo (RN30).
func PrepararPadrao(p Padrao) (Padrao, error) {
	campos := []struct {
		nome  string
		valor *string
	}{
		{"título", &p.Titulo}, {"projeto", &p.Projeto}, {"perfil", &p.Perfil},
	}
	// O colaborador é da aba Colaborador (RN43): o padrão só o repassa ao cabeçalho.
	p.Colaborador = strings.TrimSpace(p.Colaborador)
	for _, c := range campos {
		*c.valor = strings.TrimSpace(*c.valor)
		if *c.valor == "" {
			return Padrao{}, fmt.Errorf("%w: %s", ErrCampoObrigatorio, c.nome)
		}
		if n := utf8.RuneCountInString(*c.valor); n > maxCampoCabecalho {
			return Padrao{}, fmt.Errorf("%w: %s com %d caracteres (máximo %d)", ErrTextoLongo, c.nome, n, maxCampoCabecalho)
		}
	}

	p.ColunaInicial = strings.ToUpper(strings.TrimSpace(p.ColunaInicial))
	if len(p.ColunaInicial) != 1 || p.ColunaInicial[0] < 'A' || p.ColunaInicial[0] > 'Z' {
		return Padrao{}, ErrColunaInvalida
	}
	if p.JornadaMin <= 0 || p.JornadaMin > 24*60 {
		return Padrao{}, ErrJornadaInvalida
	}
	if p.DiaInicio == 0 {
		p.DiaInicio = DiaInicioPadrao
	}
	if p.DiaInicio < 1 || p.DiaInicio > DiaInicioMaximo {
		return Padrao{}, ErrDiaInicioInvalido
	}

	rotulos := map[string]string{}
	for chave, valor := range p.Rotulos {
		original, ok := rotuloOriginal(chave)
		if !ok {
			return Padrao{}, fmt.Errorf("rótulo desconhecido: %s", chave)
		}
		valor = strings.TrimSpace(valor)
		if n := utf8.RuneCountInString(valor); n > maxRotulo {
			return Padrao{}, fmt.Errorf("%w: rótulo %q com %d caracteres (máximo %d)", ErrTextoLongo, original, n, maxRotulo)
		}
		if valor != "" && valor != original {
			rotulos[chave] = valor
		}
	}
	p.Rotulos = rotulos

	if p.Logo != nil {
		mime, err := TipoDaLogo(p.Logo.Conteudo)
		if err != nil {
			return Padrao{}, err
		}
		p.Logo.Mime = mime
	}
	cor, err := NormalizarCor(p.LogoFundo)
	if err != nil {
		return Padrao{}, err
	}
	p.LogoFundo = cor
	modelo, err := PrepararModeloArquivo(p.ModeloArquivo)
	if err != nil {
		return Padrao{}, err
	}
	p.ModeloArquivo = modelo
	return p, nil
}

// NormalizarCor aceita vazio (sem cor) ou #RRGGBB e devolve em maiúsculas.
func NormalizarCor(cor string) (string, error) {
	cor = strings.ToUpper(strings.TrimSpace(cor))
	if cor == "" {
		return "", nil
	}
	if len(cor) != 7 || cor[0] != '#' {
		return "", ErrCorInvalida
	}
	for _, c := range cor[1:] {
		if !strings.ContainsRune("0123456789ABCDEF", c) {
			return "", ErrCorInvalida
		}
	}
	return cor, nil
}

func rotuloOriginal(chave string) (string, bool) {
	for _, r := range Rotulos {
		if r.Chave == chave {
			return r.Padrao, true
		}
	}
	return "", false
}

// TipoDaLogo confere a assinatura do arquivo e devolve o MIME (PNG ou JPG).
func TipoDaLogo(conteudo []byte) (string, error) {
	switch {
	case len(conteudo) == 0 || len(conteudo) > MaxLogoBytes:
		return "", ErrLogoInvalida
	case bytes.HasPrefix(conteudo, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", nil
	case bytes.HasPrefix(conteudo, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", nil
	default:
		return "", ErrLogoInvalida
	}
}

// ParseJornada lê a jornada diária em hh:mm (ex.: "08:00" → 480, "7:30" → 450).
func ParseJornada(texto string) (int, error) {
	h, m, ok := strings.Cut(strings.TrimSpace(texto), ":")
	horas, errH := strconv.Atoi(h)
	minutos, errM := strconv.Atoi(m)
	if !ok || errH != nil || errM != nil || len(m) != 2 || horas < 0 || minutos < 0 || minutos > 59 {
		return 0, ErrJornadaInvalida
	}
	total := horas*60 + minutos
	if total <= 0 || total > 24*60 {
		return 0, ErrJornadaInvalida
	}
	return total, nil
}

// PrepararProjetosSistemas normaliza a lista de Projetos/Sistemas (RF11): sem
// espaços nas pontas, sem vazios, sem repetidos (ignorando maiúsculas e acentos),
// até 50 caracteres cada e 200 nomes, na ordem recebida.
func PrepararProjetosSistemas(nomes []string) ([]string, error) {
	lista := make([]string, 0, len(nomes))
	vistos := map[string]string{}
	for _, nome := range nomes {
		nome = strings.TrimSpace(nome)
		if nome == "" {
			continue
		}
		if n := utf8.RuneCountInString(nome); n > maxProjetoSistema {
			return nil, fmt.Errorf("%w: Projeto/Sistema %q com %d caracteres (máximo %d)", ErrTextoLongo, nome, n, maxProjetoSistema)
		}
		chave := chaveComparacao(nome)
		if anterior, ok := vistos[chave]; ok {
			return nil, fmt.Errorf("%w: %q e %q", ErrProjetoRepetido, anterior, nome)
		}
		vistos[chave] = nome
		lista = append(lista, nome)
	}
	if len(lista) > maxProjetosSistemas {
		return nil, fmt.Errorf("lista com %d Projetos/Sistemas (máximo %d)", len(lista), maxProjetosSistemas)
	}
	return lista, nil
}
