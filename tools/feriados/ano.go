package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/feriadosapi"
)

// variavelChave é a chave da feriadosapi do build (RN34): ambiente do CI ou
// .env local; nunca no binário, no arquivo gerado nem no log (RNF12).
const variavelChave = "FERIADOSAPI_TOKEN"

// capitais: o plano grátis da API cobre só elas entre os municípios.
var capitais = map[string]int{
	"AC": 1200401, "AL": 2704302, "AP": 1600303, "AM": 1302603, "BA": 2927408, "CE": 2304400, "DF": 5300108,
	"ES": 3205309, "GO": 5208707, "MA": 2111300, "MT": 5103403, "MS": 5002704, "MG": 3106200, "PA": 1501402,
	"PB": 2507507, "PR": 4106902, "PE": 2611606, "PI": 2211001, "RJ": 3304557, "RN": 2408102, "RS": 4314902,
	"RO": 1100205, "RR": 1400100, "SC": 4205407, "SP": 3550308, "SE": 2800308, "TO": 1721000,
}

// escoposDoBuild: as 27 UFs e as 27 capitais, em ordem estável.
func escoposDoBuild() []domain.Escopo {
	ufs := make([]string, 0, len(capitais))
	for uf := range capitais {
		ufs = append(ufs, uf)
	}
	sort.Strings(ufs)
	var e []domain.Escopo
	for _, uf := range ufs {
		e = append(e, domain.EscopoUF(uf))
	}
	for _, uf := range ufs {
		e = append(e, domain.EscopoMunicipio(capitais[uf]))
	}
	return e
}

type fonteAPI interface {
	Feriados(ctx context.Context, chave string, escopo domain.Escopo, ano int) ([]domain.FeriadoReferencia, error)
}

var arquivoDoAno = regexp.MustCompile(`^(\d{4})(?:-(\d+))?\.sql$`)

// pendentesDoAno diz o que falta do ano: nil = completo; sem arquivo, todos.
// Devolve também o nome do próximo arquivo (AAAA.sql, depois AAAA-2.sql…).
func pendentesDoAno(dir string, ano int) ([]domain.Escopo, string, error) {
	entradas, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, "", err
	}
	ultimo, n := "", 0
	for _, e := range entradas {
		m := arquivoDoAno.FindStringSubmatch(e.Name())
		if m == nil || m[1] != strconv.Itoa(ano) {
			continue
		}
		k := 1
		if m[2] != "" {
			k, _ = strconv.Atoi(m[2])
		}
		if k > n {
			ultimo, n = e.Name(), k
		}
	}
	if ultimo == "" {
		return escoposDoBuild(), fmt.Sprintf("%d.sql", ano), nil
	}
	faltou, err := lerFaltou(filepath.Join(dir, ultimo))
	return faltou, fmt.Sprintf("%d-%d.sql", ano, n+1), err
}

const prefixoFaltou = "-- faltou: "

func lerFaltou(caminho string) ([]domain.Escopo, error) {
	f, err := os.Open(caminho)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var faltou []domain.Escopo
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	for s.Scan() {
		if resto, ok := strings.CutPrefix(s.Text(), prefixoFaltou); ok {
			for _, e := range strings.Split(resto, ",") {
				if e = strings.TrimSpace(e); e != "" {
					faltou = append(faltou, domain.Escopo(e))
				}
			}
		}
	}
	return faltou, s.Err()
}

// gerarAno cria a migração de dados do ano que falta (RN34): uma chamada por
// escopo; limite, chave ou rede param as chamadas, o que veio é gravado e o
// resto fica anotado em "-- faltou:" para o próximo build. Nunca falha o build.
func gerarAno(ctx context.Context, dir string, fonte fonteAPI, chave string, ano int, agora time.Time, saida io.Writer) error {
	pendentes, nome, err := pendentesDoAno(dir, ano)
	if err != nil {
		return err
	}
	if len(pendentes) == 0 {
		fmt.Fprintf(saida, "feriados: %d já carregado; nada a consultar\n", ano)
		return nil
	}
	if chave == "" {
		fmt.Fprintf(saida, "feriados: sem %s, feriados estaduais e municipais de %d não gerados (o app busca com a chave do usuário)\n",
			variavelChave, ano)
		return nil
	}
	var itens []domain.FeriadoReferencia
	var completos, faltou []domain.Escopo
	parou := ""
	for i, e := range pendentes {
		chamada, cancelar := context.WithTimeout(ctx, feriadosapi.TempoLimite)
		lista, err := fonte.Feriados(chamada, chave, e, ano)
		cancelar()
		switch {
		case err == nil:
			itens = append(itens, lista...)
			completos = append(completos, e)
			continue
		case errors.Is(err, feriadosapi.ErrForaDoPlano):
			fmt.Fprintf(saida, "feriados: aviso: %s fora do plano da API; ignorado\n", e)
			continue
		}
		faltou, parou = pendentes[i:], motivoDeParar(err)
		break
	}
	if len(completos) == 0 {
		return fmt.Errorf("feriados de %d não gerados (%s); tenta no próximo build", ano, parou)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	destino := filepath.Join(dir, nome)
	if err := os.WriteFile(destino, []byte(scriptAno(ano, itens, completos, faltou, agora)), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(saida, "feriados: %d feriados de %d (%d escopos) em %s; versione o arquivo\n", len(itens), ano, len(completos), destino)
	if len(faltou) > 0 {
		fmt.Fprintf(saida, "feriados: aviso: %s; faltaram %d escopos, o próximo build tenta\n", parou, len(faltou))
	}
	return nil
}

func motivoDeParar(err error) string {
	var limite feriadosapi.ErrLimite
	switch {
	case errors.As(err, &limite):
		return "limite da API atingido"
	case errors.Is(err, feriadosapi.ErrChaveInvalida):
		return "chave da API inválida"
	}
	return "API sem resposta"
}

// scriptAno monta a migração (RN38): só feriado_referencia e feriado_carga.
func scriptAno(ano int, itens []domain.FeriadoReferencia, completos, faltou []domain.Escopo, agora time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "-- Feriados estaduais e municipais de %d (feriadosapi: 27 UFs e 27 capitais, com pontos\n", ano)
	b.WriteString("-- facultativos), gerado por tools/feriados (RN34, RN38). Não edite à mão.\n")
	if len(faltou) > 0 {
		nomes := make([]string, len(faltou))
		for i, e := range faltou {
			nomes[i] = string(e)
		}
		b.WriteString(prefixoFaltou + strings.Join(nomes, ", ") + "\n")
	}
	sort.SliceStable(itens, func(i, j int) bool {
		if !itens[i].Data.Equal(itens[j].Data) {
			return itens[i].Data.Before(itens[j].Data)
		}
		return itens[i].IDAPI < itens[j].IDAPI
	})
	vistos := map[string]bool{}
	for _, r := range itens {
		if vistos[r.IDAPI] {
			continue
		}
		vistos[r.IDAPI] = true
		ibge := "NULL"
		if r.Abrangencia == domain.AbrangenciaMunicipal {
			ibge = strconv.Itoa(r.IBGE)
		}
		fmt.Fprintf(&b, "INSERT OR IGNORE INTO feriado_referencia (id_api, data, nome, abrangencia, facultativo, uf, ibge) VALUES (%s, '%s', %s, '%s', %d, '%s', %s);\n",
			texto(r.IDAPI), r.Data.Format(domain.FormatoData), texto(r.Nome), r.Abrangencia, bit(r.Facultativo), r.UF, ibge)
	}
	em := agora.UTC().Format(time.RFC3339)
	for _, e := range completos {
		fmt.Fprintf(&b, "INSERT OR IGNORE INTO feriado_carga (ano, escopo, origem, em) VALUES (%d, '%s', 'build', '%s');\n", ano, e, em)
	}
	return b.String()
}

func bit(v bool) int {
	if v {
		return 1
	}
	return 0
}

// chaveDoBuild lê FERIADOSAPI_TOKEN do ambiente ou, sem ele, do .env local.
func chaveDoBuild(getenv func(string) string, arquivoEnv string) string {
	if v := strings.TrimSpace(getenv(variavelChave)); v != "" {
		return v
	}
	conteudo, err := os.ReadFile(arquivoEnv)
	if err != nil {
		return ""
	}
	for _, linha := range strings.Split(string(conteudo), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(linha), variavelChave+"="); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// conferir procura a chave nos arquivos (RNF12); devolve os que a contêm.
func conferir(chave string, caminhos []string) ([]string, error) {
	var achados []string
	for _, raiz := range caminhos {
		err := filepath.WalkDir(raiz, func(caminho string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			conteudo, err := os.ReadFile(caminho)
			if err != nil {
				return err
			}
			if strings.Contains(string(conteudo), chave) {
				achados = append(achados, caminho)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return achados, nil
}
