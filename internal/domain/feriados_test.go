package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPascoa(t *testing.T) {
	for ano, esperado := range map[int]string{
		2024: "2024-03-31", 2025: "2025-04-20", 2026: "2026-04-05", 2027: "2027-03-28", 2038: "2038-04-25",
	} {
		if got := Pascoa(ano).Format(FormatoData); got != esperado {
			t.Errorf("Páscoa %d = %s, esperado %s", ano, got, esperado)
		}
	}
}

func TestFeriadosNacionais(t *testing.T) {
	por := func(ano int) map[string]Feriado {
		m := map[string]Feriado{}
		for _, f := range FeriadosNacionais(ano) {
			if f.Origem != OrigemCalculado || f.Abrangencia != AbrangenciaNacional || f.Repete {
				t.Fatalf("feriado calculado com campos errados: %+v", f)
			}
			m[f.Data.Format(FormatoData)] = f
		}
		return m
	}
	f2026 := por(2026)
	for d, motivo := range map[string]string{
		"2026-01-01": "Confraternização Universal", "2026-04-03": "Sexta-feira Santa", "2026-04-21": "Tiradentes",
		"2026-05-01": "Dia do Trabalho", "2026-09-07": "Independência do Brasil", "2026-10-12": "Nossa Senhora Aparecida",
		"2026-11-02": "Finados", "2026-11-15": "Proclamação da República",
		"2026-11-20": "Dia Nacional de Zumbi e da Consciência Negra", "2026-12-25": "Natal",
	} {
		if f, ok := f2026[d]; !ok || f.Motivo != motivo || f.Facultativo {
			t.Errorf("%s = %+v, esperado %s", d, f, motivo)
		}
	}
	for _, d := range []string{"2026-02-16", "2026-02-17", "2026-02-18", "2026-06-04"} {
		if f, ok := f2026[d]; !ok || !f.Facultativo {
			t.Errorf("ponto facultativo %s = %+v", d, f)
		}
	}
	if len(f2026) != 14 {
		t.Errorf("2026: %d datas", len(f2026))
	}
	if _, ok := por(2023)["2023-11-20"]; ok {
		t.Error("20/11 só é feriado nacional a partir de 2024")
	}
	if f, ok := por(2027)["2027-03-26"]; !ok || f.Motivo != "Sexta-feira Santa" {
		t.Errorf("Sexta-feira Santa 2027 = %+v", f)
	}
	lista := FeriadosNacionais(2026)
	for i := 1; i < len(lista); i++ {
		if lista[i].Data.Before(lista[i-1].Data) {
			t.Fatal("lista fora de ordem")
		}
	}
}

func TestCaiEmEContem(t *testing.T) {
	f := Feriado{Data: data("2026-01-24"), Repete: true}
	if !f.CaiEm(data("2027-01-24")) || !f.CaiEm(data("2026-01-24")) || f.CaiEm(data("2025-01-24")) || f.CaiEm(data("2027-01-25")) {
		t.Error("repete: mesmo dia e mês a partir do ano da data")
	}
	f.Repete = false
	if f.CaiEm(data("2027-01-24")) || !f.CaiEm(data("2026-01-24")) {
		t.Error("sem repetir: só a data")
	}
	ferias := Ferias{Inicio: data("2027-01-05"), Fim: data("2027-01-19")}
	if !ferias.Contem(data("2027-01-05")) || !ferias.Contem(data("2027-01-19")) || ferias.Contem(data("2027-01-20")) {
		t.Error("férias contêm início e fim")
	}
	if n := DiasUteis(ferias.Inicio, ferias.Fim); n != 11 {
		t.Errorf("dias úteis = %d", n)
	}
}

func TestPrepararFeriado(t *testing.T) {
	existentes := []Feriado{
		{ID: 1, Data: data("2026-11-02"), Motivo: "Finados", Abrangencia: AbrangenciaNacional},
		{ID: 2, Data: data("2026-03-10"), Motivo: "Excluído", Abrangencia: AbrangenciaNacional, Excluido: true},
		{ID: 3, Data: data("2025-07-09"), Motivo: "Revolução", Abrangencia: AbrangenciaNacional, Repete: true},
	}
	f, err := PrepararFeriado(Feriado{Data: data("2026-11-03"), Motivo: "  Ponte   de Finados ", Abrangencia: AbrangenciaNacional}, existentes)
	if err != nil || f.Motivo != "Ponte de Finados" {
		t.Fatalf("válido = %+v, %v", f, err)
	}
	casos := []struct {
		nome string
		f    Feriado
		erro error
	}{
		{"sem data", Feriado{Motivo: "x"}, ErrCampoObrigatorio},
		{"sem motivo", Feriado{Data: data("2026-05-05"), Motivo: "  "}, ErrCampoObrigatorio},
		{"motivo longo", Feriado{Data: data("2026-05-05"), Motivo: strings.Repeat("a", 101)}, ErrTextoLongo},
		{"29/02 repete", Feriado{Data: data("2028-02-29"), Motivo: "x", Repete: true}, ErrFeriadoInvalido},
		{"mesma data", Feriado{Data: data("2026-11-02"), Motivo: "x", Abrangencia: AbrangenciaNacional}, ErrFeriadoRepetido},
		{"repete colide com data", Feriado{Data: data("2020-11-02"), Motivo: "x", Abrangencia: AbrangenciaNacional, Repete: true}, ErrFeriadoRepetido},
		{"data colide com repete", Feriado{Data: data("2030-07-09"), Motivo: "x", Abrangencia: AbrangenciaNacional}, ErrFeriadoRepetido},
	}
	for _, c := range casos {
		if _, err := PrepararFeriado(c.f, existentes); !errors.Is(err, c.erro) {
			t.Errorf("%s: %v", c.nome, err)
		}
	}
	// Excluído não conta; o próprio feriado (edição) não conta; outro lugar não conta.
	for _, f := range []Feriado{
		{Data: data("2026-03-10"), Motivo: "x", Abrangencia: AbrangenciaNacional},
		{ID: 1, Data: data("2026-11-02"), Motivo: "Finados", Abrangencia: AbrangenciaNacional},
		{Data: data("2026-11-02"), Motivo: "x", Abrangencia: AbrangenciaMunicipal, UF: "PR", IBGE: 4106902},
	} {
		if _, err := PrepararFeriado(f, existentes); err != nil {
			t.Errorf("%+v: %v", f, err)
		}
	}
}

func TestPrepararFerias(t *testing.T) {
	existentes := []Ferias{{ID: 1, Inicio: data("2027-01-05"), Fim: data("2027-01-19")}}
	f, err := PrepararFerias(Ferias{Inicio: data("2027-02-01"), Fim: data("2027-02-10"), Observacao: " viagem "}, existentes)
	if err != nil || f.Observacao != "viagem" {
		t.Fatalf("válidas = %+v, %v", f, err)
	}
	for nome, c := range map[string]Ferias{
		"fim antes":  {Inicio: data("2027-02-10"), Fim: data("2027-02-01")},
		"sobrepõe":   {Inicio: data("2027-01-19"), Fim: data("2027-01-25")},
		"contém":     {Inicio: data("2027-01-01"), Fim: data("2027-01-31")},
		"sem início": {Fim: data("2027-01-31")},
		"obs longa":  {Inicio: data("2027-03-01"), Fim: data("2027-03-02"), Observacao: strings.Repeat("a", 101)},
	} {
		if _, err := PrepararFerias(c, existentes); err == nil {
			t.Errorf("%s: aceitou", nome)
		}
	}
	if _, err := PrepararFerias(Ferias{ID: 1, Inicio: data("2027-01-06"), Fim: data("2027-01-20")}, existentes); err != nil {
		t.Errorf("editar as próprias férias: %v", err)
	}
}

func TestPreencher(t *testing.T) {
	feriados := []Feriado{
		{ID: 10, Data: data("2026-11-02"), Motivo: "Finados"},
		{ID: 11, Data: data("2026-11-15"), Motivo: "Proclamação da República"}, // domingo
		{ID: 12, Data: data("2026-11-20"), Motivo: "Consciência Negra"},
	}
	ferias := []Ferias{{ID: 20, Inicio: data("2026-11-18"), Fim: data("2026-11-23"), Observacao: "Viagem"}}
	linhas := []Lancamento{
		{ID: 1, Data: data("2026-11-02"), Ordem: 1},                                                                 // livre → Feriado
		{ID: 2, Data: data("2026-11-15"), Ordem: 1},                                                                 // domingo: nada
		{ID: 3, Data: data("2026-11-18"), Ordem: 1, Ticket: "ABC-1"},                                                // do usuário: não altera
		{ID: 4, Data: data("2026-11-19"), Ordem: 1},                                                                 // livre → Férias
		{ID: 5, Data: data("2026-11-20"), Ordem: 1, Atividade: "Férias", Tarefa: "Viagem", PreenchidoFeriasID: 20},  // automática: feriado ganha
		{ID: 6, Data: data("2026-11-23"), Ordem: 1, Atividade: "feriado"},                                           // usuário lançou outra ausência: avisa
		{ID: 7, Data: data("2026-11-24"), Ordem: 1, Atividade: "Feriado", Tarefa: "Velho", PreenchidoFeriadoID: 99}, // automática sem alvo → limpa
		{ID: 8, Data: data("2026-11-25"), Ordem: 1, Atividade: "Feriado", Tarefa: "Meu"},                            // do usuário sem alvo: fica
		{ID: 9, Data: data("2026-11-26"), Ordem: 1, Ajuste: "+1h"},                                                  // ajuste: não é livre, mas sem alvo
		{ID: 13, Data: data("2026-11-27"), Ordem: 1, Atividade: "Férias", Tarefa: "", PreenchidoFeriasID: 20},       // automática sem alvo → limpa
	}
	mudancas, r := Preencher(linhas, feriados, ferias)
	porID := map[int64]Lancamento{}
	for _, l := range mudancas {
		porID[l.ID] = l
	}
	if l := porID[1]; l.Atividade != "Feriado" || l.Tarefa != "Finados" || l.PreenchidoFeriadoID != 10 {
		t.Errorf("livre no feriado = %+v", l)
	}
	if l := porID[4]; l.Atividade != "Férias" || l.Tarefa != "Viagem" || l.PreenchidoFeriasID != 20 {
		t.Errorf("livre nas férias = %+v", l)
	}
	if l := porID[5]; l.Atividade != "Feriado" || l.Tarefa != "Consciência Negra" || l.PreenchidoFeriadoID != 12 || l.PreenchidoFeriasID != 0 {
		t.Errorf("feriado nas férias = %+v", l)
	}
	for _, id := range []int64{7, 13} {
		if l, ok := porID[id]; !ok || l.Atividade != "" || l.Tarefa != "" || l.Automatica() {
			t.Errorf("automática sem alvo %d = %+v", id, l)
		}
	}
	for _, id := range []int64{2, 3, 6, 8, 9} {
		if _, ok := porID[id]; ok {
			t.Errorf("linha %d não deveria mudar", id)
		}
	}
	if r.Preenchidos != 3 || r.Limpos != 2 {
		t.Errorf("resultado = %+v", r)
	}
	var datas []string
	for _, d := range r.NaoAlterados {
		datas = append(datas, d.Format(FormatoData))
	}
	if strings.Join(datas, " ") != "2026-11-18 2026-11-23" {
		t.Errorf("não alterados = %v", datas)
	}

	// Idempotente: aplicar de novo sobre o resultado não muda nada.
	for i, l := range linhas {
		if m, ok := porID[l.ID]; ok {
			linhas[i] = m
		}
	}
	if mudancas, r := Preencher(linhas, feriados, ferias); len(mudancas) != 0 || r.Preenchidos != 0 || r.Limpos != 0 {
		t.Errorf("segunda aplicação = %v, %+v", mudancas, r)
	}

	// Dia dividido (duas linhas): não preenche, avisa.
	dividido := []Lancamento{{ID: 1, Data: data("2026-11-02"), Ordem: 1}, {ID: 2, Data: data("2026-11-02"), Ordem: 2}}
	if m, r := Preencher(dividido, feriados, nil); len(m) != 0 || len(r.NaoAlterados) != 1 {
		t.Errorf("dia dividido = %v, %+v", m, r)
	}
	var soma ResultadoPreenchimento
	soma.Somar(ResultadoPreenchimento{Preenchidos: 1, NaoAlterados: []time.Time{data("2026-11-02")}})
	soma.Somar(ResultadoPreenchimento{Limpos: 2})
	if soma.Preenchidos != 1 || soma.Limpos != 2 || len(soma.NaoAlterados) != 1 {
		t.Errorf("soma = %+v", soma)
	}
}
