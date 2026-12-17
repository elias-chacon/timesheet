package app

import (
	"bytes"
	"context"
	"errors"
	"mime"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/email"
)

// depoisDoPeriodo é um "agora" com o período 16/10–15/11/2026 encerrado.
func depoisDoPeriodo() time.Time { return time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC) }

type envioFalso struct {
	cofre     *CofreChaveE2E
	enviados  []email.Mensagem
	servidor  email.Servidor
	erro      error
	abertos   []string
	conteudos [][]byte
}

func (f *envioFalso) enviar(_ context.Context, s email.Servidor, m email.Mensagem) error {
	f.servidor = s
	if f.erro != nil {
		return f.erro
	}
	f.enviados = append(f.enviados, m)
	return nil
}

func (f *envioFalso) abrir(caminho string) error {
	b, err := os.ReadFile(caminho)
	if err != nil {
		return err
	}
	f.abertos, f.conteudos = append(f.abertos, caminho), append(f.conteudos, b)
	return nil
}

// exportacaoComEnvio prepara colaborador com e-mail, a Ana principal do
// cliente, o modelo Padrão com {cliente}, {nome-destinatario} e uma imagem.
func exportacaoComEnvio(t *testing.T) (*ExportacaoService, *envioFalso, *escolhaFalsa, int64, int64) {
	t.Helper()
	s, _, escolha, _, id := novaExportacao(t)
	ctx := context.Background()
	f := &envioFalso{cofre: &CofreChaveE2E{}}
	ComEnvio(s, EnvioDoEmail{Cofre: f.cofre, Enviar: f.enviar, Abrir: f.abrir})
	s.agora = depoisDoPeriodo
	escolha.resposta = filepath.Join(t.TempDir(), "ts.xlsx")
	nomearColaboradorEmail(t, s.banco, "fulano@exemplo.test")
	g, err := s.banco.global()
	if err != nil {
		t.Fatal(err)
	}
	ana, err := g.SalvarDestinatario(ctx, domain.Destinatario{Nome: "Ana", Email: "ana@exemplo.test",
		Clientes: []domain.VinculoDestinatario{{ClienteID: s.banco.clienteSelecionado(), Principal: true}}})
	if err != nil {
		t.Fatal(err)
	}
	modelos := NewModeloEmailService(s.banco)
	lista, err := modelos.Modelos(ctx)
	if err != nil || len(lista) != 1 {
		t.Fatalf("modelo Padrão: %v %v", lista, err)
	}
	m := lista[0]
	m.Assunto = "TS {inicio:mm/aaaa} {cliente}"
	m.Corpo = `<p class="ql-align-center">Olá, {nome-destinatario}</p><p>Segue {nome-arquivo}</p><p><img src="` + pngReal() + `"></p>`
	if _, err := modelos.SalvarModelo(ctx, m); err != nil {
		t.Fatal(err)
	}
	return s, f, escolha, id, ana
}

func TestOpcaoEnvio(t *testing.T) {
	s, f, _, id, _ := exportacaoComEnvio(t)
	ctx := context.Background()
	motivo := func() OpcaoEnvio {
		t.Helper()
		o, err := s.OpcaoExportacao(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return o.Envio
	}
	o := motivo()
	if !o.Encerrado || o.Modo != domain.EnvioCliente || o.Motivo != "" || len(o.Destinatarios) != 1 ||
		o.Destinatarios[0] != (DestinatarioEnvio{ID: o.Destinatarios[0].ID, Nome: "Ana", Email: "ana@exemplo.test", Principal: true}) {
		t.Fatalf("opção = %+v", o)
	}

	// Período em aberto: a seção nem aparece (RN48).
	s.agora = agoraTeste
	if o := motivo(); o.Encerrado || o.Motivo != "" || len(o.Destinatarios) != 0 {
		t.Fatalf("período aberto = %+v", o)
	}
	s.agora = depoisDoPeriodo

	st, _ := s.banco.store()
	if err := st.SalvarEnvio(ctx, domain.ConfigEnvio{Modo: domain.EnvioSMTP, Porta: 587, Seguranca: email.STARTTLS}); err != nil {
		t.Fatal(err)
	}
	if o := motivo(); o.Modo != domain.EnvioSMTP || o.Motivo != motivoSemSMTP {
		t.Errorf("SMTP sem servidor = %+v", o)
	}
	if err := st.SalvarEnvio(ctx, domain.ConfigEnvio{Modo: domain.EnvioSMTP, Servidor: "smtp.exemplo.test", Porta: 587,
		Seguranca: email.STARTTLS}); err != nil {
		t.Fatal(err)
	}
	if o := motivo(); o.Motivo != motivoSemSenha {
		t.Errorf("SMTP sem senha = %+v", o)
	}
	_ = f.cofre.Gravar(SenhaSMTPE2E)
	if o := motivo(); o.Motivo != "" {
		t.Errorf("SMTP pronto = %+v", o)
	}

	modelos, _ := NewModeloEmailService(s.banco).Modelos(ctx)
	if err := NewModeloEmailService(s.banco).ExcluirModelo(ctx, modelos[0].ID); err != nil {
		t.Fatal(err)
	}
	if o := motivo(); o.Motivo != motivoSemModelo {
		t.Errorf("sem modelo = %+v", o)
	}
	g, _ := s.banco.global()
	lista, _ := g.Destinatarios(ctx)
	if err := g.ExcluirDestinatario(ctx, lista[0].ID); err != nil {
		t.Fatal(err)
	}
	if o := motivo(); o.Motivo != motivoSemDestinatario {
		t.Errorf("sem destinatário = %+v", o)
	}
	nomearColaboradorEmail(t, s.banco, "")
	if o := motivo(); o.Motivo != motivoSemEmail {
		t.Errorf("sem e-mail = %+v", o)
	}
	s.envio = nil
	if o := motivo(); o.Motivo != motivoSemEnvio {
		t.Errorf("sem envio ligado = %+v", o)
	}
}

func TestExportarEAbrirNoClienteDeEmail(t *testing.T) {
	s, f, _, id, ana := exportacaoComEnvio(t)
	ctx := context.Background()
	r, err := s.ExportarPlanilha(ctx, id, false, ana)
	if err != nil {
		t.Fatal(err)
	}
	if r.Arquivo != "ts.xlsx" || r.Envio != (ResultadoEnvio{Para: "ana@exemplo.test", Aberto: true}) {
		t.Fatalf("resultado = %+v", r)
	}
	if len(f.abertos) != 1 || filepath.Base(f.abertos[0]) != "ts.eml" || len(f.enviados) != 0 {
		t.Fatalf("abertos = %v, enviados = %d", f.abertos, len(f.enviados))
	}
	msg, err := mail.ReadMessage(bytes.NewReader(f.conteudos[0]))
	if err != nil {
		t.Fatal(err)
	}
	assunto, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if msg.Header.Get("X-Unsent") != "1" || assunto != "TS 10/2026 Cliente 1" ||
		!strings.Contains(msg.Header.Get("From"), "fulano@exemplo.test") || !strings.Contains(msg.Header.Get("To"), "ana@exemplo.test") {
		t.Fatalf("cabeçalho = %v (assunto %q)", msg.Header, assunto)
	}
	eml := string(f.conteudos[0])
	for _, quer := range []string{`filename="ts.xlsx"`, "Content-Id: <img1>", "ql-align-center{text-align:center}"} {
		if !strings.Contains(eml, quer) {
			t.Errorf(".eml sem %q", quer)
		}
	}
	// Abrir não marca: o app não sabe se o e-mail saiu (RN50).
	st, _ := s.banco.store()
	if p, _ := st.Planilha(ctx, id); !p.EnviadaEm.IsZero() {
		t.Fatal("abrir não deve marcar como enviada")
	}
	if err := s.MarcarEnviada(ctx, id, " "); err == nil {
		t.Error("marcar sem para")
	}
	if err := s.MarcarEnviada(ctx, id, "ana@exemplo.test"); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.Planilha(ctx, id); !p.EnviadaEm.Equal(depoisDoPeriodo()) || p.EnviadaPara != "ana@exemplo.test" {
		t.Fatalf("marcada = %+v", p)
	}
	s.agora = agoraTeste
	if err := s.MarcarEnviada(ctx, id, "ana@exemplo.test"); err == nil {
		t.Error("período aberto não pode ser marcado (RN48)")
	}
	if err := s.MarcarEnviada(ctx, 9999, "ana@exemplo.test"); err == nil {
		t.Error("planilha inexistente")
	}

	// Fechar o app apaga os .eml (RNF16).
	pasta := filepath.Dir(f.abertos[0])
	if err := s.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pasta); !os.IsNotExist(err) {
		t.Errorf("pasta temporária ficou: %v", err)
	}
	if err := s.ServiceShutdown(); err != nil {
		t.Error(err)
	}
}

func TestExportarEEnviarPorSMTP(t *testing.T) {
	s, f, escolha, id, ana := exportacaoComEnvio(t)
	ctx := context.Background()
	st, _ := s.banco.store()
	if err := st.SalvarEnvio(ctx, domain.ConfigEnvio{Modo: domain.EnvioSMTP, Servidor: "smtp.exemplo.test", Porta: 465,
		Seguranca: email.TLS}); err != nil {
		t.Fatal(err)
	}
	_ = f.cofre.Gravar("segredo")

	f.erro = email.ErrSemResposta
	r, err := s.ExportarPlanilha(ctx, id, false, ana)
	if err != nil {
		t.Fatal(err)
	}
	if r.Envio.Enviado || !strings.Contains(r.Envio.Erro, "sem resposta") {
		t.Fatalf("falha = %+v", r.Envio)
	}
	if _, err := os.Stat(escolha.resposta); err != nil {
		t.Fatal("o xlsx continua exportado (RF37)")
	}
	if p, _ := st.Planilha(ctx, id); !p.EnviadaEm.IsZero() {
		t.Fatal("falha não marca")
	}

	f.erro = nil
	r, err = s.ExportarPlanilha(ctx, id, false, ana)
	if err != nil || r.Envio != (ResultadoEnvio{Para: "ana@exemplo.test", Enviado: true}) {
		t.Fatalf("envio = %+v, %v", r.Envio, err)
	}
	if f.servidor != (email.Servidor{Host: "smtp.exemplo.test", Porta: 465, Seguranca: email.TLS,
		Usuario: "fulano@exemplo.test", Senha: "segredo"}) {
		t.Errorf("servidor = %+v", f.servidor)
	}
	m := f.enviados[0]
	if m.Assunto != "TS 10/2026 Cliente 1" || m.Anexo.Nome != "ts.xlsx" || len(m.Anexo.Conteudo) == 0 ||
		len(m.Imagens) != 1 || !strings.Contains(m.HTML, "Olá, Ana") || !strings.Contains(m.HTML, "Segue ts.xlsx") ||
		m.De != (email.Pessoa{Nome: "Fulano", Email: "fulano@exemplo.test"}) {
		t.Fatalf("mensagem = %+v", m)
	}
	if p, _ := st.Planilha(ctx, id); !p.EnviadaEm.Equal(depoisDoPeriodo()) || p.EnviadaPara != "ana@exemplo.test" {
		t.Fatalf("SMTP marca enviada (RN49): %+v", p)
	}
	if len(f.abertos) != 0 {
		t.Error("SMTP não abre .eml")
	}

	// Cancelar o diálogo não envia.
	escolha.resposta = ""
	if r, err := s.ExportarPlanilha(ctx, id, false, ana); err != nil || !r.Cancelado || len(f.enviados) != 1 {
		t.Fatalf("cancelado = %+v, %v", r, err)
	}
}

func TestEnvioRecusado(t *testing.T) {
	s, f, _, id, ana := exportacaoComEnvio(t)
	ctx := context.Background()
	g, _ := s.banco.global()
	outro, err := g.CriarCliente(ctx, "XYZ", 0)
	if err != nil {
		t.Fatal(err)
	}
	bia, err := g.SalvarDestinatario(ctx, domain.Destinatario{Nome: "Bia", Email: "bia@exemplo.test",
		Clientes: []domain.VinculoDestinatario{{ClienteID: outro}}})
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := s.ExportarPlanilha(ctx, id, false, bia); r.Envio.Erro != "destinatário não é deste cliente" {
		t.Errorf("de outro cliente = %+v", r.Envio)
	}
	s.agora = agoraTeste
	if r, _ := s.ExportarPlanilha(ctx, id, false, ana); !strings.Contains(r.Envio.Erro, "só período encerrado") {
		t.Errorf("período aberto = %+v", r.Envio)
	}
	s.agora = depoisDoPeriodo
	nomearColaboradorEmail(t, s.banco, "")
	if r, _ := s.ExportarPlanilha(ctx, id, false, ana); r.Envio.Erro != motivoSemEmail || r.Envio.Para != "ana@exemplo.test" {
		t.Errorf("sem e-mail = %+v", r.Envio)
	}
	nomearColaboradorEmail(t, s.banco, "fulano@exemplo.test")
	s.envio.Abrir = func(string) error { return errors.New("sem programa para .eml") }
	if r, _ := s.ExportarPlanilha(ctx, id, false, ana); r.Envio.Erro != "não foi possível abrir o e-mail: sem programa para .eml" {
		t.Errorf("abrir falhou = %+v", r.Envio)
	}
	if len(f.enviados) != 0 {
		t.Error("nada deveria ser enviado")
	}
}

func TestMensagemSMTP(t *testing.T) {
	for err, quer := range map[error]string{
		email.ErrAutenticacao:                  "Usuário ou senha inválidos",
		email.ErrCifra:                         "conexão cifrada",
		email.ErrSemResposta:                   "sem resposta",
		errors.New("falha no SMTP: 550 caixa"): "550 caixa",
	} {
		if got := mensagemSMTP(err); !strings.Contains(got, quer) || strings.HasPrefix(got, "falha no SMTP") {
			t.Errorf("%v → %q", err, got)
		}
	}
}

func TestDublesDoEnvioE2E(t *testing.T) {
	pasta := t.TempDir()
	getenv := func(k string) string {
		if k == VariavelDirExportacaoE2E {
			return pasta
		}
		return ""
	}
	m := email.Mensagem{De: email.Pessoa{Email: "a@exemplo.test"}, Para: email.Pessoa{Email: "b@exemplo.test"}, Assunto: "x"}
	enviar := EnviarSMTPE2E(getenv)
	if err := enviar(context.Background(), email.Servidor{Senha: "errada"}, m); !errors.Is(err, email.ErrAutenticacao) {
		t.Errorf("senha errada = %v", err)
	}
	if err := enviar(context.Background(), email.Servidor{Senha: SenhaSMTPE2E}, m); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(pasta, "smtp-enviado.eml")); err != nil || !strings.Contains(string(b), "b@exemplo.test") ||
		strings.Contains(string(b), "X-Unsent") {
		t.Errorf("smtp-enviado.eml = %v", err)
	}
	if err := enviar(context.Background(), email.Servidor{Senha: SenhaSMTPE2E}, email.Mensagem{}); !errors.Is(err, email.ErrMensagem) {
		t.Errorf("mensagem ruim = %v", err)
	}
	origem := filepath.Join(pasta, "x.eml")
	_ = os.WriteFile(origem, []byte("eml"), 0o600)
	abrir := AbrirNoProgramaE2E(getenv)
	if err := abrir(origem); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(pasta, "aberto.eml")); string(b) != "eml" {
		t.Errorf("aberto.eml = %q", b)
	}
	if err := abrir(filepath.Join(pasta, "falta.eml")); err == nil {
		t.Error("arquivo inexistente")
	}
}

func TestPreviaEmailComClienteEDestinatario(t *testing.T) {
	s, _, _, _, _ := exportacaoComEnvio(t)
	p, err := s.PreviaEmail(context.Background(), "{cliente}", "<p>Olá, {nome-destinatario}</p>")
	if err != nil || p.Assunto != "Cliente 1" || p.Corpo != "<p>Olá, Ana</p>" {
		t.Fatalf("prévia = %+v, %v", p, err)
	}
}

func TestResumoComEnvio(t *testing.T) {
	p := domain.Planilha{ID: 1, Titulo: "16-11-2026 a 15-12-2026",
		Inicio: time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), Fim: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}
	if r := resumo(p); r.EnviadaPara != "" || r.EnviadaEm != "" {
		t.Fatalf("nunca enviada = %+v", r)
	}
	em := time.Date(2026, 12, 16, 9, 10, 0, 0, time.Local)
	p.EnviadaEm, p.EnviadaPara = em.UTC(), "ana@exemplo.test"
	if r := resumo(p); r.EnviadaPara != "ana@exemplo.test" || r.EnviadaEm != "16/12/2026 09:10" {
		t.Fatalf("enviada = %+v", r)
	}
}
