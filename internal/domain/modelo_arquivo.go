package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxModeloArquivo é o tamanho máximo do modelo do nome do arquivo (RN30).
const MaxModeloArquivo = 150

// ErrModeloArquivo indica modelo do nome do arquivo que não dá para usar (RN30).
var ErrModeloArquivo = errors.New("modelo do nome do arquivo inválido")

// proibidosNoArquivo são os caracteres que o Windows recusa em nome de arquivo.
const proibidosNoArquivo = `<>:"/\|?*`

// CamposDoModelo lista os campos do modelo na ordem em que a tela os mostra.
var CamposDoModelo = []string{"cliente", "titulo", "projeto", "colaborador", "perfil", "computador", "inicio", "fim"}

// modificadoresDeTexto transformam o valor de um campo de texto (RN30).
var modificadoresDeTexto = map[string]func(string) string{
	"":           func(v string) string { return v },
	"slug":       slug,
	"maiusculas": strings.ToUpper,
	"minusculas": strings.ToLower,
	"_":          func(v string) string { return strings.Join(strings.Fields(v), "_") },
}

// DadosDoNome são os valores que o modelo pode usar (RN30).
type DadosDoNome struct {
	Planilha   Planilha
	Cliente    string
	Computador string
}

// parteDoModelo é um pedaço do modelo: texto fixo ou campo entre chaves.
type parteDoModelo struct {
	texto   string // texto fixo, ou nome do campo
	campo   bool
	formato string // depois de ":" no campo
}

// PrepararModeloArquivo valida o modelo antes de gravar: vazio = nome da RN08;
// campo desconhecido, formato inválido, chave sem fechar ou caractere proibido
// no texto fixo são recusados com o motivo.
func PrepararModeloArquivo(modelo string) (string, error) {
	modelo = strings.TrimSpace(modelo)
	if modelo == "" {
		return "", nil
	}
	if n := utf8.RuneCountInString(modelo); n > MaxModeloArquivo {
		return "", fmt.Errorf("%w: modelo do nome do arquivo com %d caracteres (máximo %d)", ErrTextoLongo, n, MaxModeloArquivo)
	}
	if _, err := analisarModelo(modelo); err != nil {
		return "", err
	}
	return modelo, nil
}

// NomeDoModelo monta o nome do xlsx pelo modelo do cliente (RN30). Valores com
// caracteres proibidos no Windows recebem hífen no lugar; ".xlsx" é
// acrescentado se faltar.
func NomeDoModelo(modelo string, d DadosDoNome) (string, error) {
	partes, err := analisarModelo(strings.TrimSpace(modelo))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, p := range partes {
		if !p.campo {
			b.WriteString(p.texto)
			continue
		}
		b.WriteString(valorDoCampo(p, d))
	}
	nome := strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	base := strings.TrimSuffix(strings.ToLower(nome), ".xlsx")
	if strings.Trim(base, " .-_") == "" {
		return "", fmt.Errorf("%w: o nome ficou vazio para esta planilha", ErrModeloArquivo)
	}
	if !strings.HasSuffix(strings.ToLower(nome), ".xlsx") {
		nome += ".xlsx"
	}
	return nome, nil
}

func valorDoCampo(p parteDoModelo, d DadosDoNome) string {
	switch p.texto {
	case "inicio":
		return formatarData(d.Planilha.Inicio, p.formato)
	case "fim":
		return formatarData(d.Planilha.Fim, p.formato)
	}
	valores := map[string]string{
		"cliente":     d.Cliente,
		"titulo":      d.Planilha.Cabecalho.Titulo,
		"projeto":     d.Planilha.Cabecalho.Projeto,
		"colaborador": d.Planilha.Cabecalho.Colaborador,
		"perfil":      d.Planilha.Cabecalho.Perfil,
		"computador":  d.Computador,
	}
	v := modificadoresDeTexto[p.formato](strings.TrimSpace(valores[p.texto]))
	return strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(proibidosNoArquivo, r) {
			return '-'
		}
		return r
	}, v)
}

// analisarModelo separa texto fixo e campos, conferindo cada um.
func analisarModelo(modelo string) ([]parteDoModelo, error) {
	var partes []parteDoModelo
	resto := modelo
	for resto != "" {
		abre := strings.IndexAny(resto, "{}")
		if abre < 0 {
			abre = len(resto)
		}
		if abre > 0 {
			fixo := resto[:abre]
			if err := conferirTextoFixo(fixo); err != nil {
				return nil, err
			}
			partes = append(partes, parteDoModelo{texto: fixo})
			resto = resto[abre:]
			continue
		}
		if resto[0] == '}' {
			return nil, fmt.Errorf("%w: \"}\" sem \"{\"", ErrModeloArquivo)
		}
		fecha := strings.IndexAny(resto[1:], "{}")
		if fecha < 0 || resto[1+fecha] == '{' {
			return nil, fmt.Errorf("%w: \"{\" sem \"}\"", ErrModeloArquivo)
		}
		campo, err := lerCampo(resto[1 : 1+fecha])
		if err != nil {
			return nil, err
		}
		partes = append(partes, campo)
		resto = resto[2+fecha:]
	}
	return partes, nil
}

func conferirTextoFixo(texto string) error {
	for _, r := range texto {
		if r < ' ' || strings.ContainsRune(proibidosNoArquivo, r) {
			return fmt.Errorf("%w: o caractere %q não vale em nome de arquivo", ErrModeloArquivo, r)
		}
	}
	return nil
}

func lerCampo(conteudo string) (parteDoModelo, error) {
	nome, formato, _ := strings.Cut(conteudo, ":")
	nome = strings.ToLower(strings.TrimSpace(nome))
	p := parteDoModelo{texto: nome, campo: true, formato: formato}
	switch nome {
	case "inicio", "fim":
		if err := conferirFormatoData(formato); err != nil {
			return parteDoModelo{}, fmt.Errorf("%w: {%s}: %v", ErrModeloArquivo, conteudo, err)
		}
		return p, nil
	case "cliente", "titulo", "projeto", "colaborador", "perfil", "computador":
		p.formato = strings.ToLower(strings.TrimSpace(formato))
		if _, ok := modificadoresDeTexto[p.formato]; !ok {
			return parteDoModelo{}, fmt.Errorf("%w: {%s}: use slug, maiusculas, minusculas ou _", ErrModeloArquivo, conteudo)
		}
		return p, nil
	}
	return parteDoModelo{}, fmt.Errorf("%w: campo desconhecido {%s} (use %s)", ErrModeloArquivo, conteudo,
		"{"+strings.Join(CamposDoModelo, "}, {")+"}")
}

// pedacosDeData são as partes do formato de data, das mais longas às mais curtas.
var pedacosDeData = []string{"aaaa", "aa", "mm", "dd"}

func conferirFormatoData(formato string) error {
	_, err := aplicarFormatoData(time.Time{}, formato)
	return err
}

// formatarData aplica o formato (aaaa, aa, mm, dd; padrão aaaa-mm-dd); quem
// chama já conferiu o formato.
func formatarData(t time.Time, formato string) string {
	texto, _ := aplicarFormatoData(t, formato)
	return texto
}

func aplicarFormatoData(t time.Time, formato string) (string, error) {
	return aplicarFormatoDataCom(t, formato, proibidosNoArquivo)
}

// aplicarFormatoDataCom aplica o formato recusando, nos separadores, os
// caracteres de proibidos: os do nome de arquivo (RN30) ou nenhum (e-mail, RN45).
func aplicarFormatoDataCom(t time.Time, formato, proibidos string) (string, error) {
	if formato == "" {
		formato = "aaaa-mm-dd"
	}
	valores := map[string]string{
		"aaaa": t.Format("2006"), "aa": t.Format("06"), "mm": t.Format("01"), "dd": t.Format("02"),
	}
	var b strings.Builder
	resto := formato
	for resto != "" {
		achou := false
		for _, p := range pedacosDeData {
			if len(resto) >= len(p) && strings.EqualFold(resto[:len(p)], p) {
				b.WriteString(valores[p])
				resto = resto[len(p):]
				achou = true
				break
			}
		}
		if achou {
			continue
		}
		r, n := utf8.DecodeRuneInString(resto)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return "", errors.New("formato de data aceita aaaa, aa, mm, dd e separadores")
		}
		if r < ' ' || strings.ContainsRune(proibidos, r) {
			return "", fmt.Errorf("o caractere %q não vale em nome de arquivo", r)
		}
		b.WriteRune(r)
		resto = resto[n:]
	}
	return b.String(), nil
}
