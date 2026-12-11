// Package amostra monta um xlsx no padrão da planilha de referência, com dados
// neutros, para testar a importação (RF12, RN09) sem a planilha real: uma aba
// no layout novo (com ajuste, ticket numérico, logo e lista de Projetos/Sistemas),
// uma no layout antigo (sem a coluna de ajuste) e uma fora do padrão.
package amostra

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"time"

	"github.com/xuri/excelize/v2"
)

// Abas da amostra.
const (
	AbaNova     = "16-10-2026 a 15-11-2026"
	AbaAntiga   = "16-02-2026 a 15-03-2026"
	AbaResumo   = "Resumo"
	Colaborador = "Pessoa Exemplo"
)

// Projetos da lista validada da aba nova.
var Projetos = []string{"ABC", "XYZ", "ABC/XYZ"}

// Gravar escreve a amostra em w.
func Gravar(w io.Writer) error {
	f, err := Nova()
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Write(w)
}

// Nova monta a pasta de trabalho da amostra.
func Nova() (*excelize.File, error) {
	f := excelize.NewFile()
	if err := f.SetSheetName("Sheet1", AbaNova); err != nil {
		return nil, err
	}
	if err := abaNova(f); err != nil {
		return nil, err
	}
	if _, err := f.NewSheet(AbaAntiga); err != nil {
		return nil, err
	}
	if err := abaAntiga(f); err != nil {
		return nil, err
	}
	if _, err := f.NewSheet(AbaResumo); err != nil {
		return nil, err
	}
	if err := f.SetCellValue(AbaResumo, "A1", "Horas por mês"); err != nil {
		return nil, err
	}
	return f, nil
}

func dia(s string) time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return d
}

// linha de dados: data e os campos depois de Horas, na ordem do layout.
type linha struct {
	data   time.Time
	campos []any
}

func escrever(f *excelize.File, aba string, cabecalho []any, linhas []linha) error {
	topo := [][]any{
		{"Timesheet Exemplo"},
		{"Colaborador", Colaborador},
		{"Projeto", "ABC/XYZ"},
		{"Perfil", "Analista"},
	}
	for i, valores := range topo {
		col := "B"
		if i == 0 {
			col = "C"
		}
		celula := fmt.Sprintf("%s%d", col, 3+i)
		if err := f.SetSheetRow(aba, celula, &valores); err != nil {
			return err
		}
	}
	if err := f.SetSheetRow(aba, "B7", &cabecalho); err != nil {
		return err
	}
	n := 8
	for _, l := range linhas {
		valores := append([]any{l.data, nil, nil}, l.campos...)
		if err := f.SetSheetRow(aba, fmt.Sprintf("B%d", n), &valores); err != nil {
			return err
		}
		if err := f.SetCellFormula(aba, fmt.Sprintf("C%d", n), fmt.Sprintf(`TEXT(B%d,"DDD")`, n)); err != nil {
			return err
		}
		n++
	}
	if err := f.SetCellValue(aba, fmt.Sprintf("C%d", n), "Total"); err != nil {
		return err
	}
	return f.SetCellFormula(aba, fmt.Sprintf("D%d", n), fmt.Sprintf("SUM(D8:D%d)", n-1))
}

// abaNova: 16/10 a 17/11 (dois dias além do período, como na referência),
// 20/10 dividido com +1h e um ticket numérico, férias e feriado.
func abaNova(f *excelize.File) error {
	var linhas []linha
	for d := dia("2026-10-16"); !d.After(dia("2026-11-17")); d = d.AddDate(0, 0, 1) {
		campos := []any{nil, "ABC", "ABC-1", nil, "[SR-1- ABC] Ajustar relatório", "Ajustes no relatório mensal"}
		switch {
		case d.Weekday() == time.Saturday || d.Weekday() == time.Sunday:
			campos = nil
		case d.Equal(dia("2026-10-20")):
			linhas = append(linhas, linha{d, []any{"+1h", "XYZ", 123456, nil, "Revisar XYZ", "Revisão"}})
		case d.Equal(dia("2026-11-02")):
			campos = []any{nil, nil, nil, nil, "Feriado"}
		case d.After(dia("2026-11-03")) && d.Before(dia("2026-11-07")):
			campos = []any{nil, nil, nil, nil, "Ferias"}
		}
		linhas = append(linhas, linha{d, campos})
	}
	cabecalho := []any{"Data", "Dia", "Horas", nil, "Projeto/Sistema", "Ticket", "Elemento PEP", "Atividade", "Tarefa"}
	if err := escrever(f, AbaNova, cabecalho, linhas); err != nil {
		return err
	}
	// Lista de Projetos/Sistemas na coluna A, como na referência, e validação em F.
	if err := f.SetCellValue(AbaNova, "A57", "Projetos"); err != nil {
		return err
	}
	for i, p := range Projetos {
		if err := f.SetCellValue(AbaNova, fmt.Sprintf("A%d", 58+i), p); err != nil {
			return err
		}
	}
	dv := excelize.NewDataValidation(true)
	dv.Sqref = "F8:F40"
	dv.SetSqrefDropList("$A$58:$A$102")
	if err := f.AddDataValidation(AbaNova, dv); err != nil {
		return err
	}
	return f.AddPictureFromBytes(AbaNova, "B3", &excelize.Picture{Extension: ".png", File: logoPNG()})
}

// abaAntiga: layout sem a coluna de ajuste; última linha com o ano errado.
func abaAntiga(f *excelize.File) error {
	var linhas []linha
	for d := dia("2026-02-16"); !d.After(dia("2026-03-15")); d = d.AddDate(0, 0, 1) {
		var campos []any
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			campos = []any{"XYZ", nil, nil, "Desenvolvimento", "Tarefas do mês"}
		}
		linhas = append(linhas, linha{d, campos})
	}
	linhas = append(linhas, linha{dia("2025-03-15"), []any{"XYZ", nil, nil, "Desenvolvimento"}})
	cabecalho := []any{"Data", "Dia", "Horas", "Projeto/Sistema", "Ticket", "Elemento PEP", "Atividade", "Tarefa"}
	return escrever(f, AbaAntiga, cabecalho, linhas)
}

// logoPNG: quadrado navy 8×8, só para ter uma imagem no cabeçalho.
func logoPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := range 8 {
		for y := range 8 {
			img.Set(x, y, color.RGBA{0x0B, 0x16, 0x41, 0xFF})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
