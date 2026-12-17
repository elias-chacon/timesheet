import { Injectable, inject, signal } from '@angular/core';
import { MatSnackBar, MatSnackBarConfig } from '@angular/material/snack-bar';
import { Observable } from 'rxjs';

import { TsToastComponent, TsToastDados, TsToastTipo } from '../shared/ui/ts-toast';
import { mensagemDeErro } from './timesheet-api';

/** Quanto o toast fica na tela sem configuração (pedido do usuário, DT-29). */
export const DURACAO_TOAST = 2000;
/** Limites do tempo configurável em Notificações internas (domain.ToastMinSeg/MaxSeg). */
export const TOAST_MIN_SEG = 1;
export const TOAST_MAX_SEG = 30;
/** Com botão de ação, tempo para clicar. */
export const DURACAO_TOAST_COM_ACAO = 10000;

/**
 * Avisos do app (DT-29): todo resultado de salvar e remover (sucesso,
 * informação, alerta e erro) vai num toast flutuante no canto superior
 * direito, por 2 s ou o tempo de Notificações internas (RNF17). Um por vez:
 * o novo substitui o anterior. Erro é anunciado ao leitor de tela na hora
 * (assertive).
 */
@Injectable({ providedIn: 'root' })
export class Toast {
  private readonly snack = inject(MatSnackBar);
  /** Tempo do toast sem ação, em ms; vem da configuração ao abrir o app e ao salvar. */
  private readonly duracao = signal(DURACAO_TOAST);

  /** Aplica o tempo salvo em Notificações internas (fora dos limites, fica o padrão). */
  definirTempo(segundos: number): void {
    const valido =
      Number.isInteger(segundos) && segundos >= TOAST_MIN_SEG && segundos <= TOAST_MAX_SEG;
    this.duracao.set(valido ? segundos * 1000 : DURACAO_TOAST);
  }

  /** Mostra um aviso de exemplo com o tempo escolhido, antes de salvar. */
  testar(segundos: number): void {
    this.abrir(
      { tipo: 'info', mensagem: `Assim aparecem os avisos do app: ${segundos} s na tela.` },
      segundos * 1000,
    );
  }

  sucesso(mensagem: string): void {
    this.abrir({ tipo: 'sucesso', mensagem });
  }

  info(mensagem: string): void {
    this.abrir({ tipo: 'info', mensagem });
  }

  aviso(mensagem: string): void {
    this.abrir({ tipo: 'aviso', mensagem });
  }

  /** Erro do Go (ou texto pronto) traduzido por mensagemDeErro. */
  erro(erro: unknown): void {
    this.abrir({ tipo: 'erro', mensagem: typeof erro === 'string' ? erro : mensagemDeErro(erro) });
  }

  /** Toast com botão (ex.: "Mostrar na pasta"); emite quando o usuário clica. */
  comAcao(
    mensagem: string,
    acao: string,
    tipo: TsToastTipo = 'sucesso',
    duracao = DURACAO_TOAST_COM_ACAO,
  ): Observable<void> {
    return this.abrir({ tipo, mensagem, acao }, Math.max(duracao, this.duracao())).onAction();
  }

  private abrir(dados: TsToastDados, duracao = this.duracao()) {
    const config: MatSnackBarConfig<TsToastDados> = {
      data: dados,
      duration: duracao,
      horizontalPosition: 'end',
      verticalPosition: 'top',
      panelClass: 'ts-toast-painel',
      politeness: dados.tipo === 'erro' ? 'assertive' : 'polite',
    };
    return this.snack.openFromComponent(TsToastComponent, config);
  }
}
