package xlsx

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// ErrNaoEhXlsx indica arquivo que o excelize não consegue abrir.
var ErrNaoEhXlsx = errors.New("o arquivo não é uma planilha xlsx válida")

// Onde procurar a linha de cabeçalho da tabela (Data, Dia, Horas…).
const maxLinhasAteTabela = 30

// Problemas que deixam a aba inteira de fora.
const problemaSemTabela = "sem a tabela do timesheet (cabeçalho Data, Dia, Horas…)"

// Ler lê as abas de um xlsx no padrão da planilha (RF12): cabeçalho com logo
// nas 4 linhas acima da tabela e tabela com Data, Dia, Horas, ajuste (só no
// layout novo), Projeto/Sistema, Ticket, Elemento PEP, Atividade e Tarefa, até
// a linha Total. Lê os valores gravados (não recalcula fórmulas). As regras do
// que entra no banco ficam em domain.PrepararAba.
func Ler(r io.Reader) ([]domain.AbaImportada, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", ErrNaoEhXlsx, err)
	}
	defer f.Close()
	data1904 := false
	if props, err := f.GetWorkbookProps(); err == nil && props.Date1904 != nil {
		data1904 = *props.Date1904
	}
	var abas []domain.AbaImportada
	for _, nome := range f.GetSheetList() {
		abas = append(abas, lerAba(f, nome, data1904))
	}
	return abas, nil
}

// leitor guarda a grade de uma aba já lida.
type leitor struct {
	f        *excelize.File
	aba      string
	grade    [][]string
	data1904 bool
}

func (l *leitor) celula(linha, coluna int) string {
	if linha < 0 || linha >= len(l.grade) || coluna < 0 || coluna >= len(l.grade[linha]) {
		return ""
	}
	return strings.TrimSpace(l.grade[linha][coluna])
}

func lerAba(f *excelize.File, nome string, data1904 bool) domain.AbaImportada {
	aba := domain.AbaImportada{Nome: nome}
	grade, err := f.GetRows(nome, excelize.Options{RawCellValue: true})
	if err != nil {
		aba.Problema = fmt.Sprintf("não foi possível ler a aba (%v)", err)
		return aba
	}
	l := &leitor{f: f, aba: nome, grade: grade, data1904: data1904}
	topo, col, ok := l.cabecalhoDaTabela()
	if !ok {
		aba.Problema = problemaSemTabela
		return aba
	}
	aba.ColunaInicial, _ = excelize.ColumnNumberToName(col + 1)
	aba.Cabecalho = domain.Cabecalho{
		Titulo:      l.celula(topo-4, col+1),
		Colaborador: l.celula(topo-3, col+1),
		Projeto:     l.celula(topo-2, col+1),
		Perfil:      l.celula(topo-1, col+1),
	}

	// Layout novo: coluna de ajuste sem rótulo logo após Horas (9 colunas);
	// antigo: 8 colunas, Projeto/Sistema logo após Horas (Padrão da Planilha).
	novo := l.celula(topo, col+3) == "" || l.celula(topo, col+8) != ""
	c := colunasLidas{data: col, ajuste: -1, projeto: col + 3}
	if novo {
		c.ajuste, c.projeto = col+3, col+4
	}
	c.ticket, c.pep, c.atividade, c.tarefa = c.projeto+1, c.projeto+2, c.projeto+3, c.projeto+4

	for n := topo + 1; n < len(grade); n++ {
		if strings.EqualFold(l.celula(n, col+1), "Total") {
			break
		}
		aba.Linhas = append(aba.Linhas, l.linha(n, c))
	}
	aba.Logo = l.logo(topo, col)
	aba.Projetos = l.projetos(c.projeto)
	return aba
}

type colunasLidas struct {
	data, ajuste, projeto, ticket, pep, atividade, tarefa int
}

// cabecalhoDaTabela acha a linha com "Data" seguida de "Dia" (índices base 0).
func (l *leitor) cabecalhoDaTabela() (linha, coluna int, ok bool) {
	for n := 0; n < len(l.grade) && n < maxLinhasAteTabela; n++ {
		for c := range l.grade[n] {
			if strings.EqualFold(l.celula(n, c), "Data") && strings.EqualFold(l.celula(n, c+1), "Dia") {
				return n, c, true
			}
		}
	}
	return 0, 0, false
}

func (l *leitor) linha(n int, c colunasLidas) domain.LinhaImportada {
	r := domain.LinhaImportada{
		Linha:          n + 1,
		ProjetoSistema: l.celula(n, c.projeto),
		Ticket:         textoDeNumero(l.celula(n, c.ticket)),
		ElementoPEP:    textoDeNumero(l.celula(n, c.pep)),
		Atividade:      l.celula(n, c.atividade),
		Tarefa:         l.celula(n, c.tarefa),
	}
	if c.ajuste >= 0 {
		r.Ajuste = l.celula(n, c.ajuste)
	}
	texto := l.celula(n, c.data)
	if d, ok := dataDaCelula(texto, l.data1904); ok {
		r.Data = d
	} else {
		r.DataTexto = texto
	}
	return r
}

// dataDaCelula aceita o número de série do Excel (célula de data) e, se a
// data foi digitada como texto, dd/mm/aaaa ou aaaa-mm-dd.
func dataDaCelula(texto string, data1904 bool) (time.Time, bool) {
	if texto == "" {
		return time.Time{}, false
	}
	if serie, err := strconv.ParseFloat(texto, 64); err == nil {
		d, err := excelize.ExcelDateToTime(serie, data1904)
		if err != nil || d.Year() < 1990 || d.Year() > 2100 {
			return time.Time{}, false
		}
		return domain.Dia(d), true
	}
	for _, formato := range []string{"02/01/2006", time.DateOnly} {
		if d, err := time.Parse(formato, texto); err == nil {
			return d, true
		}
	}
	return time.Time{}, false
}

// textoDeNumero: ticket digitado como número (494064) volta sem casas decimais.
func textoDeNumero(texto string) string {
	if v, err := strconv.ParseFloat(texto, 64); err == nil && v == math.Trunc(v) && math.Abs(v) < 1e15 && strings.ContainsAny(texto, ".eE") {
		return strconv.FormatInt(int64(v), 10)
	}
	return texto
}

// logo: a primeira imagem ancorada no cabeçalho (acima da tabela).
func (l *leitor) logo(topo, col int) *domain.Logo {
	celulas, err := l.f.GetPictureCells(l.aba)
	if err != nil {
		return nil
	}
	for _, nome := range celulas {
		c, n, err := excelize.CellNameToCoordinates(nome)
		if err != nil || n > topo || c < col+1 {
			continue
		}
		fotos, err := l.f.GetPictures(l.aba, nome)
		if err != nil || len(fotos) == 0 {
			continue
		}
		return &domain.Logo{Conteudo: fotos[0].File}
	}
	return nil
}

// projetos lê a lista da validação de dados da coluna Projeto/Sistema
// (referência: $A$58:$A$102; exportação do app: coluna oculta após a tabela).
func (l *leitor) projetos(coluna int) []string {
	validacoes, err := l.f.GetDataValidations(l.aba)
	if err != nil {
		return nil
	}
	letra, _ := excelize.ColumnNumberToName(coluna + 1)
	for _, v := range validacoes {
		if v.Type != "list" || !strings.HasPrefix(strings.ToUpper(v.Sqref), letra) {
			continue
		}
		return l.lista(v.Formula1)
	}
	return nil
}

// lista resolve a origem da validação: "a,b,c" literal ou um intervalo de uma coluna.
func (l *leitor) lista(formula string) []string {
	formula = strings.TrimSpace(formula)
	if strings.HasPrefix(formula, `"`) {
		var nomes []string
		for _, n := range strings.Split(strings.Trim(formula, `"`), ",") {
			if n = strings.TrimSpace(n); n != "" {
				nomes = append(nomes, n)
			}
		}
		return nomes
	}
	aba := l.aba
	if i := strings.LastIndex(formula, "!"); i >= 0 {
		aba = strings.Trim(formula[:i], "'")
		formula = formula[i+1:]
	}
	de, ate, ok := strings.Cut(strings.ReplaceAll(formula, "$", ""), ":")
	if !ok {
		ate = de
	}
	c1, n1, err1 := excelize.CellNameToCoordinates(de)
	c2, n2, err2 := excelize.CellNameToCoordinates(ate)
	if err1 != nil || err2 != nil || c1 != c2 || n2 < n1 || n2-n1 > 1000 {
		return nil
	}
	var nomes []string
	for n := n1; n <= n2; n++ {
		nome, _ := excelize.CoordinatesToCellName(c1, n)
		valor, err := l.f.GetCellValue(aba, nome)
		if err != nil {
			return nil
		}
		if valor = strings.TrimSpace(valor); valor != "" {
			nomes = append(nomes, valor)
		}
	}
	return nomes
}
