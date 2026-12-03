// Command pipeline espera o pipeline de um commit num GitLab (CE 8.13+, API v3) e
// mostra o resultado de cada job; em job com falha, imprime o fim do log.
// Só faz leituras (GET). Token pessoal em GITLAB_TOKEN, nunca impresso.
//
// Uso (na raiz do repositório):
//
//	go run ./tools/pipeline [-sha COMMIT] [-espera 20m] [-linhas 40] [-remote origin]
//
// Servidor e projeto vêm da URL do remote (-remote; -url e -projeto sobrescrevem).
// -sha aceita SHA curto ou ref (padrão HEAD). Sai com código 1 se algum job obrigatório falhar.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

const variavelToken = "GITLAB_TOKEN"

var errFalhou = errors.New("pipeline com falha")

// job é o subconjunto de /projects/:id/repository/commits/:sha/builds (API v3).
type job struct {
	ID         int64  `json:"id"`
	Nome       string `json:"name"`
	Estagio    string `json:"stage"`
	Situacao   string `json:"status"`
	PodeFalhar bool   `json:"allow_failure"`
}

type cliente struct {
	base      string // https://host/api/v3/projects/<projeto codificado>
	token     string
	http      *http.Client
	intervalo time.Duration
}

func main() {
	sha := flag.String("sha", "HEAD", "commit, SHA curto ou ref")
	espera := flag.Duration("espera", 20*time.Minute, "tempo máximo de espera")
	linhas := flag.Int("linhas", 40, "linhas finais do log de cada job com falha")
	remote := flag.String("remote", "origin", "remote git do GitLab (dá servidor e projeto)")
	servidor := flag.String("url", "", "URL do GitLab (padrão: a do remote)")
	projeto := flag.String("projeto", "", "grupo/projeto (padrão: o do remote)")
	flag.Parse()

	if *servidor == "" || *projeto == "" {
		endereco, err := exec.Command("git", "remote", "get-url", *remote).Output()
		if err != nil {
			fmt.Fprintf(os.Stderr, "pipeline: git remote get-url %s: %v\n", *remote, err)
			os.Exit(2)
		}
		s, p, err := doRemote(strings.TrimSpace(string(endereco)))
		if err != nil {
			fmt.Fprintln(os.Stderr, "pipeline:", err)
			os.Exit(2)
		}
		if *servidor == "" {
			*servidor = s
		}
		if *projeto == "" {
			*projeto = p
		}
	}

	token := os.Getenv(variavelToken)
	if token == "" {
		fmt.Fprintf(os.Stderr, "pipeline: defina %s (token pessoal do GitLab)\n", variavelToken)
		os.Exit(2)
	}
	// A API v3 só aceita o SHA completo.
	completo, err := exec.Command("git", "rev-parse", *sha+"^{commit}").Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "pipeline: git rev-parse %s: %v\n", *sha, err)
		os.Exit(2)
	}
	*sha = strings.TrimSpace(string(completo))
	c := &cliente{
		base:      strings.TrimSuffix(*servidor, "/") + "/api/v3/projects/" + url.PathEscape(*projeto),
		token:     token,
		http:      &http.Client{Timeout: 30 * time.Second},
		intervalo: 15 * time.Second,
	}
	ctx, cancelar := context.WithTimeout(context.Background(), *espera)
	defer cancelar()
	if err := acompanhar(ctx, c, *sha, *linhas, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pipeline:", err)
		os.Exit(1)
	}
}

// doRemote extrai servidor (https://host) e grupo/projeto da URL de um remote
// HTTPS (https://host/grupo/projeto.git) ou SSH (git@host:grupo/projeto.git).
func doRemote(endereco string) (servidor, projeto string, err error) {
	var host, caminho string
	if u, e := url.Parse(endereco); e == nil && u.Scheme != "" && u.Host != "" {
		host, caminho = u.Host, u.Path
		if u.Scheme == "ssh" {
			host = u.Hostname()
		}
	} else if i := strings.Index(endereco, ":"); i > 0 && !strings.Contains(endereco[:i], "/") {
		host, caminho = endereco[:i], endereco[i+1:]
		if j := strings.LastIndex(host, "@"); j >= 0 {
			host = host[j+1:]
		}
	}
	projeto = strings.TrimSuffix(strings.Trim(caminho, "/"), ".git")
	if host == "" || !strings.Contains(projeto, "/") {
		return "", "", fmt.Errorf("remote %q não parece um projeto do GitLab", endereco)
	}
	return "https://" + host, projeto, nil
}

// acompanhar espera todos os jobs do commit terminarem e relata o resultado.
func acompanhar(ctx context.Context, c *cliente, sha string, linhas int, saida io.Writer) error {
	vistos := 0
	for {
		jobs, err := c.jobs(ctx, sha)
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("tempo esgotado esperando o pipeline de %s (%d jobs vistos)", curto(sha), vistos)
			}
			return err
		}
		vistos = len(jobs)
		if len(jobs) > 0 && todosTerminados(jobs) {
			return relatar(ctx, c, sha, jobs, linhas, saida)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("tempo esgotado esperando o pipeline de %s (%d jobs vistos)", curto(sha), len(jobs))
		case <-time.After(c.intervalo):
		}
	}
}

func relatar(ctx context.Context, c *cliente, sha string, jobs []job, linhas int, saida io.Writer) error {
	fmt.Fprintf(saida, "Pipeline do commit %s:\n", curto(sha))
	falhou := false
	for _, j := range jobs {
		marca := "ok"
		if j.Situacao != "success" {
			marca = j.Situacao
			if j.PodeFalhar {
				marca += " (opcional)"
			} else if j.Situacao != "skipped" {
				falhou = true
			}
		}
		fmt.Fprintf(saida, "  %-10s %-18s %s\n", j.Estagio, j.Nome, marca)
	}
	for _, j := range jobs {
		if j.Situacao != "failed" {
			continue
		}
		log, err := c.log(ctx, j.ID)
		if err != nil {
			return err
		}
		fmt.Fprintf(saida, "\n--- fim do log de %s (job %d) ---\n%s\n", j.Nome, j.ID, ultimasLinhas(log, linhas))
	}
	// No 8.13 a API de jobs não traz allow_failure: o status dos pipelines do
	// commit decide (job opcional com falha mantém o pipeline em "success").
	situacoes, err := c.situacoesPipeline(ctx, sha)
	if err != nil {
		return err
	}
	if len(situacoes) > 0 {
		fmt.Fprintf(saida, "\nPipelines do commit: %s\n", strings.Join(situacoes, ", "))
		for _, s := range situacoes {
			if !strings.HasSuffix(s, ": success") {
				return errFalhou
			}
		}
		return nil
	}
	if falhou {
		return errFalhou
	}
	return nil
}

// pipeline é o subconjunto de /projects/:id/pipelines (API v3, GitLab 8.11+).
type pipeline struct {
	ID       int64  `json:"id"`
	SHA      string `json:"sha"`
	Ref      string `json:"ref"`
	Situacao string `json:"status"`
}

// situacoesPipeline devolve "ref: status" de cada pipeline do commit (ex.: master e tag).
func (c *cliente) situacoesPipeline(ctx context.Context, sha string) ([]string, error) {
	corpo, err := c.get(ctx, "/pipelines?per_page=50")
	if err != nil {
		return nil, err
	}
	var lista []pipeline
	if err := json.Unmarshal(corpo, &lista); err != nil {
		return nil, fmt.Errorf("resposta inesperada da API: %w", err)
	}
	var situacoes []string
	for _, p := range lista {
		if p.SHA == sha {
			situacoes = append(situacoes, fmt.Sprintf("#%d %s: %s", p.ID, p.Ref, p.Situacao))
		}
	}
	return situacoes, nil
}

// jobs devolve o job mais recente de cada nome (retentativas criam novos IDs).
func (c *cliente) jobs(ctx context.Context, sha string) ([]job, error) {
	corpo, err := c.get(ctx, "/repository/commits/"+url.PathEscape(sha)+"/builds?per_page=100")
	if err != nil {
		return nil, err
	}
	var todos []job
	if err := json.Unmarshal(corpo, &todos); err != nil {
		return nil, fmt.Errorf("resposta inesperada da API: %w", err)
	}
	recentes := map[string]job{}
	var ordem []string
	for _, j := range todos {
		atual, visto := recentes[j.Nome]
		if !visto {
			ordem = append(ordem, j.Nome)
		}
		if !visto || j.ID > atual.ID {
			recentes[j.Nome] = j
		}
	}
	lista := make([]job, 0, len(ordem))
	for _, nome := range ordem {
		lista = append(lista, recentes[nome])
	}
	// Ordem de execução (a API devolve do mais novo para o mais antigo).
	sort.Slice(lista, func(a, b int) bool { return lista[a].ID < lista[b].ID })
	return lista, nil
}

func (c *cliente) log(ctx context.Context, id int64) (string, error) {
	corpo, err := c.get(ctx, fmt.Sprintf("/builds/%d/trace", id))
	return string(corpo), err
}

func (c *cliente) get(ctx context.Context, caminho string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+caminho, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("PRIVATE-TOKEN", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	corpo, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d", caminho, resp.StatusCode)
	}
	return corpo, nil
}

func todosTerminados(jobs []job) bool {
	for _, j := range jobs {
		switch j.Situacao {
		case "pending", "running", "created":
			return false
		}
	}
	return true
}

// ultimasLinhas devolve as n últimas linhas, sem códigos de cor ANSI.
func ultimasLinhas(texto string, n int) string {
	texto = semCores(strings.ReplaceAll(texto, "\r", ""))
	partes := strings.Split(strings.TrimRight(texto, "\n"), "\n")
	if len(partes) > n {
		partes = partes[len(partes)-n:]
	}
	return strings.Join(partes, "\n")
}

// semCores remove sequências ESC [ ... letra, sem regex (Diretriz 1.6).
func semCores(texto string) string {
	var b strings.Builder
	for i := 0; i < len(texto); i++ {
		if texto[i] == 0x1b && i+1 < len(texto) && texto[i+1] == '[' {
			j := i + 2
			for j < len(texto) && (texto[j] < '@' || texto[j] > '~') {
				j++
			}
			i = j
			continue
		}
		b.WriteByte(texto[i])
	}
	return b.String()
}

func curto(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
