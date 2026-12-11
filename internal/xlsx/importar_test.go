package xlsx

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/xlsx/amostra"
)

func lerBytes(t *testing.T, b []byte) []domain.AbaImportada {
	t.Helper()
	abas, err := Ler(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return abas
}

func lerAmostra(t *testing.T) []domain.AbaImportada {
	t.Helper()
	var b bytes.Buffer
	if err := amostra.Gravar(&b); err != nil {
		t.Fatal(err)
	}
	return lerBytes(t, b.Bytes())
}

func TestLerAmostra(t *testing.T) {
	abas := lerAmostra(t)
	if len(abas) != 3 || abas[0].Nome != amostra.AbaNova || abas[1].Nome != amostra.AbaAntiga || abas[2].Nome != amostra.AbaResumo {
		t.Fatalf("abas = %+v", abas)
	}

	nova := abas[0]
	if nova.Problema != "" || nova.ColunaInicial != "B" ||
		nova.Cabecalho != (domain.Cabecalho{Titulo: "Timesheet Exemplo", Colaborador: amostra.Colaborador, Projeto: "ABC/XYZ", Perfil: "Analista"}) {
		t.Errorf("cabeçalho = %+v", nova)
	}
	if nova.Logo == nil || !bytes.HasPrefix(nova.Logo.Conteudo, []byte("\x89PNG")) {
		t.Errorf("logo = %v", nova.Logo)
	}
	if !slices.Equal(nova.Projetos, amostra.Projetos) {
		t.Errorf("projetos = %v", nova.Projetos)
	}
	// 16/10 a 17/11 = 33 dias + 20/10 dividido; para na linha Total.
	if len(nova.Linhas) != 34 {
		t.Fatalf("linhas = %d", len(nova.Linhas))
	}
	primeira := nova.Linhas[0]
	if primeira.Linha != 8 || primeira.Data != dia("2026-10-16") || primeira.Ticket != "ABC-1" || primeira.ProjetoSistema != "ABC" ||
		primeira.Atividade != "[SR-1- ABC] Ajustar relatório" || primeira.Tarefa != "Ajustes no relatório mensal" || primeira.Ajuste != "" {
		t.Errorf("primeira = %+v", primeira)
	}
	dividida := nova.Linhas[4]
	if dividida.Data != dia("2026-10-20") || dividida.Ajuste != "+1h" || dividida.Ticket != "123456" || dividida.ProjetoSistema != "XYZ" {
		t.Errorf("20/10 = %+v", dividida)
	}
	if ultima := nova.Linhas[33]; ultima.Data != dia("2026-11-17") || ultima.Linha != 41 {
		t.Errorf("última = %+v", ultima)
	}

	antiga := abas[1]
	if antiga.Problema != "" || antiga.Logo != nil || antiga.Projetos != nil || len(antiga.Linhas) != 29 {
		t.Fatalf("antiga = %+v", antiga)
	}
	if l := antiga.Linhas[0]; l.ProjetoSistema != "XYZ" || l.Atividade != "Desenvolvimento" || l.Tarefa != "Tarefas do mês" || l.Ajuste != "" {
		t.Errorf("antiga, 16/02 = %+v", l)
	}
	if l := antiga.Linhas[28]; l.Data != dia("2025-03-15") {
		t.Errorf("ano errado = %+v", l)
	}

	if abas[2].Problema != problemaSemTabela {
		t.Errorf("resumo = %q", abas[2].Problema)
	}
}

// O que o app exporta volta igual: rótulos personalizados, lista oculta, coluna inicial.
func TestLerExportacaoDoApp(t *testing.T) {
	d := dados()
	d.Planilha.ColunaInicial = "C"
	b, _ := exportar(t, d)
	abas := lerBytes(t, b)
	if len(abas) != 1 {
		t.Fatalf("abas = %d", len(abas))
	}
	a := abas[0]
	if a.Problema != "" || a.ColunaInicial != "C" || a.Cabecalho != d.Planilha.Cabecalho || a.Logo == nil {
		t.Fatalf("aba = %+v", a)
	}
	if !slices.Equal(a.Projetos, d.ProjetosSistemas) {
		t.Errorf("projetos = %v", a.Projetos)
	}
	if len(a.Linhas) != len(d.Lancamentos) {
		t.Fatalf("linhas = %+v", a.Linhas)
	}
	for i, l := range d.Lancamentos {
		lida := a.Linhas[i]
		if lida.Data != l.Data || lida.Ticket != l.Ticket || lida.Ajuste != l.Ajuste || lida.ProjetoSistema != l.ProjetoSistema ||
			lida.Atividade != l.Atividade || lida.Tarefa != l.Tarefa {
			t.Errorf("linha %d = %+v, esperado %+v", i, lida, l)
		}
	}
}

func TestLerCelulasDiferentes(t *testing.T) {
	f := excelize.NewFile()
	aba := "16-10-2026 a 15-11-2026"
	_ = f.SetSheetName("Sheet1", aba)
	cab := []any{"DATA", "dia", "Horas", "Ajuste", "Projeto/Sistema", "Ticket", "Elemento PEP", "Atividade", "Tarefa"}
	_ = f.SetSheetRow(aba, "B2", &cab)
	linhas := [][]any{
		{"16/10/2026", nil, nil, nil, nil, 1.23e5},
		{"2026-10-17"},
		{"amanhã", nil, nil, nil, nil, nil, nil, "Reunião"},
		{12.5},
	}
	for i, l := range linhas {
		_ = f.SetSheetRow(aba, "B"+string(rune('3'+i)), &l)
	}
	dv := excelize.NewDataValidation(true)
	dv.Sqref = "F3:F9"
	_ = dv.SetDropList([]string{"ABC", " XYZ "})
	_ = f.AddDataValidation(aba, dv)
	var b bytes.Buffer
	_ = f.Write(&b)

	a := lerBytes(t, b.Bytes())[0]
	if a.Cabecalho.Titulo != "" || len(a.Linhas) != 4 {
		t.Fatalf("aba = %+v", a)
	}
	if a.Linhas[0].Data != dia("2026-10-16") || a.Linhas[0].Ticket != "123000" || a.Linhas[1].Data != dia("2026-10-17") {
		t.Errorf("datas em texto = %+v", a.Linhas[:2])
	}
	if a.Linhas[2].DataTexto != "amanhã" || !a.Linhas[2].Data.IsZero() || a.Linhas[3].DataTexto != "12.5" {
		t.Errorf("sem data = %+v", a.Linhas[2:])
	}
	if !slices.Equal(a.Projetos, []string{"ABC", "XYZ"}) {
		t.Errorf("lista literal = %v", a.Projetos)
	}
}

func TestLerNaoXlsx(t *testing.T) {
	if _, err := Ler(strings.NewReader("não é zip")); !errors.Is(err, ErrNaoEhXlsx) {
		t.Errorf("erro = %v", err)
	}
}

func TestListaDaValidacao(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	_, _ = f.NewSheet("Listas")
	_ = f.SetCellValue("Listas", "A1", "DEF")
	_ = f.SetCellValue("Listas", "A3", "GHI")
	l := &leitor{f: f, aba: "Sheet1"}
	if got := l.lista("'Listas'!$A$1:$A$3"); !slices.Equal(got, []string{"DEF", "GHI"}) {
		t.Errorf("outra aba = %v", got)
	}
	if got := l.lista("Listas!A1"); !slices.Equal(got, []string{"DEF"}) {
		t.Errorf("uma célula = %v", got)
	}
	for _, ruim := range []string{"A1:B2", "A5:A1", "XX", "A1:A5000", "Inexistente!A1:A2"} {
		if got := l.lista(ruim); got != nil {
			t.Errorf("%q = %v", ruim, got)
		}
	}
}
