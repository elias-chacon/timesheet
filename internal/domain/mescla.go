package domain

import (
	"slices"
	"strings"
	"time"
)

// Importação em período que já existe no banco (RN26): em vez de trocar o
// período inteiro, compara dia a dia e só pergunta onde os dados divergem.

// DiaDaMescla traz as linhas de um dia nos dois lados.
type DiaDaMescla struct {
	Data time.Time
	App  []Lancamento // linhas preenchidas do app (sem as vazias)
	Xlsx []Lancamento // todas as linhas do dia na aba, como serão gravadas
}

// Mescla é a comparação de um período do app com a aba do mesmo período.
type Mescla struct {
	Iguais    int           // dias iguais nos dois lados (inclui vazios nos dois)
	SoNoApp   int           // preenchidos só no app: ficam como estão
	DoXlsx    []DiaDaMescla // vazios no app e preenchidos na aba: entram sem perguntar
	Conflitos []DiaDaMescla // preenchidos nos dois e diferentes: o usuário escolhe
}

// MesclarDias compara os lançamentos do app com os da aba, por data (RN26).
// Um dia vale pelo conjunto das linhas preenchidas, na ordem; linha vazia
// (todos os campos em branco) não conta, porque o app cria uma por dia (RN25),
// nem a preenchida automaticamente com feriado ou férias (RN33).
func MesclarDias(app, xlsx []Lancamento) Mescla {
	doApp := linhasPorDia(app)
	daAba := linhasPorDia(xlsx)
	var m Mescla
	for _, dia := range diasOrdenados(daAba) {
		linhasAba := daAba[dia]
		preenchidasAba := preenchidas(linhasAba)
		preenchidasApp := preenchidas(doApp[dia])
		switch {
		case mesmasLinhas(preenchidasApp, preenchidasAba):
			m.Iguais++
		case len(preenchidasAba) == 0:
			m.SoNoApp++
		case len(preenchidasApp) == 0:
			m.DoXlsx = append(m.DoXlsx, DiaDaMescla{Data: linhasAba[0].Data, Xlsx: linhasAba})
		default:
			m.Conflitos = append(m.Conflitos, DiaDaMescla{Data: linhasAba[0].Data, App: preenchidasApp, Xlsx: linhasAba})
		}
	}
	return m
}

// ChaveDoDia identifica a data sem hora nem fuso ("2026-10-20").
func ChaveDoDia(t time.Time) string {
	return t.Format(time.DateOnly)
}

func linhasPorDia(lancamentos []Lancamento) map[string][]Lancamento {
	porDia := map[string][]Lancamento{}
	for _, l := range lancamentos {
		chave := ChaveDoDia(l.Data)
		porDia[chave] = append(porDia[chave], l)
	}
	for _, linhas := range porDia {
		slices.SortStableFunc(linhas, func(a, b Lancamento) int { return a.Ordem - b.Ordem })
	}
	return porDia
}

func diasOrdenados(porDia map[string][]Lancamento) []string {
	dias := make([]string, 0, len(porDia))
	for dia := range porDia {
		dias = append(dias, dia)
	}
	slices.Sort(dias)
	return dias
}

// LinhaVazia: sem nenhum campo preenchido (Data não conta).
func LinhaVazia(l Lancamento) bool {
	return conteudo(l) == [6]string{}
}

// preenchidas: as linhas com conteúdo do usuário; a preenchida pelo app com
// feriado ou férias (RN33) conta como vazia, para o xlsx entrar sem conflito.
func preenchidas(linhas []Lancamento) []Lancamento {
	var r []Lancamento
	for _, l := range linhas {
		if !LinhaVazia(l) && !l.Automatica() {
			r = append(r, l)
		}
	}
	return r
}

func mesmasLinhas(a, b []Lancamento) bool {
	return slices.EqualFunc(a, b, func(x, y Lancamento) bool { return conteudo(x) == conteudo(y) })
}

// conteudo: os campos que o usuário digita, sem espaços nas pontas.
func conteudo(l Lancamento) [6]string {
	return [6]string{
		strings.TrimSpace(l.Ajuste),
		strings.TrimSpace(l.ProjetoSistema),
		strings.TrimSpace(l.Ticket),
		strings.TrimSpace(l.ElementoPEP),
		strings.TrimSpace(l.Atividade),
		strings.TrimSpace(l.Tarefa),
	}
}
