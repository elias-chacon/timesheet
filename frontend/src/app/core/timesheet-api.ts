import { Injectable } from '@angular/core';

import {
  DiaPainel,
  Linha,
  Painel as PainelGo,
  PlanilhaService,
  PreviaHoras,
  ResumoPlanilha,
  SistemaService,
} from '../../../bindings/github.com/elias-chacon/timesheet/internal/app';

export type {
  Cabecalho,
  DiaPainel,
  IndicadoresPainel,
  Linha,
  PreviaHoras,
  ResumoPlanilha,
} from '../../../bindings/github.com/elias-chacon/timesheet/internal/app';

/** Painel com listas sempre presentes (slice nil do Go chega como null). */
export type Painel = Omit<PainelGo, 'dias' | 'linhas'> & { dias: DiaPainel[]; linhas: Linha[] };

export function painelDoGo(p: PainelGo): Painel {
  return { ...p, dias: p.dias ?? [], linhas: p.linhas ?? [] };
}

/** Único ponto do frontend que chama os bindings do Wails (Diretriz 1.3). */
@Injectable({ providedIn: 'root' })
export class TimesheetApi {
  /** Versão 1.MINOR.BUILD embutida no executável (RNF08). */
  versao(): Promise<string> {
    return SistemaService.Versao();
  }

  /** Períodos do mais recente ao mais antigo (RF05). */
  async planilhas(): Promise<ResumoPlanilha[]> {
    return (await PlanilhaService.Planilhas()) ?? [];
  }

  /** Cria a planilha do período seguinte ao último (RF02). */
  novaPlanilha(): Promise<ResumoPlanilha> {
    return PlanilhaService.NovaPlanilha();
  }

  /** Cabeçalho, indicadores, faixa de dias e linhas da planilha (RF04). */
  async painel(planilhaId: number): Promise<Painel> {
    return painelDoGo(await PlanilhaService.Painel(planilhaId));
  }

  /** Grava a linha (RN02–RN04) e devolve o painel atualizado. */
  async salvarLinha(linha: Linha): Promise<Painel> {
    return painelDoGo(await PlanilhaService.SalvarLinha(linha));
  }

  /** Nova linha vazia na mesma data (RF06). */
  async dividirDia(linhaId: number): Promise<Painel> {
    return painelDoGo(await PlanilhaService.DividirDia(linhaId));
  }

  /** Exclui a linha; a única do dia é recusada (RN25). */
  async excluirLinha(linhaId: number): Promise<Painel> {
    return painelDoGo(await PlanilhaService.ExcluirLinha(linhaId));
  }

  /** Horas da linha ainda não salva, com o motivo; ajuste inválido em erroAjuste (RN02, RN03). */
  previaHoras(linha: Linha): Promise<PreviaHoras> {
    return PlanilhaService.PreviaHoras(linha);
  }

  /** Ausências na grafia canônica (RN04). */
  async ausencias(): Promise<string[]> {
    return (await PlanilhaService.Ausencias()) ?? [];
  }

  /** Opções do campo Projeto/Sistema. */
  async projetosSistemas(): Promise<string[]> {
    return (await PlanilhaService.ProjetosSistemas()) ?? [];
  }
}

/** Texto do erro vindo do Go (Wails rejeita com Error ou objeto com message). */
export function mensagemDeErro(erro: unknown): string {
  if (erro instanceof Error) {
    return erro.message;
  }
  if (typeof erro === 'object' && erro !== null && 'message' in erro) {
    return String((erro as { message: unknown }).message);
  }
  return String(erro);
}
