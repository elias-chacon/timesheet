package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Importação de um xlsx existente (RF12, RN09): o pacote xlsx lê as abas em
// AbaImportada; aqui ficam as regras que decidem o que entra no banco.

// Motivos que aparecem no relatório da importação (RN09).
const (
	MotivoForaDoPeriodo  = "data fora do período da aba"
	MotivoSemData        = "sem data"
	MotivoAbaSemPeriodo  = "o nome da aba não é um período (DD-MM-AAAA a DD-MM-AAAA, do dia 16 ao 15)"
	MotivoAjusteIgnorado = "ajuste ignorado"
)

// LinhaImportada é uma linha da tabela como estava no xlsx.
type LinhaImportada struct {
	Linha          int       // número da linha no Excel, para o relatório
	Data           time.Time // zero = a célula Data não tinha data
	DataTexto      string    // o que havia na célula Data quando não era data
	Ajuste         string
	ProjetoSistema string
	Ticket         string
	ElementoPEP    string
	Atividade      string
	Tarefa         string
}

// vazia: linha sem data e sem nenhum outro campo (fim da tabela, linha em branco).
func (l LinhaImportada) vazia() bool {
	return l.Data.IsZero() && strings.TrimSpace(l.DataTexto+l.Ajuste+l.ProjetoSistema+l.Ticket+l.ElementoPEP+l.Atividade+l.Tarefa) == ""
}

// AbaImportada é uma aba lida do xlsx.
type AbaImportada struct {
	Nome          string
	Cabecalho     Cabecalho
	ColunaInicial string
	Logo          *Logo
	Linhas        []LinhaImportada
	Projetos      []string // lista da validação do Projeto/Sistema; vazia nas abas antigas
	Problema      string   // por que a aba não pôde ser lida; vazio = lida
}

// Ocorrencia é uma linha descartada ou ajustada na importação, com o motivo (RN09).
type Ocorrencia struct {
	Aba        string `json:"aba"`
	Linha      int    `json:"linha"` // 0 = a aba inteira
	Data       string `json:"data"`  // dd/MM/aaaa ou o texto da célula
	Motivo     string `json:"motivo"`
	Descartada bool   `json:"descartada"` // false = linha importada com ajuste
}

// AbaPreparada é o que uma aba vira no banco.
type AbaPreparada struct {
	Nome        string
	Planilha    Planilha
	Lancamentos []Lancamento
	Logo        *Logo
	Projetos    []string
	Ocorrencias []Ocorrencia
	Completados int    // dias do período sem linha na aba, incluídos vazios
	Ignorada    string // motivo da aba inteira ficar de fora; vazio = importável
}

// PeriodoDoTitulo lê o nome da aba ("16-10-2026 a 15-11-2026") e confere que
// é um período de no máximo um mês: 16 → 15 (RN01), outro dia de início ou o
// período mais curto da troca de dia (RN28).
func PeriodoDoTitulo(titulo string) (Periodo, bool) {
	inicioTexto, fimTexto, ok := strings.Cut(strings.TrimSpace(titulo), " a ")
	if !ok {
		return Periodo{}, false
	}
	inicio, err1 := time.Parse("02-01-2006", strings.TrimSpace(inicioTexto))
	fim, err2 := time.Parse("02-01-2006", strings.TrimSpace(fimTexto))
	if err1 != nil || err2 != nil {
		return Periodo{}, false
	}
	if !fim.After(inicio) || fim.After(inicio.AddDate(0, 1, -1)) {
		return Periodo{}, false
	}
	return Periodo{Inicio: inicio, Fim: fim}, true
}

// PrepararAba aplica a RN09 a uma aba: linha com data fora do período ou sem
// data é descartada e listada; ajuste inválido (RN03) ou que deixa a linha
// negativa é ignorado e listado; dia do período sem linha ganha uma vazia
// (RF02). Abas antigas, sem a coluna de ajuste, chegam com ajuste vazio.
func PrepararAba(aba AbaImportada, jornadaMin int, agora time.Time) AbaPreparada {
	r := AbaPreparada{Nome: aba.Nome, Logo: aba.Logo, Projetos: aba.Projetos}
	if aba.Problema != "" {
		r.Ignorada = aba.Problema
		return r
	}
	periodo, ok := PeriodoDoTitulo(aba.Nome)
	if !ok {
		r.Ignorada = MotivoAbaSemPeriodo
		return r
	}
	coluna := aba.ColunaInicial
	if coluna == "" {
		coluna = "B"
	}
	r.Planilha = Planilha{
		Inicio:        periodo.Inicio,
		Fim:           periodo.Fim,
		Titulo:        periodo.Titulo(),
		Cabecalho:     aba.Cabecalho,
		ColunaInicial: coluna,
		Origem:        OrigemImportada,
		CriadaEm:      agora.UTC(),
	}

	ocorrencia := func(l LinhaImportada, motivo string, descartada bool) {
		data := l.DataTexto
		if !l.Data.IsZero() {
			data = l.Data.Format("02/01/2006")
		}
		r.Ocorrencias = append(r.Ocorrencias, Ocorrencia{Aba: aba.Nome, Linha: l.Linha, Data: data, Motivo: motivo, Descartada: descartada})
	}
	var validas []LinhaImportada
	porDia := map[time.Time]int{}
	for _, l := range aba.Linhas {
		switch {
		case l.vazia():
		case l.Data.IsZero():
			ocorrencia(l, MotivoSemData, true)
		case !periodo.Contem(l.Data):
			ocorrencia(l, MotivoForaDoPeriodo, true)
		default:
			l.Data = Dia(l.Data)
			validas = append(validas, l)
			porDia[l.Data]++
		}
	}

	ordem := map[time.Time]int{}
	for _, l := range validas {
		ordem[l.Data]++
		lanc := Lancamento{Data: l.Data, Ordem: ordem[l.Data], Ajuste: l.Ajuste, ProjetoSistema: l.ProjetoSistema,
			Ticket: l.Ticket, ElementoPEP: l.ElementoPEP, Atividade: l.Atividade, Tarefa: l.Tarefa}
		pronta, err := PrepararLancamento(lanc, periodo, porDia[l.Data]-1, jornadaMin)
		if errors.Is(err, ErrAjusteInvalido) || errors.Is(err, ErrHorasNegativas) {
			ocorrencia(l, fmt.Sprintf("%s: %q (%v)", MotivoAjusteIgnorado, strings.TrimSpace(l.Ajuste), err), false)
			lanc.Ajuste = ""
			pronta, err = PrepararLancamento(lanc, periodo, porDia[l.Data]-1, jornadaMin)
		}
		if err != nil {
			ocorrencia(l, err.Error(), true)
			ordem[l.Data]--
			continue
		}
		r.Lancamentos = append(r.Lancamentos, pronta)
	}

	for _, d := range periodo.Dias() {
		if ordem[d] == 0 {
			r.Lancamentos = append(r.Lancamentos, Lancamento{Data: d, Ordem: 1})
			r.Completados++
		}
	}
	slices.SortStableFunc(r.Lancamentos, func(a, b Lancamento) int {
		if c := a.Data.Compare(b.Data); c != 0 {
			return c
		}
		return a.Ordem - b.Ordem
	})
	return r
}

// JuntarProjetos acrescenta à lista os nomes novos, na ordem em que aparecem,
// sem repetir (maiúsculas e minúsculas contam como o mesmo nome).
func JuntarProjetos(lista []string, novos ...[]string) (resultado, incluidos []string) {
	vistos := map[string]bool{}
	resultado = slices.Clone(lista)
	for _, n := range lista {
		vistos[strings.ToLower(strings.TrimSpace(n))] = true
	}
	for _, grupo := range novos {
		for _, n := range grupo {
			nome := strings.TrimSpace(n)
			chave := strings.ToLower(nome)
			if nome == "" || vistos[chave] {
				continue
			}
			vistos[chave] = true
			resultado = append(resultado, nome)
			incluidos = append(incluidos, nome)
		}
	}
	return resultado, incluidos
}

// PadraoVazio diz se o cabeçalho do padrão do cliente ainda não foi preenchido
// (banco ou cliente novo): só então a importação o completa com o da aba mais
// recente. O colaborador não conta: é do app (RN43).
func PadraoVazio(p Padrao) bool {
	return strings.TrimSpace(p.Projeto+p.Perfil) == ""
}
