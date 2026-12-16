package xlsx

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/elias-chacon/timesheet/internal/domain"
)

func dia(texto string) time.Time {
	d, err := time.Parse(domain.FormatoData, texto)
	if err != nil {
		panic(err)
	}
	return d
}

func pngDe(largura, altura int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, largura, altura))
	for x := range largura {
		for y := range altura {
			img.Set(x, y, color.NRGBA{0xF5, 0x82, 0x20, 0xFF})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func dados() Dados {
	return Dados{
		Planilha: domain.Planilha{
			ID: 1, Titulo: "16-10-2026 a 15-11-2026", Inicio: dia("2026-10-16"), Fim: dia("2026-11-15"),
			Cabecalho:     domain.Cabecalho{Titulo: "Timesheet", Colaborador: "Fulano", Projeto: "XYZ", Perfil: "Dev"},
			ColunaInicial: "B",
			LogoFundo:     "#F58220",
		},
		Lancamentos: []domain.Lancamento{
			{ID: 1, Data: dia("2026-10-16"), Ordem: 1, Ticket: "PROJ-1", ProjetoSistema: "ABC", Atividade: "Desenvolvimento", Tarefa: "Fiz"},
			{ID: 2, Data: dia("2026-10-16"), Ordem: 2, Ticket: "PROJ-2", Ajuste: "+1h", Atividade: "Reunião"},
			{ID: 3, Data: dia("2026-10-17"), Ordem: 1},
			{ID: 4, Data: dia("2026-10-19"), Ordem: 1, Atividade: "Feriado"},
		},
		Padrao:           domain.Padrao{JornadaMin: 480, Rotulos: map[string]string{"colaborador": "Nome"}},
		Logo:             &domain.Logo{Conteudo: pngDe(200, 100), Mime: "image/png"},
		ProjetosSistemas: []string{"ABC", "XYZ"},
	}
}

func exportar(t *testing.T, d Dados) ([]byte, *excelize.File) {
	t.Helper()
	var b bytes.Buffer
	if err := Exportar(&b, d); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return b.Bytes(), f
}

func valor(t *testing.T, f *excelize.File, aba, cel string) string {
	t.Helper()
	v, err := f.GetCellValue(aba, cel, excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestExportarLayout(t *testing.T) {
	_, f := exportar(t, dados())
	aba := "16-10-2026 a 15-11-2026"
	if abas := f.GetSheetList(); len(abas) != 1 || abas[0] != aba {
		t.Fatalf("abas = %v", abas)
	}
	esperado := map[string]string{
		"C3": "Timesheet", "B4": "Nome", "C4": "Fulano", "B5": "Projeto", "C5": "XYZ", "B6": "Perfil", "C6": "Dev",
		"B7": "Data", "C7": "Dia", "D7": "Horas", "E7": "", "F7": "Projeto/Sistema", "G7": "Ticket",
		"H7": "Elemento PEP", "I7": "Atividade", "J7": "Tarefa",
		"F8": "ABC", "G8": "PROJ-1", "I8": "Desenvolvimento", "J8": "Fiz", "E9": "+1h", "I11": "Feriado",
	}
	for cel, v := range esperado {
		if got := valor(t, f, aba, cel); got != v {
			t.Errorf("%s = %q, esperado %q", cel, got, v)
		}
	}
	mescladas, _ := f.GetMergeCells(aba)
	var faixas []string
	for _, m := range mescladas {
		faixas = append(faixas, m.GetStartAxis()+":"+m.GetEndAxis())
	}
	if strings.Join(faixas, " ") != "C3:J3 C4:J4 C5:J5 C6:J6" {
		t.Fatalf("mescladas = %v", faixas)
	}
	if d, _ := f.GetCellValue(aba, "B8"); d == "" {
		t.Fatal("data vazia")
	}
	if c, _ := f.GetCellFormula(aba, "C8"); c != `TEXT(B8,"DDD")` {
		t.Fatalf("fórmula do dia = %s", c)
	}
	if h, _ := f.GetCellFormula(aba, "D8"); !strings.Contains(h, "ROUND(480/COUNTIF($B$8:$B$11,$B8),0)") || !strings.HasPrefix(h, `IF(TRIM($G8)="",""`) {
		t.Fatalf("fórmula de horas = %s", h)
	}
	if w, _ := f.GetColWidth(aba, "J"); w < 79 {
		t.Fatalf("largura J = %v", w)
	}
	comentarios, _ := f.GetComments(aba)
	if len(comentarios) != 1 || comentarios[0].Cell != "I7" {
		t.Fatalf("comentários = %+v", comentarios)
	}
}

// Valores calculados no Go ficam em cache nas fórmulas (vistos sem recalcular).
func TestExportarValoresEmCache(t *testing.T) {
	arquivo, _ := exportar(t, dados())
	planilha := lerDoZip(t, arquivo, "xl/worksheets/sheet1.xml")
	for _, trecho := range []string{
		`<c r="D8" s="`,                 // estilo
		`<v>0.166666666666666</v>`,      // 15 dígitos, truncado como o excelize grava      // 4h ÷ 1440 (2 linhas no dia)
		`<v>0.208333333333333</v>`,      // 4h + 1h
		`<v>sex</v>`,                    // TEXT(B8,"DDD")
		`<f>TEXT(B8,&#34;DDD&#34;)</f>`, // fórmula mantida
	} {
		if !strings.Contains(planilha, trecho) {
			t.Errorf("sheet1.xml sem %s", trecho)
		}
	}
	if !regexp.MustCompile(`<c r="D8" s="\d+"><f>`).MatchString(planilha) { // número, sem t="str"
		t.Error("Horas gravada como texto")
	}
	if pasta := lerDoZip(t, arquivo, "xl/workbook.xml"); !strings.Contains(pasta, `fullCalcOnLoad="true"`) {
		t.Error("sem recálculo ao abrir")
	}
}

// Linha Total abaixo da tabela, como em todas as abas da referência.
func TestExportarTotal(t *testing.T) {
	arquivo, f := exportar(t, dados())
	aba := "16-10-2026 a 15-11-2026"
	if v := valor(t, f, aba, "C12"); v != "Total" {
		t.Fatalf("C12 = %q", v)
	}
	if formula, _ := f.GetCellFormula(aba, "D12"); formula != "SUM(D8:D11)" {
		t.Fatalf("D12 = %s", formula)
	}
	// 4h + 5h (ajuste +1h) = 9h = 0,375 dia, em cache.
	if planilha := lerDoZip(t, arquivo, "xl/worksheets/sheet1.xml"); !strings.Contains(planilha, "<f>SUM(D8:D11)</f><v>0.375</v>") {
		t.Fatal("total sem valor em cache")
	}
	if v, _ := f.GetCellValue(aba, "D12"); v != "9:00:00" {
		t.Fatalf("D12 formatado = %q", v)
	}
	estilo, _ := f.GetCellStyle(aba, "D12")
	st, _ := f.GetStyle(estilo)
	if !st.Font.Bold || len(st.Fill.Color) != 1 || st.Fill.Color[0] != "FFFF00" || *st.CustomNumFmt != "[h]:mm:ss;@" {
		t.Fatalf("estilo do total = %+v %+v", st.Font, st.Fill)
	}
	if v := valor(t, f, aba, "B12"); v != "" {
		t.Fatalf("B12 = %q", v)
	}
}

func TestExportarLogoFundoEValidacao(t *testing.T) {
	_, f := exportar(t, dados())
	aba := "16-10-2026 a 15-11-2026"
	fotos, err := f.GetPictures(aba, "B3")
	if err != nil || len(fotos) != 1 {
		t.Fatalf("logo = %d, %v", len(fotos), err)
	}
	// Logo 200×100 > célula padrão: coluna e linha crescem (RN06).
	if w, _ := f.GetColWidth(aba, "B"); pixelsDaColuna(w) < 200 {
		t.Fatalf("coluna da logo = %v (%d px)", w, pixelsDaColuna(w))
	}
	if h, _ := f.GetRowHeight(aba, 3); h < 100*0.75 {
		t.Fatalf("linha da logo = %v pt", h)
	}
	estilo, _ := f.GetCellStyle(aba, "B3")
	s, _ := f.GetStyle(estilo)
	if len(s.Fill.Color) != 1 || !strings.EqualFold(s.Fill.Color[0], "F58220") {
		t.Fatalf("fundo da logo = %+v", s.Fill)
	}
	validacoes, _ := f.GetDataValidations(aba)
	if len(validacoes) != 1 || validacoes[0].Sqref != "F8:F11" || validacoes[0].Formula1 != "$L$1:$L$2" {
		t.Fatalf("validação = %+v", validacoes)
	}
	if visivel, _ := f.GetColVisible(aba, "L"); visivel {
		t.Fatal("lista de projetos deveria ficar oculta")
	}
	condicionais, _ := f.GetConditionalFormats(aba)
	if regras := condicionais["B8:J11"]; len(regras) != 4 || regras[0].Criteria != "WEEKDAY($B8,2)>5" || !regras[0].StopIfTrue {
		t.Fatalf("condicionais = %+v", condicionais)
	}
}

func TestExportarLogoPequenaColunaInicialESemLista(t *testing.T) {
	d := dados()
	d.Planilha.ColunaInicial = "D"
	d.Planilha.LogoFundo = ""
	d.Logo = &domain.Logo{Conteudo: pngDe(40, 20)}
	d.ProjetosSistemas = nil
	_, f := exportar(t, d)
	aba := d.Planilha.Titulo
	if v := valor(t, f, aba, "D7"); v != "Data" {
		t.Fatalf("D7 = %q", v)
	}
	if v := valor(t, f, aba, "L7"); v != "Tarefa" {
		t.Fatalf("L7 = %q", v)
	}
	if w, _ := f.GetColWidth(aba, "D"); w < 16.8 || w > 16.9 {
		t.Fatalf("logo pequena mantém a coluna padrão: %v", w)
	}
	if h, _ := f.GetRowHeight(aba, 3); h != alturaTitulo {
		t.Fatalf("logo pequena mantém a linha padrão: %v", h)
	}
	if v, _ := f.GetDataValidations(aba); len(v) != 0 {
		t.Fatalf("sem lista, sem validação: %+v", v)
	}
	estilo, _ := f.GetCellStyle(aba, "D3")
	if s, _ := f.GetStyle(estilo); len(s.Fill.Color) != 0 {
		t.Fatalf("sem cor de fundo: %+v", s.Fill)
	}
}

func TestExportarSemLancamentosNemLogo(t *testing.T) {
	d := dados()
	d.Lancamentos, d.Logo = nil, nil
	_, f := exportar(t, d)
	if fotos, _ := f.GetPictures(d.Planilha.Titulo, "B3"); len(fotos) != 0 {
		t.Fatal("sem logo não grava imagem")
	}
}

func TestExportarRecusa(t *testing.T) {
	d := dados()
	d.Lancamentos[0].Ajuste = "1h"
	if err := Exportar(io.Discard, d); !errors.Is(err, domain.ErrAjusteInvalido) {
		t.Fatalf("ajuste inválido = %v", err)
	}
	d = dados()
	d.Logo = &domain.Logo{Conteudo: []byte("não é imagem")}
	if err := Exportar(io.Discard, d); !errors.Is(err, domain.ErrLogoInvalida) {
		t.Fatalf("logo inválida = %v", err)
	}
}

// Exportação do ano (RN36): uma aba por planilha, na ordem recebida, a
// primeira ativa, cada uma com o seu layout, logo, lista e cálculo.
func TestExportarVariasAbas(t *testing.T) {
	nova := dados()
	nova.Planilha.ID, nova.Planilha.Titulo = 2, "16-11-2026 a 15-12-2026"
	nova.Planilha.Inicio, nova.Planilha.Fim = dia("2026-11-16"), dia("2026-12-15")
	nova.Planilha.ColunaInicial = "A"
	nova.Lancamentos = []domain.Lancamento{{ID: 9, Data: dia("2026-11-16"), Ordem: 1, Ticket: "PROJ-9", Atividade: "Teste"}}
	antiga := dados()
	antiga.Logo = nil
	var b bytes.Buffer
	if err := Exportar(&b, nova, antiga); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if abas := f.GetSheetList(); strings.Join(abas, "|") != "16-11-2026 a 15-12-2026|16-10-2026 a 15-11-2026" {
		t.Fatalf("abas = %v", abas)
	}
	if f.GetActiveSheetIndex() != 0 {
		t.Fatalf("aba ativa = %d", f.GetActiveSheetIndex())
	}
	if v := valor(t, f, nova.Planilha.Titulo, "F8"); v != "PROJ-9" {
		t.Fatalf("ticket da aba nova (coluna A) = %q", v)
	}
	if v := valor(t, f, antiga.Planilha.Titulo, "G8"); v != "PROJ-1" {
		t.Fatalf("ticket da aba antiga (coluna B) = %q", v)
	}
	if fotos, _ := f.GetPictures(nova.Planilha.Titulo, "A3"); len(fotos) != 1 {
		t.Fatal("logo da aba nova")
	}
	if fotos, _ := f.GetPictures(antiga.Planilha.Titulo, "B3"); len(fotos) != 0 {
		t.Fatal("aba antiga sem logo não grava imagem")
	}
	for _, aba := range f.GetSheetList() {
		if dv, _ := f.GetDataValidations(aba); len(dv) != 1 {
			t.Errorf("%s: validações = %d", aba, len(dv))
		}
	}
}

func TestExportarAbasInvalidas(t *testing.T) {
	if err := Exportar(io.Discard); !errors.Is(err, ErrSemAbas) {
		t.Fatalf("sem abas = %v", err)
	}
	if err := Exportar(io.Discard, dados(), dados()); err == nil || !strings.Contains(err.Error(), "repetida") {
		t.Fatalf("aba repetida = %v", err)
	}
}

func TestLinhasEAlturas(t *testing.T) {
	if n := linhasDoTexto("", 10); n != 1 {
		t.Fatalf("vazio = %d", n)
	}
	if n := linhasDoTexto(strings.Repeat("a", 25)+"\nb", 10); n != 4 {
		t.Fatalf("quebra = %d", n)
	}
	if h := alturaDaLinha(strings.Repeat("x\n", 100), 79, "", 39); h != maxAlturaPt {
		t.Fatalf("altura máxima = %v", h)
	}
	if px := pixelsDaColuna(larguraDaColuna(200)); px != 200 {
		t.Fatalf("ida e volta = %d", px)
	}
}

func lerDoZip(t *testing.T, arquivo []byte, nome string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(arquivo), int64(len(arquivo)))
	if err != nil {
		t.Fatal(err)
	}
	r, err := z.Open(nome)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}
