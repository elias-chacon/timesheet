// Command feriados gera as migrações de dados do Timesheet (RN34, RN38).
//
// Hoje gera a lista de estados e municípios do IBGE uma única vez, em
// internal/store/migracoes-dados/0000_municipios.sql. Existindo o arquivo, não
// consulta nada; para atualizar, só por pedido explícito:
//
//	go run ./tools/feriados -municipios
//
// grava uma nova migração municipios-AAAAMMDD.sql com INSERT OR REPLACE (a
// anterior já foi aplicada nos bancos e não roda de novo). Nunca falha o
// build: IBGE fora do ar só avisa, e o próximo build tenta de novo.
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
)

const (
	urlIBGE     = "https://servicodados.ibge.gov.br/api/v1/localidades"
	dirDados    = "internal/store/migracoes-dados"
	arquivoBase = "0000_municipios.sql"
)

func main() {
	atualizar := flag.Bool("municipios", false, "gera de novo a lista de municípios (nova migração com INSERT OR REPLACE)")
	dir := flag.String("dir", dirDados, "pasta das migrações de dados")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := executar(ctx, *dir, urlIBGE, *atualizar, time.Now(), os.Stdout); err != nil {
		// Nunca falha o build (RN34): avisa e segue.
		fmt.Fprintln(os.Stderr, "feriados: aviso:", err)
	}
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
