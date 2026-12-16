package domain

import (
	"slices"
	"time"
)

// regraNacional é um feriado nacional (ou ponto facultativo) do calendário
// (RN39): data fixa (Mes/Dia) ou deslocada da Páscoa (DiasDaPascoa), com o ano
// em que a lei passou a valer e, se revogada, o último ano.
type regraNacional struct {
	Motivo       string
	Mes          time.Month // 0 = móvel
	Dia          int
	DiasDaPascoa int
	Facultativo  bool
	DesdeAno     int // 0 = sempre
	AteAno       int // 0 = em vigor
}

// regrasNacionais: feriado nacional novo criado por lei exige nova versão do
// app; até lá, o usuário inclui à mão (RN39).
var regrasNacionais = []regraNacional{
	{Motivo: "Confraternização Universal", Mes: time.January, Dia: 1},
	{Motivo: "Carnaval", DiasDaPascoa: -48, Facultativo: true},
	{Motivo: "Carnaval", DiasDaPascoa: -47, Facultativo: true},
	{Motivo: "Quarta-feira de Cinzas", DiasDaPascoa: -46, Facultativo: true},
	{Motivo: "Sexta-feira Santa", DiasDaPascoa: -2},
	{Motivo: "Tiradentes", Mes: time.April, Dia: 21},
	{Motivo: "Dia do Trabalho", Mes: time.May, Dia: 1},
	{Motivo: "Corpus Christi", DiasDaPascoa: 60, Facultativo: true},
	{Motivo: "Independência do Brasil", Mes: time.September, Dia: 7},
	{Motivo: "Nossa Senhora Aparecida", Mes: time.October, Dia: 12},
	{Motivo: "Finados", Mes: time.November, Dia: 2},
	{Motivo: "Proclamação da República", Mes: time.November, Dia: 15},
	// Lei 14.759/2023.
	{Motivo: "Dia Nacional de Zumbi e da Consciência Negra", Mes: time.November, Dia: 20, DesdeAno: 2024},
	{Motivo: "Natal", Mes: time.December, Dia: 25},
}

// Pascoa devolve o domingo de Páscoa do ano (calendário gregoriano,
// algoritmo de Meeus/Jones/Butcher).
func Pascoa(ano int) time.Time {
	a := ano % 19
	b, c := ano/100, ano%100
	d, e := b/4, b%4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	mes := (h + l - 7*m + 114) / 31
	dia := (h+l-7*m+114)%31 + 1
	return time.Date(ano, time.Month(mes), dia, 0, 0, 0, 0, time.UTC)
}

// FeriadosNacionais calcula os feriados nacionais e pontos facultativos do
// ano (RN39), em ordem de data, com origem "calculado" e sem repetição (cada
// ano é calculado de novo: os móveis mudam de data).
func FeriadosNacionais(ano int) []Feriado {
	pascoa := Pascoa(ano)
	var lista []Feriado
	for _, r := range regrasNacionais {
		if (r.DesdeAno != 0 && ano < r.DesdeAno) || (r.AteAno != 0 && ano > r.AteAno) {
			continue
		}
		data := pascoa.AddDate(0, 0, r.DiasDaPascoa)
		if r.Mes != 0 {
			data = time.Date(ano, r.Mes, r.Dia, 0, 0, 0, 0, time.UTC)
		}
		lista = append(lista, Feriado{
			Data: data, Motivo: r.Motivo, Abrangencia: AbrangenciaNacional,
			Origem: OrigemCalculado, Facultativo: r.Facultativo,
		})
	}
	slices.SortStableFunc(lista, func(a, b Feriado) int { return a.Data.Compare(b.Data) })
	return lista
}
