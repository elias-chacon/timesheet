// Command feriados gera as migrações de dados do Timesheet (RN34, RN38).
//
// 1) Lista de estados e municípios do IBGE, uma única vez, em
// internal/store/migracoes-dados/0000_municipios.sql. Existindo o arquivo, não
// consulta nada; para atualizar, só por pedido explícito:
//
//	go run ./tools/feriados -municipios
//
// grava uma nova migração municipios-AAAAMMDD.sql com INSERT OR REPLACE (a
// anterior já foi aplicada nos bancos e não roda de novo).
//
// 2) Feriados estaduais e municipais do ano do build (AAAA.sql) com a chave
// FERIADOSAPI_TOKEN (ambiente ou .env), só se o ano ainda não tem migração;
// o que o limite da API deixar de fora vai num AAAA-2.sql no build seguinte.
//
// Nunca falha o build: API fora do ar só avisa, e o próximo build tenta.
//
//	go run ./tools/feriados -conferir bin internal/store/migracoes-dados
//
// sai com erro se a chave aparecer em algum arquivo (RNF12).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/feriadosapi"
)

const (
	urlIBGE     = "https://servicodados.ibge.gov.br/api/v1/localidades"
	dirDados    = "internal/store/migracoes-dados"
	arquivoBase = "0000_municipios.sql"
)

func main() {
	atualizar := flag.Bool("municipios", false, "gera de novo a lista de municípios (nova migração com INSERT OR REPLACE)")
	dir := flag.String("dir", dirDados, "pasta das migrações de dados")
	verificar := flag.Bool("conferir", false, "procura a chave FERIADOSAPI_TOKEN nos arquivos dados (RNF12)")
	flag.Parse()
	chave := chaveDoBuild(os.Getenv, ".env")
	if *verificar {
		os.Exit(conferirArquivos(chave, flag.Args(), os.Stdout))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	agora := time.Now()
	if err := executar(ctx, *dir, urlIBGE, *atualizar, agora, os.Stdout); err != nil {
		// Nunca falha o build (RN34): avisa e segue.
		fmt.Fprintln(os.Stderr, "feriados: aviso:", err)
	}
	if err := gerarAno(ctx, *dir, feriadosapi.Novo(), chave, agora.Year(), agora, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "feriados: aviso:", err)
	}
}

// conferirArquivos devolve o código de saída: 1 se a chave estiver em algum arquivo.
func conferirArquivos(chave string, caminhos []string, saida io.Writer) int {
	if chave == "" {
		fmt.Fprintf(saida, "feriados: sem %s; nada a conferir\n", variavelChave)
		return 0
	}
	achados, err := conferir(chave, caminhos)
	if err != nil {
		fmt.Fprintln(saida, "feriados: erro ao conferir:", err)
		return 1
	}
	for _, a := range achados {
		fmt.Fprintf(saida, "feriados: a chave da API está em %s\n", a)
	}
	if len(achados) > 0 {
		return 1
	}
	fmt.Fprintf(saida, "feriados: chave ausente de %s\n", strings.Join(caminhos, ", "))
	return 0
}

// executar gera a lista de municípios se falta (ou se atualizar), em dir.
func executar(ctx context.Context, dir, base string, atualizar bool, agora time.Time, saida io.Writer) error {
	destino := filepath.Join(dir, arquivoBase)
	modo := "INSERT OR IGNORE"
	if _, err := os.Stat(destino); err == nil {
		if !atualizar {
			fmt.Fprintln(saida, "feriados: lista de municípios já existe; nada a consultar")
			return nil
		}
		destino = filepath.Join(dir, "municipios-"+agora.Format("20060102")+".sql")
		modo = "INSERT OR REPLACE"
	}
	estados, municipios, err := baixar(ctx, base)
	if err != nil {
		return fmt.Errorf("lista do IBGE não gerada (tenta no próximo build): %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(destino, []byte(script(estados, municipios, modo)), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(saida, "feriados: %d estados e %d municípios em %s; versione o arquivo\n", len(estados), len(municipios), destino)
	return nil
}

func baixar(ctx context.Context, base string) ([]domain.Estado, []domain.Municipio, error) {
	var ufs []struct {
		Sigla string `json:"sigla"`
		Nome  string `json:"nome"`
	}
	if err := obter(ctx, base+"/estados", &ufs); err != nil {
		return nil, nil, err
	}
	var mun []struct {
		ID   int    `json:"municipio-id"`
		Nome string `json:"municipio-nome"`
		UF   string `json:"UF-sigla"`
	}
	if err := obter(ctx, base+"/municipios?view=nivelado", &mun); err != nil {
		return nil, nil, err
	}
	estados := make([]domain.Estado, 0, len(ufs))
	conhecidas := map[string]bool{}
	for _, u := range ufs {
		estados = append(estados, domain.Estado{UF: u.Sigla, Nome: u.Nome})
		conhecidas[u.Sigla] = true
	}
	municipios := make([]domain.Municipio, 0, len(mun))
	for _, m := range mun {
		if m.ID == 0 || m.Nome == "" || !conhecidas[m.UF] {
			return nil, nil, fmt.Errorf("município inválido na resposta: %+v", m)
		}
		municipios = append(municipios, domain.Municipio{IBGE: m.ID, Nome: m.Nome, UF: m.UF})
	}
	if len(estados) != 27 || len(municipios) < 5000 {
		return nil, nil, fmt.Errorf("resposta incompleta: %d estados e %d municípios", len(estados), len(municipios))
	}
	sort.Slice(estados, func(i, j int) bool { return estados[i].UF < estados[j].UF })
	sort.Slice(municipios, func(i, j int) bool { return municipios[i].IBGE < municipios[j].IBGE })
	return estados, municipios, nil
}

func obter(ctx context.Context, url string, destino any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(destino)
}

// script monta a migração de dados (RN38): só tabelas de referência.
func script(estados []domain.Estado, municipios []domain.Municipio, modo string) string {
	var b strings.Builder
	b.WriteString("-- Estados e municípios do IBGE (API de localidades), gerado por tools/feriados (RN34, RN38).\n")
	b.WriteString("-- Não edite à mão: para atualizar, go run ./tools/feriados -municipios.\n")
	fmt.Fprintf(&b, "%s INTO estado (uf, nome) VALUES\n", modo)
	for i, e := range estados {
		fmt.Fprintf(&b, "('%s', %s)%s\n", e.UF, texto(e.Nome), fimDeLinha(i, len(estados)))
	}
	const porBloco = 500
	for i, m := range municipios {
		if i%porBloco == 0 {
			fmt.Fprintf(&b, "%s INTO municipio (ibge, nome, nome_busca, uf) VALUES\n", modo)
		}
		fim := ","
		if i%porBloco == porBloco-1 || i == len(municipios)-1 {
			fim = ";"
		}
		fmt.Fprintf(&b, "(%d, %s, %s, '%s')%s\n", m.IBGE, texto(m.Nome), texto(domain.NomeBusca(m.Nome)), m.UF, fim)
	}
	return b.String()
}

func texto(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func fimDeLinha(i, n int) string {
	if i == n-1 {
		return ";"
	}
	return ","
}
