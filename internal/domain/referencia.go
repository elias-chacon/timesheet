package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Escopo de carga de feriados de referência (RN35): "uf:PR" ou "ibge:4106902".
type Escopo string

// EscopoUF é o escopo dos estaduais de uma UF.
func EscopoUF(uf string) Escopo { return Escopo("uf:" + uf) }

// EscopoMunicipio é o escopo dos municipais de um município.
func EscopoMunicipio(ibge int) Escopo { return Escopo("ibge:" + strconv.Itoa(ibge)) }

// EscoposDe são os escopos de uma localização (estaduais e municipais); vazio sem localização.
func EscoposDe(m Municipio) []Escopo {
	if m.IBGE == 0 {
		return nil
	}
	return []Escopo{EscopoUF(m.UF), EscopoMunicipio(m.IBGE)}
}

// UF devolve a UF do escopo estadual ("" se for municipal).
func (e Escopo) UF() string {
	uf, ok := strings.CutPrefix(string(e), "uf:")
	if !ok {
		return ""
	}
	return uf
}

// IBGE devolve o código do escopo municipal (0 se for estadual).
func (e Escopo) IBGE() int {
	n, ok := strings.CutPrefix(string(e), "ibge:")
	if !ok {
		return 0
	}
	ibge, _ := strconv.Atoi(n)
	return ibge
}

// Valido diz se o escopo é "uf:XX" (duas letras) ou "ibge:N" (7 dígitos).
func (e Escopo) Valido() bool {
	if uf := e.UF(); uf != "" {
		return len(uf) == 2 && strings.ToUpper(uf) == uf
	}
	return e.IBGE() >= 1000000 && e.IBGE() <= 9999999
}

// FeriadoReferencia é um estadual ou municipal vindo da API (RN34, RN35):
// fica em feriado_referencia e vira Feriado (origem referência) quando uma
// localização em uso precisa dele (RN38). Nacionais nunca vêm da API (RN39).
type FeriadoReferencia struct {
	IDAPI       string
	Data        time.Time
	Nome        string
	Abrangencia AbrangenciaFeriado // estadual ou municipal
	Facultativo bool
	UF          string
	IBGE        int // só municipal
}

// Escopo diz a que carga o feriado pertence.
func (r FeriadoReferencia) Escopo() Escopo {
	if r.Abrangencia == AbrangenciaMunicipal {
		return EscopoMunicipio(r.IBGE)
	}
	return EscopoUF(r.UF)
}

// Feriado é a cópia que o usuário vê (RN38): motivo cortado em 100 caracteres.
func (r FeriadoReferencia) Feriado() Feriado {
	motivo := strings.TrimSpace(r.Nome)
	if utf8.RuneCountInString(motivo) > MaxMotivoFeriado {
		motivo = string([]rune(motivo)[:MaxMotivoFeriado])
	}
	f := Feriado{Data: r.Data, Motivo: motivo, Abrangencia: r.Abrangencia, Origem: OrigemReferencia,
		Facultativo: r.Facultativo, UF: r.UF, IDAPI: r.IDAPI}
	if r.Abrangencia == AbrangenciaMunicipal {
		f.IBGE = r.IBGE
	}
	return f
}

// ItemAPI é um feriado como a feriadosapi devolve (tipo NACIONAL, ESTADUAL,
// MUNICIPAL ou FACULTATIVO; data DD/MM/AAAA ou AAAA-MM-DD).
type ItemAPI struct {
	ID         string
	Data       string
	Nome       string
	Tipo       string
	UF         string
	CodigoIBGE int
}

// ReferenciaDe converte o item da API; ok=false para os que o app não guarda:
// nacionais e facultativos nacionais (sem UF nem município), calculados no app (RN39).
func ReferenciaDe(it ItemAPI) (FeriadoReferencia, bool, error) {
	tipo := strings.ToUpper(strings.TrimSpace(it.Tipo))
	if tipo == "NACIONAL" || (it.UF == "" && it.CodigoIBGE == 0) {
		return FeriadoReferencia{}, false, nil
	}
	data, err := lerDataAPI(it.Data)
	if err != nil {
		return FeriadoReferencia{}, false, err
	}
	r := FeriadoReferencia{IDAPI: strings.TrimSpace(it.ID), Data: data, Nome: it.Nome, UF: strings.ToUpper(it.UF),
		Facultativo: tipo == "FACULTATIVO"}
	switch {
	case tipo == "MUNICIPAL" || (tipo == "FACULTATIVO" && it.CodigoIBGE != 0):
		r.Abrangencia, r.IBGE = AbrangenciaMunicipal, it.CodigoIBGE
	case tipo == "ESTADUAL" || tipo == "FACULTATIVO":
		r.Abrangencia = AbrangenciaEstadual
	default:
		return FeriadoReferencia{}, false, fmt.Errorf("tipo de feriado desconhecido: %q", it.Tipo)
	}
	if r.IDAPI == "" || strings.TrimSpace(r.Nome) == "" || len(r.UF) != 2 {
		return FeriadoReferencia{}, false, fmt.Errorf("feriado da API incompleto (%s %s)", it.Data, it.Nome)
	}
	return r, true, nil
}

// lerDataAPI aceita os dois formatos que a documentação da API mostra.
func lerDataAPI(texto string) (time.Time, error) {
	texto = strings.TrimSpace(texto)
	for _, formato := range []string{formatoDataBR, "2006-01-02"} {
		if d, err := time.Parse(formato, texto); err == nil {
			return d, nil
		}
	}
	return time.Time{}, fmt.Errorf("data da API inválida: %q", texto)
}
