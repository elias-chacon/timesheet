package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/feriadosapi"
)

// relogioAPI é um relógio de teste que anda.
type relogioAPI struct {
	mu sync.Mutex
	t  time.Time
}

func (r *relogioAPI) agora() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.t
}

func (r *relogioAPI) andar(d time.Duration) {
	r.mu.Lock()
	r.t = r.t.Add(d)
	r.mu.Unlock()
}

// fonteAPIFalsa responde por escopo e conta as chamadas.
type fonteAPIFalsa struct {
	mu        sync.Mutex
	chamadas  map[domain.Escopo]int
	feriados  map[domain.Escopo][]domain.FeriadoReferencia
	erros     map[domain.Escopo]error
	erroTeste error
}

func novaFonteAPIFalsa() *fonteAPIFalsa {
	return &fonteAPIFalsa{chamadas: map[domain.Escopo]int{}, feriados: map[domain.Escopo][]domain.FeriadoReferencia{},
		erros: map[domain.Escopo]error{}}
}

func (f *fonteAPIFalsa) Testar(_ context.Context, chave string) error {
	if chave != "chave-boa" {
		return feriadosapi.ErrChaveInvalida
	}
	return f.erroTeste
}

func (f *fonteAPIFalsa) Feriados(_ context.Context, chave string, e domain.Escopo, _ int) ([]domain.FeriadoReferencia, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chamadas[e]++
	if chave != "chave-boa" {
		return nil, feriadosapi.ErrChaveInvalida
	}
	return f.feriados[e], f.erros[e]
}

func (f *fonteAPIFalsa) vezes(e domain.Escopo) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.chamadas[e]
}

var escopoLondrina = domain.EscopoMunicipio(ibgeLondrina)

func aniversarioLondrina() domain.FeriadoReferencia {
	return domain.FeriadoReferencia{IDAPI: "lda-1", Data: time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC),
		Nome: "Aniversário de teste", Abrangencia: domain.AbrangenciaMunicipal, UF: "PR", IBGE: ibgeLondrina}
}

type cenarioCarga struct {
	planilhas  *PlanilhaService
	banco      *Banco
	relogioAPI *relogioAPI
	fonte      *fonteAPIFalsa
	cofre      *CofreChaveE2E
	carga      *CargaFeriados
	chave      *ChaveFeriadosService
	feriados   *FeriadoService
	planilha   int64
	eventos    []string
}

// Colaborador em Londrina (fora do build, só capitais) e a planilha de 16-10 a 15-11-2026.
func novoCenarioCarga(t *testing.T) *cenarioCarga {
	t.Helper()
	ctx := context.Background()
	planilhas, banco := novoServico(t)
	c := &cenarioCarga{planilhas: planilhas, banco: banco, relogioAPI: &relogioAPI{t: agoraTeste()}, fonte: novaFonteAPIFalsa(),
		cofre: &CofreChaveE2E{}}
	var mu sync.Mutex
	c.carga = NewCargaFeriados(banco, c.cofre, c.fonte, c.relogioAPI.agora, func(evento, dado string) {
		mu.Lock()
		c.eventos = append(c.eventos, evento+" "+dado)
		mu.Unlock()
	})
	c.chave = NewChaveFeriadosService(banco, c.carga, c.relogioAPI.agora, func(string) error { return nil })
	c.feriados = NewFeriadoService(banco, c.relogioAPI.agora)
	if _, err := NewLocalizacaoService(banco, agoraTeste, nil).SalvarLocalizacao(ctx, colaboradorEm(ibgeLondrina), nil); err != nil {
		t.Fatal(err)
	}
	p, err := planilhas.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c.planilha = p.ID
	c.fonte.feriados[escopoLondrina] = []domain.FeriadoReferencia{aniversarioLondrina()}
	return c
}

// Sem chave: nada é chamado, a aba e a busca avisam (RN35, RF24).
func TestCargaSemChave(t *testing.T) {
	c := novoCenarioCarga(t)
	ctx := context.Background()
	c.carga.EmSegundoPlano()
	c.carga.Esperar()
	if c.fonte.vezes(escopoLondrina) != 0 {
		t.Fatal("chamou a API sem chave")
	}
	st, _ := c.banco.global()
	r, err := c.carga.buscar(ctx, st, 2026, []domain.Escopo{escopoLondrina}, false)
	if err != nil || len(r.Avisos) != 1 ||
		r.Avisos[0] != "Feriados de 2026 (Londrina/PR) não carregados: informe a chave da feriadosapi na aba Feriados ou cadastre à mão" {
		t.Fatalf("aviso = %+v, %v", r, err)
	}
	if aba := mustAba(t, c.feriados, 2026); !slices.Contains(aba.Pendentes, "Londrina/PR") {
		t.Fatalf("pendentes = %v", aba.Pendentes)
	}
	if _, err := c.chave.BuscarNaAPI(ctx, 2026); err == nil || err.Error() != "Informe a chave da API acima" {
		t.Fatalf("buscar sem chave = %v", err)
	}
	if s, _ := c.chave.ChaveFeriados(ctx); s.ChaveSalva || s.Situacao.Estado != situacaoNaoConfigurado {
		t.Fatalf("situação = %+v", s)
	}
	// Ano passado nunca busca (RN42).
	if r, _ := c.carga.buscar(ctx, st, 2025, []domain.Escopo{escopoLondrina}, true); len(r.Avisos) != 0 {
		t.Fatalf("ano passado = %+v", r)
	}
}

// Salvar a chave busca em segundo plano, preenche e avisa a tela; carregado não chama de novo (RN35).
func TestCargaEmSegundoPlanoPreenche(t *testing.T) {
	c := novoCenarioCarga(t)
	ctx := context.Background()
	s, err := c.chave.SalvarChave(ctx, "  chave-boa  ")
	if err != nil || !s.ChaveSalva {
		t.Fatalf("salvar = %+v, %v", s, err)
	}
	if v, _ := c.cofre.Ler(); v != "chave-boa" {
		t.Fatalf("cofre = %q", v)
	}
	c.carga.Esperar()
	if n := c.fonte.vezes(escopoLondrina); n != 1 {
		t.Fatalf("chamadas = %d", n)
	}
	if l := linhaNoDia(t, c.planilhas, c.planilha, "2026-10-29"); l.Atividade != "Feriado" || l.Tarefa != "Aniversário de teste" {
		t.Fatalf("linha = %+v", l)
	}
	if len(c.eventos) != 1 || !strings.HasPrefix(c.eventos[0], EventoFeriados+" ") {
		t.Fatalf("eventos = %v", c.eventos)
	}
	var r ResultadoFeriados
	if err := json.Unmarshal([]byte(strings.TrimPrefix(c.eventos[0], EventoFeriados+" ")), &r); err != nil || r.Preenchidos != 1 {
		t.Fatalf("evento = %v, %v", r, err)
	}
	aba := mustAba(t, c.feriados, 2026)
	if slices.Contains(aba.Pendentes, "Londrina/PR") || !slices.ContainsFunc(aba.Locais, func(f FeriadoLocalTela) bool {
		return f.Motivo == "Aniversário de teste" && f.Origem == "referencia" && f.Local == "Londrina/PR"
	}) {
		t.Fatalf("aba = %+v / %v", aba.Locais, aba.Pendentes)
	}
	// Situação: conectado com a última busca; segunda carga não chama.
	if s, _ := c.chave.ChaveFeriados(ctx); s.Situacao.Estado != situacaoConectado || s.Situacao.UltimaBoa == "" {
		t.Fatalf("situação = %+v", s)
	}
	c.carga.EmSegundoPlano()
	c.carga.Esperar()
	if n := c.fonte.vezes(escopoLondrina); n != 1 {
		t.Fatalf("chamou de novo: %d", n)
	}
	// Novo cliente na mesma localização recebe as associações de referência (RN41).
	st, _ := c.banco.global()
	xyz, err := st.CriarCliente(ctx, "XYZ", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.feriados.AplicarFeriados(ctx); err != nil {
		t.Fatal(err)
	}
	if l, _ := st.FeriadosLocaisDoCliente(ctx, xyz); !slices.ContainsFunc(l, func(f domain.Feriado) bool { return f.IDAPI == "lda-1" }) {
		t.Fatalf("novo cliente sem a referência: %+v", l)
	}
	// Remover a chave volta a Não configurado.
	if s, err := c.chave.RemoverChave(ctx); err != nil || s.ChaveSalva || s.Situacao.Estado != situacaoNaoConfigurado {
		t.Fatalf("remover = %+v, %v", s, err)
	}
}

// Buscar na API força a busca, conta o que entrou e avisa fora do plano sem mudar a situação (RF24, RN37).
func TestBuscarNaAPI(t *testing.T) {
	c := novoCenarioCarga(t)
	ctx := context.Background()
	_ = c.cofre.Gravar("chave-boa")
	r, err := c.chave.BuscarNaAPI(ctx, 2026)
	if err != nil || r.Entraram != 1 || r.Preenchido.Preenchidos != 1 || len(r.Avisos) != 0 {
		t.Fatalf("busca = %+v, %v", r, err)
	}
	r, err = c.chave.BuscarNaAPI(ctx, 2026)
	if err != nil || r.Entraram != 0 || c.fonte.vezes(escopoLondrina) != 2 {
		t.Fatalf("segunda busca = %+v, %v, %d chamadas", r, err, c.fonte.vezes(escopoLondrina))
	}
	c.fonte.erros[escopoLondrina] = feriadosapi.ErrForaDoPlano
	r, err = c.chave.BuscarNaAPI(ctx, 2027)
	if err != nil || len(r.Avisos) != 1 || r.Avisos[0] != "Municipais de Londrina/PR exigem plano pago da API; cadastre à mão" {
		t.Fatalf("fora do plano = %+v, %v", r, err)
	}
	if s, _ := c.chave.ChaveFeriados(ctx); s.Situacao.Estado != situacaoConectado {
		t.Fatalf("fora do plano mudou a situação: %+v", s)
	}
	// Sem localização.
	_, banco := novoServico(t)
	cofre := &CofreChaveE2E{}
	_ = cofre.Gravar("chave-boa")
	sem := NewChaveFeriadosService(banco, NewCargaFeriados(banco, cofre, c.fonte, agoraTeste, nil), agoraTeste, nil)
	if _, err := sem.BuscarNaAPI(ctx, 2026); err == nil || err.Error() != "Informe a localização" {
		t.Fatalf("sem localização = %v", err)
	}
}

// 429 para tudo até o Retry-After; sem resposta tenta 1 vez por dia; chave inválida marca a situação (RN35, RN37).
func TestCargaLimiteFalhasEChave(t *testing.T) {
	c := novoCenarioCarga(t)
	ctx := context.Background()
	st, _ := c.banco.global()
	_ = c.cofre.Gravar("chave-boa")
	ate := c.relogioAPI.agora().Add(30 * time.Minute)
	c.fonte.erros[escopoLondrina] = feriadosapi.ErrLimite{Ate: ate}
	r, _ := c.carga.buscar(ctx, st, 2026, []domain.Escopo{escopoLondrina, domain.EscopoUF("SC")}, false)
	if len(r.Avisos) != 1 || !strings.HasPrefix(r.Avisos[0], "Limite da feriadosapi atingido, tente às ") ||
		c.fonte.vezes(domain.EscopoUF("SC")) != 0 {
		t.Fatalf("limite = %+v, SC %d", r, c.fonte.vezes(domain.EscopoUF("SC")))
	}
	if s, _ := c.chave.ChaveFeriados(ctx); s.Situacao.Estado != situacaoLimite || s.Situacao.Ate == "" {
		t.Fatalf("situação = %+v", s)
	}
	if r, _ := c.carga.buscar(ctx, st, 2026, []domain.Escopo{escopoLondrina}, true); c.fonte.vezes(escopoLondrina) != 1 ||
		len(r.Avisos) != 1 {
		t.Fatalf("chamou durante o limite: %+v", r)
	}
	c.relogioAPI.andar(31 * time.Minute)
	if s, _ := c.chave.ChaveFeriados(ctx); s.Situacao.Estado != situacaoNaoUsada {
		t.Fatalf("depois do limite = %+v", s)
	}
	// Sem resposta: uma tentativa por dia e escopo.
	c.fonte.erros[escopoLondrina] = feriadosapi.ErrSemResposta
	r, _ = c.carga.buscar(ctx, st, 2026, []domain.Escopo{escopoLondrina}, false)
	if len(r.Avisos) != 1 || r.Avisos[0] != "Feriados de 2026 (Londrina/PR) não carregados: API sem resposta" {
		t.Fatalf("sem resposta = %+v", r)
	}
	_, _ = c.carga.buscar(ctx, st, 2026, []domain.Escopo{escopoLondrina}, false)
	if n := c.fonte.vezes(escopoLondrina); n != 2 {
		t.Fatalf("tentou de novo no mesmo dia: %d", n)
	}
	c.relogioAPI.andar(24 * time.Hour)
	_, _ = c.carga.buscar(ctx, st, 2026, []domain.Escopo{escopoLondrina}, false)
	if n := c.fonte.vezes(escopoLondrina); n != 3 {
		t.Fatalf("não tentou no dia seguinte: %d", n)
	}
	// Chave inválida.
	_ = c.cofre.Gravar("chave-ruim")
	r, _ = c.carga.buscar(ctx, st, 2027, []domain.Escopo{escopoLondrina, domain.EscopoUF("SC")}, false)
	if len(r.Avisos) != 1 || r.Avisos[0] != "Chave da feriadosapi inválida: confira na aba Feriados" || c.fonte.vezes(domain.EscopoUF("SC")) != 0 {
		t.Fatalf("chave inválida = %+v", r)
	}
	if s, _ := c.chave.ChaveFeriados(ctx); s.Situacao.Estado != situacaoChaveInvalida {
		t.Fatalf("situação = %+v", s)
	}
}

func TestTestarChave(t *testing.T) {
	c := novoCenarioCarga(t)
	ctx := context.Background()
	if _, err := c.chave.TestarChave(ctx, " "); err == nil || err.Error() != "Informe a chave da API" {
		t.Fatalf("sem chave = %v", err)
	}
	if texto, err := c.chave.TestarChave(ctx, "chave-boa"); err != nil || texto != "Conectado" {
		t.Fatalf("boa = %q, %v", texto, err)
	}
	if v, _ := c.cofre.Ler(); v != "" {
		t.Fatal("Testar gravou a chave")
	}
	if _, err := c.chave.TestarChave(ctx, "chave-ruim"); err == nil || err.Error() != "Chave inválida" {
		t.Fatalf("ruim = %v", err)
	}
	_ = c.cofre.Gravar("chave-boa")
	c.fonte.erroTeste = errors.Join(feriadosapi.ErrSemResposta)
	if _, err := c.chave.TestarChave(ctx, ""); err == nil || err.Error() != "API sem resposta" {
		t.Fatalf("sem resposta = %v", err)
	}
	c.fonte.erroTeste = errorsComDetalhe()
	if _, err := c.chave.TestarChave(ctx, ""); err == nil || err.Error() != "API sem resposta (tempo limite)" {
		t.Fatalf("tempo limite = %v", err)
	}
	c.fonte.erroTeste = feriadosapi.ErrLimite{Ate: c.relogioAPI.agora().Add(time.Hour)}
	if _, err := c.chave.TestarChave(ctx, ""); err == nil || !strings.HasPrefix(err.Error(), "Limite atingido, tente às ") {
		t.Fatalf("limite = %v", err)
	}
	if s, _ := c.chave.ChaveFeriados(ctx); s.Situacao.Estado != situacaoLimite {
		t.Fatalf("situação = %+v", s)
	}
	if err := c.chave.AbrirPaginaChave(); err != nil {
		t.Fatal(err)
	}
}

func errorsComDetalhe() error {
	return errors.Join(errors.New("feriadosapi sem resposta (tempo limite)"))
}

// Trocar a cidade busca a nova na hora e a janela mostra o que entra (RF30, RN35).
func TestPreverLocalizacaoBuscaNaAPI(t *testing.T) {
	c := novoCenarioCarga(t)
	ctx := context.Background()
	loc := NewLocalizacaoService(c.banco, c.relogioAPI.agora, nil)
	loc.UsarCarga(c.carga)
	maringa := domain.EscopoMunicipio(4115200)
	c.fonte.feriados[maringa] = []domain.FeriadoReferencia{{IDAPI: "mga-1", Data: time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC),
		Nome: "Feriado de Maringá", Abrangencia: domain.AbrangenciaMunicipal, UF: "PR", IBGE: 4115200}}
	d, err := loc.PreverLocalizacao(ctx, colaboradorEm(4115200), 2026)
	if err != nil || len(d.Avisos) != 1 || !strings.Contains(d.Avisos[0], "informe a chave da feriadosapi") || len(d.Entram) != 0 {
		t.Fatalf("sem chave = %+v, %v", d, err)
	}
	_ = c.cofre.Gravar("chave-boa")
	d, err = loc.PreverLocalizacao(ctx, colaboradorEm(4115200), 2026)
	if err != nil || len(d.Avisos) != 0 || len(d.Entram) != 1 || d.Entram[0].Motivo != "Feriado de Maringá" || d.Preenchidos != 1 {
		t.Fatalf("com chave = %+v, %v", d, err)
	}
	r, err := loc.SalvarLocalizacao(ctx, colaboradorEm(4115200), nil)
	c.carga.Esperar()
	if err != nil || r.Preenchidos != 1 {
		t.Fatalf("salvar = %+v, %v", r, err)
	}
	if l := linhaNoDia(t, c.planilhas, c.planilha, "2026-11-03"); l.Tarefa != "Feriado de Maringá" {
		t.Fatalf("linha = %+v", l)
	}
}

func TestCofreChaveKeyringEE2E(t *testing.T) {
	ch := &chaveiroFalso{dados: map[string]string{}}
	c := &CofreChaveKeyring{cofre: ch}
	if v, err := c.Ler(); v != "" || err != nil {
		t.Fatalf("vazio = %q, %v", v, err)
	}
	if err := c.Gravar("segredo"); err != nil || ch.dados["Timesheet/feriadosapi"] != "segredo" {
		t.Fatalf("gravar = %v %v", err, ch.dados)
	}
	if v, _ := c.Ler(); v != "segredo" {
		t.Fatalf("ler = %q", v)
	}
	if err := c.Apagar(); err != nil || c.Apagar() != nil {
		t.Fatal("apagar")
	}
	if NewCofreChaveKeyring() == nil || NewCofreSMTPKeyring().contaNoCofre() != ContaCofreSMTP {
		t.Fatal("produção")
	}
	// Senha do SMTP em conta própria, sem tocar na chave da feriadosapi (RNF15).
	smtp := &CofreChaveKeyring{cofre: ch, conta: ContaCofreSMTP}
	_ = c.Gravar("chave")
	if err := smtp.Gravar("senha"); err != nil || ch.dados["Timesheet/smtp"] != "senha" || ch.dados["Timesheet/feriadosapi"] != "chave" {
		t.Fatalf("smtp = %v %v", err, ch.dados)
	}
	// Dublê do e2e: só a chave dele; Curitiba com o municipal no próximo dia útil.
	f := FonteFeriadosE2E{Agora: func() time.Time { return time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC) }} // sexta
	ctx := context.Background()
	if f.Testar(ctx, "x") == nil || f.Testar(ctx, ChaveFeriadosE2E) != nil {
		t.Fatal("Testar do dublê")
	}
	lista, err := f.Feriados(ctx, ChaveFeriadosE2E, domain.EscopoMunicipio(ibgeCuritiba), 2026)
	if err != nil || len(lista) != 1 || lista[0].Data.Format("2006-01-02") != "2026-12-21" {
		t.Fatalf("dublê = %+v, %v", lista, err)
	}
	if l, _ := f.Feriados(ctx, ChaveFeriadosE2E, domain.EscopoMunicipio(ibgeCuritiba), 2027); len(l) != 0 {
		t.Fatal("outro ano")
	}
	if _, err := f.Feriados(ctx, ChaveFeriadosE2E, escopoLondrina, 2026); !errors.Is(err, feriadosapi.ErrForaDoPlano) {
		t.Fatalf("interior = %v", err)
	}
	if l, err := f.Feriados(ctx, ChaveFeriadosE2E, domain.EscopoUF("PR"), 2026); err != nil || len(l) != 0 {
		t.Fatal("UF")
	}
	if _, err := f.Feriados(ctx, "x", domain.EscopoUF("PR"), 2026); err == nil {
		t.Fatal("chave errada")
	}
}
