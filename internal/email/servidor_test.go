package email

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// smtpFalso é um servidor SMTP mínimo, local e só para os testes: STARTTLS ou
// TLS implícito, AUTH PLAIN/LOGIN com um usuário e senha, e guarda as mensagens.
type smtpFalso struct {
	ln        net.Listener
	cfg       *tls.Config
	implicito bool
	semTLS    bool // não anuncia STARTTLS
	recusar   bool // recusa todo destinatário (550)
	usuario   string
	senha     string
	mu        sync.Mutex
	mensagens []string
	para      []string
}

func certificado(t *testing.T) (*tls.Config, *x509.CertPool) {
	t.Helper()
	chave, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	modelo := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, IsCA: true, BasicConstraintsValid: true,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, modelo, modelo, &chave.PublicKey, chave)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: chave}}}, pool
}

// novoSMTP sobe o servidor e devolve o Servidor do app apontado para ele.
func novoSMTP(t *testing.T, implicito bool) (*smtpFalso, Servidor) {
	t.Helper()
	cfg, pool := certificado(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &smtpFalso{ln: ln, cfg: cfg, implicito: implicito, usuario: "fulano@exemplo.test", senha: "senha-certa"}
	go f.servir()
	t.Cleanup(func() { ln.Close() })
	seg := STARTTLS
	if implicito {
		seg = TLS
	}
	return f, Servidor{Host: "127.0.0.1", Porta: ln.Addr().(*net.TCPAddr).Port, Seguranca: seg,
		Usuario: f.usuario, Senha: f.senha, tlsConfig: &tls.Config{RootCAs: pool, ServerName: "localhost"}}
}

func (f *smtpFalso) servir() {
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.atender(c)
	}
}

func (f *smtpFalso) atender(c net.Conn) {
	defer c.Close()
	cifrado := false
	if f.implicito {
		c = tls.Server(c, f.cfg)
		cifrado = true
	}
	r, w := bufio.NewReader(c), bufio.NewWriter(c)
	diz := func(s string) { w.WriteString(s + "\r\n"); w.Flush() }
	diz("220 smtp falso")
	var dados strings.Builder
	lendoDados := false
	for {
		linha, err := r.ReadString('\n')
		if err != nil {
			return
		}
		linha = strings.TrimRight(linha, "\r\n")
		if lendoDados {
			if linha == "." {
				lendoDados = false
				f.mu.Lock()
				f.mensagens = append(f.mensagens, dados.String())
				f.mu.Unlock()
				diz("250 ok")
				continue
			}
			dados.WriteString(linha + "\n")
			continue
		}
		cmd := strings.ToUpper(linha)
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			if !cifrado && !f.semTLS {
				diz("250-smtp falso")
				diz("250 STARTTLS")
			} else if cifrado {
				diz("250-smtp falso")
				diz("250 AUTH PLAIN LOGIN")
			} else {
				diz("250 smtp falso")
			}
		case cmd == "STARTTLS":
			diz("220 pronto")
			tc := tls.Server(c, f.cfg)
			if tc.Handshake() != nil {
				return
			}
			c, cifrado = tc, true
			r, w = bufio.NewReader(c), bufio.NewWriter(c)
		case strings.HasPrefix(cmd, "AUTH PLAIN"):
			partes := strings.Fields(linha)
			cred := ""
			if len(partes) == 3 {
				cred = partes[2]
			} else {
				diz("334 ")
				cred, _ = r.ReadString('\n')
				cred = strings.TrimSpace(cred)
			}
			b, _ := base64.StdEncoding.DecodeString(cred)
			if string(b) == "\x00"+f.usuario+"\x00"+f.senha {
				diz("235 autenticado")
			} else {
				diz("535 5.7.8 credenciais inválidas")
			}
		case strings.HasPrefix(cmd, "MAIL FROM"):
			diz("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO") && f.recusar:
			diz("550 5.1.1 caixa inexistente")
		case strings.HasPrefix(cmd, "RCPT TO"):
			f.mu.Lock()
			f.para = append(f.para, linha[len("RCPT TO:"):])
			f.mu.Unlock()
			diz("250 ok")
		case cmd == "DATA":
			dados.Reset()
			lendoDados = true
			diz("354 envie")
		case cmd == "RSET", cmd == "NOOP":
			diz("250 ok")
		case cmd == "QUIT":
			diz("221 tchau")
			return
		default:
			diz("502 não implementado")
		}
	}
}
