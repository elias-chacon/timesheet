// Package xlsx grava a planilha de um período no padrão da planilha de
// referência (Padrão da Planilha, RF09, DT-03): cabeçalho com logo nas linhas
// 3 a 6, tabela a partir da linha 7, fórmulas de Dia e Horas com o valor já
// calculado, formatação condicional e lista de Projetos/Sistemas.
package xlsx

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // DecodeConfig da logo JPG
	_ "image/png"  // DecodeConfig da logo PNG
	"io"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// Dados é o que entra numa exportação.
type Dados struct {
	Planilha         domain.Planilha
	Lancamentos      []domain.Lancamento // em ordem de data e ordem
	Padrao           domain.Padrao       // rótulos e jornada atuais
	Logo             *domain.Logo        // logo da planilha (RN05); nil = sem logo
	ProjetosSistemas []string
}

// Posição fixa do cabeçalho e da tabela (RN06: só a coluna varia).
const (
	linhaTitulo     = 3
	linhaCabecalho  = 7
	primeiraLinha   = 8
	alturaTitulo    = 48.75 // pt
	alturaCabecalho = 18.75 // pt
	alturaLinhaPt   = 15.0
	maxAlturaPt     = 409.0
	// Célula mínima da logo (coluna 16,86 ≈ 123 px; linha 48,75 pt = 65 px).
	minLogoAlturaPx = 65
	// Logo exibida em até 300×150 px, proporcional (RN06).
	maxLogoLarguraPx = 300
	maxLogoAlturaPx  = 150
	margemLogoPx     = 8
)

// coluna da tabela, na ordem do padrão (Padrão da Planilha).
type coluna struct {
	chave   string
	largura float64
}

var colunas = []coluna{
	{"data", 16.86}, {"dia", 5.71}, {"horas", 10}, {"ajuste", 4.43}, {"projetoSistema", 16.86},
	{"ticket", 13.71}, {"elementoPep", 13.43}, {"atividade", 39.57}, {"tarefa", 79.14},
}

// Índices das colunas usadas nas fórmulas.
const (
	colData = iota
	colDia
	colHoras
	colAjuste
	colProjeto
	colTicket
	colPEP
	colAtividade
	colTarefa
)

// Cores da planilha de referência.
const (
	corCabecalhoTabela = "B4C6E7" // tema accent1 (4472C4) 60% mais claro
	corFimDeSemana     = "BFBFBF"
	corHojeFundo       = "FFEB9C"
	corHojeFonte       = "9C5700"
	corAusencia        = "00B050"
	corSemAtuacao      = "A9D08E" // tema accent6 (70AD47) 40% mais claro
	corTotal           = "FFFF00"
)

// ausenciasVerdes recebem a cor verde forte; "Sem Atuação" tem cor própria.
var ausenciasVerdes = []string{"Feriado", "Férias", "Atestado", "Declaração"}

// ErrSemAbas indica exportação sem nenhuma planilha.
var ErrSemAbas = errors.New("nenhuma planilha para exportar")

// Exportar grava o xlsx em w com uma aba por planilha, na ordem recebida
// (RN36: a do período aberto primeiro, ativa); cada aba com o título do seu
// período e o layout completo do seu snapshot (RN05). Em cada aba, primeiro o
// que não é célula (logo, comentário, formatação condicional, validação,
// página); depois as células em ordem pelo StreamWriter, o único modo do
// excelize que grava fórmula junto com o valor já calculado e o tipo certo
// (número em Horas, texto em Dia).
func Exportar(w io.Writer, abas ...Dados) error {
	if len(abas) == 0 {
		return ErrSemAbas
	}
	f := excelize.NewFile()
	defer f.Close()
	for i, d := range abas {
		e, err := novoExportador(f, d, i == 0)
		if err != nil {
			return err
		}
		for _, passo := range []func() error{
			e.logo, e.comentario, e.formatacaoCondicional, e.validacao, e.pagina, e.celulas,
		} {
			if err := passo(); err != nil {
				return err
			}
		}
	}
	f.SetActiveSheet(0)
	if err := f.SetCalcProps(&excelize.CalcPropsOptions{FullCalcOnLoad: ptr(true)}); err != nil {
		return err
	}
	return f.Write(w)
}

type exportador struct {
	d          Dados
	f          *excelize.File
	aba        string
	inicio     int // número da primeira coluna da tabela (A = 1)
	horas      map[int64]int
	jornada    int
	ultima     int     // última linha da tabela
	larguraA   float64 // largura da coluna da logo (Data)
	alturaLogo float64 // altura da linha do título/logo, em pt
}

// novoExportador prepara a aba da planilha d em f: a primeira renomeia a aba
// que o arquivo novo já tem; as outras são criadas depois dela.
func novoExportador(f *excelize.File, d Dados, primeira bool) (*exportador, error) {
	inicio := 2
	if c := d.Planilha.ColunaInicial; len(c) == 1 && c[0] >= 'A' && c[0] <= 'Z' {
		inicio = int(c[0]-'A') + 1
	}
	jornada := d.Padrao.JornadaMin
	if jornada <= 0 {
		jornada = domain.JornadaPadraoMin
	}
	horas, err := domain.HorasCalculadas(d.Lancamentos, jornada)
	if err != nil {
		return nil, err
	}
	if primeira {
		if err := f.SetSheetName("Sheet1", d.Planilha.Titulo); err != nil {
			return nil, err
		}
	} else {
		if i, err := f.GetSheetIndex(d.Planilha.Titulo); err != nil || i >= 0 {
			return nil, fmt.Errorf("aba %q repetida na exportação", d.Planilha.Titulo)
		}
		if _, err := f.NewSheet(d.Planilha.Titulo); err != nil {
			return nil, err
		}
	}
	ultima := primeiraLinha + max(len(d.Lancamentos), 1) - 1
	return &exportador{
		d: d, f: f, aba: d.Planilha.Titulo, inicio: inicio, horas: horas, jornada: jornada, ultima: ultima,
		larguraA: colunas[colData].largura, alturaLogo: alturaTitulo,
	}, nil
}

// celula devolve o endereço da coluna i da tabela (0 = Data) na linha.
func (e *exportador) celula(i, linha int) string {
	return fmt.Sprintf("%s%d", e.letra(i), linha)
}

func (e *exportador) letra(i int) string {
	nome, _ := excelize.ColumnNumberToName(e.inicio + i)
	return nome
}

// logo põe a imagem centralizada na célula da logo, que cresce até o tamanho
// exibido (até 300×150 px) e nunca fica menor que a célula padrão (RN06).
func (e *exportador) logo() error {
	if e.d.Logo == nil || len(e.d.Logo.Conteudo) == 0 {
		return nil
	}
	cfg, formato, err := image.DecodeConfig(bytes.NewReader(e.d.Logo.Conteudo))
	if err != nil {
		return fmt.Errorf("%w: %v", domain.ErrLogoInvalida, err)
	}
	escala := math.Min(1, math.Min(float64(maxLogoLarguraPx)/float64(cfg.Width), float64(maxLogoAlturaPx)/float64(cfg.Height)))
	largura := int(math.Round(float64(cfg.Width) * escala))
	altura := int(math.Round(float64(cfg.Height) * escala))
	celulaLargura := max(pixelsDaColuna(colunas[colData].largura), largura+margemLogoPx)
	celulaAltura := max(minLogoAlturaPx, altura+margemLogoPx)
	e.larguraA = math.Max(colunas[colData].largura, larguraDaColuna(celulaLargura))
	e.alturaLogo = math.Max(alturaTitulo, float64(celulaAltura)*0.75)

	extensao := ".png"
	if formato == "jpeg" {
		extensao = ".jpg"
	}
	return e.f.AddPictureFromBytes(e.aba, e.celula(colData, linhaTitulo), &excelize.Picture{
		Extension: extensao,
		File:      e.d.Logo.Conteudo,
		Format: &excelize.GraphicOptions{
			AltText:     "Logo",
			ScaleX:      escala,
			ScaleY:      escala,
			OffsetX:     (celulaLargura - largura) / 2,
			OffsetY:     (celulaAltura - altura) / 2,
			Positioning: "oneCell",
		},
	})
}

func (e *exportador) comentario() error {
	return e.f.AddComment(e.aba, excelize.Comment{
		Cell:      e.celula(colAtividade, linhaCabecalho),
		Author:    "Timesheet",
		Paragraph: []excelize.RichTextRun{{Text: "Exemplo: Desenvolvimento, Reunião"}},
	})
}

func (e *exportador) formatacaoCondicional() error {
	if len(e.d.Lancamentos) == 0 {
		return nil
	}
	area := fmt.Sprintf("%s:%s", e.celula(colData, primeiraLinha), e.celula(colTarefa, e.ultima))
	data := fmt.Sprintf("$%s%d", e.letra(colData), primeiraLinha)
	atividade := fmt.Sprintf("$%s%d", e.letra(colAtividade), primeiraLinha)

	verdes := make([]string, len(ausenciasVerdes))
	for i, a := range ausenciasVerdes {
		verdes[i] = fmt.Sprintf(`%s="%s"`, atividade, a)
	}
	regras := []struct {
		formula string
		estilo  excelize.Style
		parar   bool
	}{
		{fmt.Sprintf("WEEKDAY(%s,2)>5", data), excelize.Style{Fill: preenchimento(corFimDeSemana)}, true},
		{fmt.Sprintf("%s=TODAY()", data), excelize.Style{Fill: preenchimento(corHojeFundo), Font: &excelize.Font{Color: corHojeFonte}}, true},
		{"OR(" + strings.Join(verdes, ",") + ")", excelize.Style{Fill: preenchimento(corAusencia)}, false},
		{fmt.Sprintf(`%s="Sem Atuação"`, atividade), excelize.Style{Fill: preenchimento(corSemAtuacao)}, false},
	}
	opcoes := make([]excelize.ConditionalFormatOptions, 0, len(regras))
	for _, r := range regras {
		id, err := e.f.NewConditionalStyle(&r.estilo)
		if err != nil {
			return err
		}
		opcoes = append(opcoes, excelize.ConditionalFormatOptions{Type: "formula", Criteria: r.formula, Format: &id, StopIfTrue: r.parar})
	}
	return e.f.SetConditionalFormat(e.aba, area, opcoes)
}

// colunaDaLista é a coluna oculta, logo após a tabela, com os Projetos/Sistemas
// (a referência usava a coluna A visível).
func (e *exportador) colunaDaLista() int { return e.inicio + len(colunas) + 1 }

func (e *exportador) validacao() error {
	nomes := e.d.ProjetosSistemas
	if len(nomes) == 0 || len(e.d.Lancamentos) == 0 {
		return nil
	}
	letra, _ := excelize.ColumnNumberToName(e.colunaDaLista())
	dv := excelize.NewDataValidation(true)
	dv.Sqref = fmt.Sprintf("%s:%s", e.celula(colProjeto, primeiraLinha), e.celula(colProjeto, e.ultima))
	dv.SetSqrefDropList(fmt.Sprintf("$%s$1:$%s$%d", letra, letra, len(nomes)))
	return e.f.AddDataValidation(e.aba, dv)
}

// pagina: paisagem, uma página de largura.
func (e *exportador) pagina() error {
	if err := e.f.SetPageLayout(e.aba, &excelize.PageLayoutOptions{
		Orientation: ptr("landscape"),
		FitToWidth:  ptr(1),
		FitToHeight: ptr(0),
	}); err != nil {
		return err
	}
	return e.f.SetSheetProps(e.aba, &excelize.SheetPropsOptions{FitToPage: ptr(true)})
}

// linha a gravar: células por número de coluna e altura (0 = padrão).
type linha struct {
	celulas map[int]excelize.Cell
	altura  float64
}

func (e *exportador) celulas() error {
	estilos, err := e.novosEstilos()
	if err != nil {
		return err
	}
	linhas := map[int]*linha{}
	pegar := func(n int) *linha {
		if linhas[n] == nil {
			linhas[n] = &linha{celulas: map[int]excelize.Cell{}}
		}
		return linhas[n]
	}
	por := func(n, i int, c excelize.Cell) { pegar(n).celulas[e.inicio+i] = c }

	// Cabeçalho (linhas 3 a 6): logo, título e Colaborador/Projeto/Perfil mesclados.
	p := e.d.Planilha
	cabecalho := []struct {
		rotulo, valor string
		estilo        int
	}{
		{"", p.Cabecalho.Titulo, estilos.titulo},
		{e.d.Padrao.Rotulo("colaborador"), p.Cabecalho.Colaborador, estilos.valor},
		{e.d.Padrao.Rotulo("projeto"), p.Cabecalho.Projeto, estilos.valor},
		{e.d.Padrao.Rotulo("perfil"), p.Cabecalho.Perfil, estilos.valor},
	}
	for k, c := range cabecalho {
		n := linhaTitulo + k
		if k == 0 {
			por(n, colData, excelize.Cell{StyleID: estilos.logo})
			pegar(n).altura = e.alturaLogo
		} else {
			por(n, colData, excelize.Cell{StyleID: estilos.rotulo, Value: c.rotulo})
			pegar(n).altura = alturaCabecalho
		}
		por(n, 1, excelize.Cell{StyleID: c.estilo, Value: c.valor})
		for i := 2; i < len(colunas); i++ {
			por(n, i, excelize.Cell{StyleID: c.estilo})
		}
	}

	// Cabeçalho da tabela (linha 7) com os rótulos do padrão.
	for i, c := range colunas {
		por(linhaCabecalho, i, excelize.Cell{StyleID: estilos.cabecalhoTabela[i], Value: e.d.Padrao.Rotulo(c.chave)})
	}

	// Linhas: valores, Dia e Horas como fórmula com o valor calculado no Go (RN02).
	for k, l := range e.d.Lancamentos {
		n := primeiraLinha + k
		ultima := boolInt(n == e.ultima)
		var horas any
		if m, ok := e.horas[l.ID]; ok {
			horas = float64(m) / 1440
		}
		valores := []excelize.Cell{
			{Value: l.Data},
			{Value: domain.DiaDaSemana(l.Data), Formula: fmt.Sprintf(`TEXT(%s,"DDD")`, e.celula(colData, n))},
			{Value: horas, Formula: e.formulaHoras(n)},
			{Value: vazioNil(l.Ajuste)}, {Value: vazioNil(l.ProjetoSistema)}, {Value: vazioNil(l.Ticket)},
			{Value: vazioNil(l.ElementoPEP)}, {Value: vazioNil(l.Atividade)}, {Value: vazioNil(l.Tarefa)},
		}
		for i, c := range valores {
			c.StyleID = estilos.linha[i][ultima]
			por(n, i, c)
		}
		pegar(n).altura = alturaDaLinha(l.Tarefa, colunas[colTarefa].largura, l.Atividade, colunas[colAtividade].largura)
	}

	// Linha Total logo abaixo da tabela, em Dia e Horas, como na referência:
	// soma das Horas em [h]:mm:ss (passa de 24h), com o total do Go em cache.
	total := 0
	for _, m := range e.horas {
		total += m
	}
	n := e.ultima + 1
	por(n, colDia, excelize.Cell{StyleID: estilos.totalRotulo, Value: "Total"})
	por(n, colHoras, excelize.Cell{
		StyleID: estilos.totalHoras,
		Value:   float64(total) / 1440,
		Formula: fmt.Sprintf("SUM(%s:%s)", e.celula(colHoras, primeiraLinha), e.celula(colHoras, e.ultima)),
	})

	// Lista oculta de Projetos/Sistemas.
	if len(e.d.Lancamentos) > 0 {
		for k, nome := range e.d.ProjetosSistemas {
			pegar(k + 1).celulas[e.colunaDaLista()] = excelize.Cell{Value: nome}
		}
	}
	return e.gravar(linhas)
}

// gravar escreve as linhas em ordem crescente, como o StreamWriter exige.
func (e *exportador) gravar(linhas map[int]*linha) error {
	sw, err := e.f.NewStreamWriter(e.aba)
	if err != nil {
		return err
	}
	for i, c := range colunas {
		largura := c.largura
		if i == colData {
			largura = e.larguraA
		}
		if err := sw.SetColWidth(e.inicio+i, e.inicio+i, largura); err != nil {
			return err
		}
	}
	if len(e.d.ProjetosSistemas) > 0 {
		if err := sw.SetColVisible(e.colunaDaLista(), e.colunaDaLista(), false); err != nil {
			return err
		}
	}
	numeros := make([]int, 0, len(linhas))
	for n := range linhas {
		numeros = append(numeros, n)
	}
	slices.Sort(numeros)
	for _, n := range numeros {
		l := linhas[n]
		ultimaColuna := 0
		for c := range l.celulas {
			ultimaColuna = max(ultimaColuna, c)
		}
		valores := make([]any, ultimaColuna)
		for c, cel := range l.celulas {
			valores[c-1] = cel
		}
		var opcoes []excelize.RowOpts
		if l.altura > 0 {
			opcoes = append(opcoes, excelize.RowOpts{Height: l.altura})
		}
		if err := sw.SetRow(fmt.Sprintf("A%d", n), valores, opcoes...); err != nil {
			return err
		}
	}
	for k := 0; k < 4; k++ {
		if err := sw.MergeCell(e.celula(1, linhaTitulo+k), e.celula(colTarefa, linhaTitulo+k)); err != nil {
			return err
		}
	}
	return sw.Flush()
}

// formulaHoras reproduz a RN02 no Excel: sem ticket, vazio; com ticket,
// jornada ÷ linhas da data (arredondado ao minuto) + ajuste ("+1h", "-30m").
// O ajuste já foi validado no Go (RN03), então a fórmula só o interpreta.
func (e *exportador) formulaHoras(n int) string {
	data := "$" + e.letra(colData)
	ajuste := fmt.Sprintf("TRIM($%s%d)", e.letra(colAjuste), n)
	ticket := fmt.Sprintf("TRIM($%s%d)", e.letra(colTicket), n)
	intervalo := fmt.Sprintf("%s$%d:%s$%d", data, primeiraLinha, data, e.ultima)
	return fmt.Sprintf(`IF(%s="","",(ROUND(%d/COUNTIF(%s,%s%d),0)+IF(%s="",0,IF(LEFT(%s,1)="-",-1,1)*VALUE(MID(%s,2,LEN(%s)-2))*IF(UPPER(RIGHT(%s,1))="H",60,1)))/1440)`,
		ticket, e.jornada, intervalo, data, n, ajuste, ajuste, ajuste, ajuste, ajuste)
}

type estilos struct {
	logo, titulo, rotulo, valor int
	totalRotulo, totalHoras     int
	cabecalhoTabela             []int
	linha                       [][2]int // por coluna: linha comum e última (borda grossa embaixo)
}

func (e *exportador) novosEstilos() (estilos, error) {
	var s estilos
	novo := func(st *excelize.Style) int {
		if st.Font == nil {
			st.Font = &excelize.Font{Family: "Calibri", Size: 11}
		}
		id, err := e.f.NewStyle(st)
		if err != nil {
			panic(err) // só com estilo malformado no código
		}
		return id
	}
	centro := &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}
	s.logo = novo(&excelize.Style{
		Border:    bordas(2, 2, 2, 2),
		Fill:      preenchimento(strings.TrimPrefix(e.d.Planilha.LogoFundo, "#")), // cópia do padrão (RN05)
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	s.titulo = novo(&excelize.Style{Font: &excelize.Font{Family: "Calibri", Bold: true, Size: 26}, Border: bordas(2, 2, 2, 2), Alignment: centro})
	s.rotulo = novo(&excelize.Style{
		Font: &excelize.Font{Family: "Calibri", Bold: true, Size: 11}, Border: bordas(2, 2, 2, 2),
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	s.valor = novo(&excelize.Style{Font: &excelize.Font{Family: "Calibri", Bold: true, Size: 14}, Border: bordas(2, 2, 2, 2), Alignment: centro})

	ultimaColuna := len(colunas) - 1
	for i := range colunas {
		esquerda, direita := 1, 1
		if i == 0 {
			esquerda = 2
		}
		if i == ultimaColuna {
			direita = 2
		}
		s.cabecalhoTabela = append(s.cabecalhoTabela, novo(&excelize.Style{
			Font:      &excelize.Font{Family: "Calibri", Bold: true, Size: 11},
			Fill:      preenchimento(corCabecalhoTabela),
			Border:    bordas(esquerda, direita, 2, 2),
			Alignment: centro,
		}))
	}

	formatoTotal := "[h]:mm:ss;@"
	totalEstilo := func(formato *string) int {
		return novo(&excelize.Style{
			Font:         &excelize.Font{Family: "Calibri", Bold: true, Size: 11},
			Fill:         preenchimento(corTotal),
			Border:       bordas(2, 2, 0, 2),
			Alignment:    &excelize.Alignment{Horizontal: "center", Vertical: "center"},
			CustomNumFmt: formato,
		})
	}
	s.totalRotulo, s.totalHoras = totalEstilo(nil), totalEstilo(&formatoTotal)

	formatoHoras, formatoTexto := "h:mm;@", "@"
	for i, c := range colunas {
		esquerda, direita := 1, 1
		if i == 0 {
			esquerda = 2
		}
		if i == ultimaColuna {
			direita = 2
		}
		var par [2]int
		for ultima := range 2 {
			st := excelize.Style{
				Font:      &excelize.Font{Family: "Calibri", Size: 11},
				Border:    bordas(esquerda, direita, 1, 1+ultima),
				Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
			}
			switch c.chave {
			case "data":
				st.Font.Bold = true
				st.NumFmt = 14 // data curta do sistema, como a referência
			case "dia":
				st.Font.Bold = true
			case "horas":
				st.CustomNumFmt = &formatoHoras
			case "atividade", "tarefa":
				st.Font.Bold = true
				st.Alignment = &excelize.Alignment{Horizontal: "left", Vertical: "top", WrapText: true}
				st.CustomNumFmt = &formatoTexto
			default:
				st.CustomNumFmt = &formatoTexto
			}
			par[ultima] = novo(&st)
		}
		s.linha = append(s.linha, par)
	}
	return s, nil
}

// alturaDaLinha estima a altura para o texto quebrado de Atividade e Tarefa
// (o Excel não reajusta sozinho ao abrir).
func alturaDaLinha(tarefa string, larguraTarefa float64, atividade string, larguraAtividade float64) float64 {
	linhas := max(linhasDoTexto(tarefa, larguraTarefa), linhasDoTexto(atividade, larguraAtividade))
	return math.Min(maxAlturaPt, float64(linhas)*alturaLinhaPt)
}

func linhasDoTexto(texto string, largura float64) int {
	porLinha := max(1, int(largura))
	total := 0
	for _, paragrafo := range strings.Split(texto, "\n") {
		total += max(1, (utf8.RuneCountInString(paragrafo)+porLinha-1)/porLinha)
	}
	return total
}

// pixelsDaColuna e larguraDaColuna convertem a largura do Excel (caracteres
// do Calibri 11: 7 px por dígito + 5 px de margem) em pixels e de volta,
// arredondando a largura para cima para não cortar a logo.
func pixelsDaColuna(largura float64) int {
	return int(math.Round(largura*7 + 5))
}

func larguraDaColuna(pixels int) float64 {
	return math.Ceil(float64(pixels-5)/7*100) / 100
}

func bordas(esquerda, direita, cima, baixo int) []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "000000", Style: esquerda},
		{Type: "right", Color: "000000", Style: direita},
		{Type: "top", Color: "000000", Style: cima},
		{Type: "bottom", Color: "000000", Style: baixo},
	}
}

func preenchimento(cor string) excelize.Fill {
	if cor == "" {
		return excelize.Fill{}
	}
	return excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{cor}}
}

// vazioNil evita gravar célula com texto vazio (fica só o estilo).
func vazioNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func ptr[T any](v T) *T { return &v }
