package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func data(texto string) time.Time {
	d, err := time.Parse(FormatoData, texto)
	if err != nil {
		panic(err)
	}
	return d
}

// RN01
func TestPeriodoDe(t *testing.T) {
	casos := []struct{ data, inicio, fim, titulo string }{
		{"2026-10-16", "2026-10-16", "2026-11-15", "16-10-2026 a 15-11-2026"},
		{"2026-11-15", "2026-10-16", "2026-11-15", "16-10-2026 a 15-11-2026"},
		{"2026-12-01", "2026-11-16", "2026-12-15", "16-11-2026 a 15-12-2026"},
		{"2026-12-16", "2026-12-16", "2027-01-15", "16-12-2026 a 15-01-2027"}, // vira o ano
		{"2026-01-10", "2025-12-16", "2026-01-15", "16-12-2025 a 15-01-2026"}, // volta o ano
	}
	for _, c := range casos {
		p := PeriodoDe(data(c.data))
		if p.Inicio.Format(FormatoData) != c.inicio || p.Fim.Format(FormatoData) != c.fim || p.Titulo() != c.titulo {
			t.Errorf("PeriodoDe(%s) = %s..%s %q", c.data, p.Inicio.Format(FormatoData), p.Fim.Format(FormatoData), p.Titulo())
		}
	}
	comHora := time.Date(2026, 10, 15, 23, 59, 0, 0, time.FixedZone("BRT", -3*3600))
	if p := PeriodoDe(comHora); p.Titulo() != "16-09-2026 a 15-10-2026" {
		t.Errorf("hora e fuso não podem mudar o dia: %s", p.Titulo())
	}
}

func TestDiasDoPeriodoEProximo(t *testing.T) {
	casos := map[string]int{
		"2026-10-16": 31, // 16/10 a 15/11 (RF02 do exemplo: 31 linhas)
		"2026-11-16": 30, // 16/11 a 15/12
		"2027-01-16": 31, // 16/01 a 15/02
		"2027-02-16": 28, // 16/02 a 15/03, ano comum
		"2028-02-16": 29, // ano bissexto
	}
	for inicio, n := range casos {
		p := PeriodoDe(data(inicio))
		dias := p.Dias()
		if len(dias) != n || !dias[0].Equal(p.Inicio) || !dias[len(dias)-1].Equal(p.Fim) {
			t.Errorf("%s: %d dias (esperado %d)", inicio, len(dias), n)
		}
	}
	p := PeriodoDe(data("2026-12-20"))
	if prox := p.Proximo(); prox.Titulo() != "16-01-2027 a 15-02-2027" {
		t.Errorf("Proximo = %s", prox.Titulo())
	}
	if !p.Contem(data("2026-12-16")) || !p.Contem(data("2027-01-15")) || p.Contem(data("2027-01-16")) || p.Contem(data("2026-12-15")) {
		t.Error("Contem errado nas bordas")
	}
}

func TestPeriodoNoDia(t *testing.T) {
	casos := []struct {
		data      string
		dia       int
		inicio    string
		fim       string
		diasDoMes int
	}{
		{"2026-10-20", 1, "2026-10-01", "2026-10-31", 31},
		{"2027-02-10", 1, "2027-02-01", "2027-02-28", 28},
		{"2026-10-04", 5, "2026-09-05", "2026-10-04", 30},
		{"2027-01-30", 28, "2027-01-28", "2027-02-27", 31},
		{"2026-10-20", 0, "2026-10-16", "2026-11-15", 31},  // fora de 1–28 = padrão 16
		{"2026-10-20", 31, "2026-10-16", "2026-11-15", 31}, // idem
	}
	for _, c := range casos {
		p := PeriodoNoDia(data(c.data), c.dia)
		if !p.Inicio.Equal(data(c.inicio)) || !p.Fim.Equal(data(c.fim)) || len(p.Dias()) != c.diasDoMes {
			t.Errorf("PeriodoNoDia(%s, %d) = %s, %d dias", c.data, c.dia, p.Titulo(), len(p.Dias()))
		}
	}
	// Troca de dia: o seguinte começa depois do fim e não sobrepõe (RN28).
	ultimo := PeriodoDe(data("2026-12-20"))
	if p := ultimo.ProximoNoDia(1); p.Titulo() != "16-01-2027 a 31-01-2027" {
		t.Errorf("16 → 1: %s", p.Titulo())
	}
	if p := PeriodoNoDia(data("2027-01-10"), 1).ProximoNoDia(16); p.Titulo() != "01-02-2027 a 15-02-2027" {
		t.Errorf("1 → 16: %s", p.Titulo())
	}
	if p := PeriodoNoDia(data("2027-01-10"), 1).ProximoNoDia(1); p.Titulo() != "01-02-2027 a 28-02-2027" {
		t.Errorf("1 → 1: %s", p.Titulo())
	}
}

func TestPeriodoDeHoje(t *testing.T) {
	p := func(inicio, fim string) Periodo { return Periodo{Inicio: data(inicio), Fim: data(fim)} }
	casos := []struct {
		nome       string
		hoje       string
		dia        int
		existentes []Periodo
		esperado   string
	}{
		{"sem planilhas", "2026-12-20", 16, nil, "16-12-2026 a 15-01-2027"},
		{"lacuna antes não importa", "2026-12-20", 16, []Periodo{p("2026-09-16", "2026-10-15")}, "16-12-2026 a 15-01-2027"},
		{"troca 16 → 1 corta o início", "2026-12-20", 1, []Periodo{p("2026-11-16", "2026-12-15")}, "16-12-2026 a 31-12-2026"},
		{"planilha depois de hoje corta o fim", "2026-12-20", 1, []Periodo{p("2026-12-26", "2027-01-25")}, "01-12-2026 a 25-12-2026"},
	}
	for _, c := range casos {
		if got := PeriodoDeHoje(data(c.hoje), c.dia, c.existentes).Titulo(); got != c.esperado {
			t.Errorf("%s: %s", c.nome, got)
		}
	}
}

func TestNovaPlanilha(t *testing.T) {
	padrao := Padrao{Cabecalho: Cabecalho{Titulo: "T", Colaborador: "Fulano"}, ColunaInicial: "B", Logo: &Logo{ID: 7}}
	agora := time.Date(2026, 12, 1, 13, 0, 0, 0, time.FixedZone("BRT", -3*3600))

	ultimo := PeriodoDe(data("2026-10-16"))
	p, linhas := NovaPlanilha(&ultimo, data("2026-12-01"), agora, padrao)
	if p.Titulo != "16-11-2026 a 15-12-2026" || len(linhas) != 30 || !linhas[29].Data.Equal(data("2026-12-15")) {
		t.Fatalf("seguinte ao último: %s, %d linhas", p.Titulo, len(linhas))
	}
	if p.Cabecalho.Colaborador != "Fulano" || p.LogoID != 7 || p.Origem != OrigemApp || p.CriadaEm.Location() != time.UTC {
		t.Fatalf("cópia do padrão: %+v", p)
	}
	// Cliente com período no dia 1 (RN28): sem planilha, mês cheio de hoje;
	// depois de uma 16 → 15, o período curto da troca.
	mensal := padrao
	mensal.DiaInicio = 1
	if p, linhas := NovaPlanilha(nil, data("2026-12-01"), agora, mensal); p.Titulo != "01-12-2026 a 31-12-2026" || len(linhas) != 31 {
		t.Fatalf("mensal sem planilha: %s, %d", p.Titulo, len(linhas))
	}
	if p, linhas := NovaPlanilha(&ultimo, data("2026-12-01"), agora, mensal); p.Titulo != "16-11-2026 a 30-11-2026" || len(linhas) != 15 {
		t.Fatalf("troca 16 → 1: %s, %d", p.Titulo, len(linhas))
	}
	for _, l := range linhas {
		if l.Ordem != 1 || l.Ticket != "" {
			t.Fatalf("linha inicial = %+v", l)
		}
	}

	semUltimo, _ := NovaPlanilha(nil, data("2026-12-01"), agora, Padrao{})
	if semUltimo.Titulo != "16-11-2026 a 15-12-2026" || semUltimo.LogoID != 0 {
		t.Fatalf("sem planilhas usa o período de hoje: %+v", semUltimo)
	}
}

// RN03
func TestParseAjuste(t *testing.T) {
	validos := map[string]int{"": 0, "  ": 0, "+1h": 60, "-30m": -30, "+0h": 0, "+24h": 1440, "-1440m": -1440, " +2H ": 120, "+90M": 90}
	for texto, esperado := range validos {
		if m, err := ParseAjuste(texto); err != nil || m != esperado {
			t.Errorf("ParseAjuste(%q) = %d, %v; esperado %d", texto, m, err, esperado)
		}
	}
	invalidos := []string{"1h", "+h", "+1", "+1x", "++1h", "+1.5h", "+ 1h", "+25h", "+1441m", "+99999h", "+١h", "h", "+-1h"}
	for _, texto := range invalidos {
		if _, err := ParseAjuste(texto); !errors.Is(err, ErrAjusteInvalido) {
			t.Errorf("ParseAjuste(%q) deveria ser inválido, veio %v", texto, err)
		}
	}
}

func TestParseAjusteEntradaLongaELinear(t *testing.T) {
	enorme := "+" + strings.Repeat("9", 1_000_000) + "h"
	inicio := time.Now()
	if _, err := ParseAjuste(enorme); !errors.Is(err, ErrAjusteInvalido) {
		t.Fatalf("entrada enorme: %v", err)
	}
	if d := time.Since(inicio); d > 200*time.Millisecond {
		t.Fatalf("ParseAjuste levou %v com 1 milhão de dígitos", d)
	}
}

// RN02
func TestMinutosDaLinha(t *testing.T) {
	casos := []struct {
		nome   string
		l      Lancamento
		linhas int
		min    int
		ok     bool
	}{
		{"sem ticket não soma", Lancamento{Atividade: "Feriado"}, 1, 0, false},
		{"ticket só com espaços", Lancamento{Ticket: "  "}, 1, 0, false},
		{"dia inteiro", Lancamento{Ticket: "PROJ-1"}, 1, 480, true},
		{"dividido em 2", Lancamento{Ticket: "PROJ-1"}, 2, 240, true},
		{"dividido com ajuste (27/03 da planilha)", Lancamento{Ticket: "494064", Ajuste: "+1h"}, 2, 300, true},
		{"dividido em 3", Lancamento{Ticket: "A"}, 3, 160, true},
		{"dividido em 7 arredonda", Lancamento{Ticket: "A"}, 7, 69, true},
		{"linhas 0 vira 1", Lancamento{Ticket: "A"}, 0, 480, true},
	}
	for _, c := range casos {
		m, ok, err := MinutosDaLinha(c.l, c.linhas, JornadaPadraoMin)
		if err != nil || m != c.min || ok != c.ok {
			t.Errorf("%s: %d, %v, %v", c.nome, m, ok, err)
		}
	}
	if _, _, err := MinutosDaLinha(Lancamento{Ticket: "A", Ajuste: "-9h"}, 1, 480); !errors.Is(err, ErrHorasNegativas) {
		t.Errorf("ajuste negativo demais: %v", err)
	}
	if _, _, err := MinutosDaLinha(Lancamento{Ticket: "A", Ajuste: "+1x"}, 1, 480); !errors.Is(err, ErrAjusteInvalido) {
		t.Errorf("ajuste inválido: %v", err)
	}
	if m, _, _ := MinutosDaLinha(Lancamento{Ticket: "A"}, 1, 360); m != 360 {
		t.Errorf("jornada configurável: %d", m)
	}
}

func TestHorasCalculadas(t *testing.T) {
	lancs := []Lancamento{
		{ID: 1, Data: data("2026-03-27"), Ticket: "494064", Ajuste: "+1h"},
		{ID: 2, Data: data("2026-03-27"), Ticket: "PROJ-1045"},
		{ID: 3, Data: data("2026-03-28")},
		{ID: 4, Data: data("2026-03-30"), Ticket: "X"},
		{ID: 5, Data: data("2026-03-30"), Atividade: "Reunião sem ticket"},
	}
	horas, err := HorasCalculadas(lancs, JornadaPadraoMin)
	if err != nil {
		t.Fatal(err)
	}
	if len(horas) != 3 || horas[1] != 300 || horas[2] != 240 || horas[4] != 240 {
		t.Fatalf("horas = %v (linha sem ticket conta na divisão, como na planilha)", horas)
	}
	if _, ok := horas[3]; ok {
		t.Fatal("linha sem ticket não tem horas")
	}
	ruins := []Lancamento{{ID: 1, Data: data("2026-03-27"), Ticket: "A", Ajuste: "1h"}}
	if _, err := HorasCalculadas(ruins, 480); err == nil || !strings.Contains(err.Error(), "27/03/2026") {
		t.Fatalf("erro deve citar a data: %v", err)
	}
}

func TestFormatarHoras(t *testing.T) {
	casos := map[int]string{0: "00:00", 69: "01:09", 270: "04:30", 480: "08:00", 9120: "152:00"}
	for m, esperado := range casos {
		if got := FormatarHoras(m); got != esperado {
			t.Errorf("FormatarHoras(%d) = %q", m, got)
		}
	}
}

// RN04
func TestAtividadeCanonica(t *testing.T) {
	casos := map[string]string{
		"ferias":           "Férias",
		"  FÉRIAS ":        "Férias",
		"Feriado":          "Feriado",
		"sem atuacao":      "Sem Atuação",
		"Sem  Atuação":     "Sem Atuação",
		"declaracao":       "Declaração",
		"Atestado":         "Atestado",
		"SR-1 - Melhoria ": "SR-1 - Melhoria",
		"Carnaval":         "Carnaval",
	}
	for entrada, esperado := range casos {
		if got := AtividadeCanonica(entrada); got != esperado {
			t.Errorf("AtividadeCanonica(%q) = %q, esperado %q", entrada, got, esperado)
		}
	}
	if !EhAusencia("sem atuação") || !EhAusencia("FERIAS") || EhAusencia("Carnaval") || EhAusencia("") {
		t.Error("EhAusencia errado")
	}
}
