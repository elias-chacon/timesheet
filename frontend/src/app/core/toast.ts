import { Injectable, inject } from '@angular/core';
import { MatSnackBar, MatSnackBarConfig } from '@angular/material/snack-bar';
import { Observable } from 'rxjs';

import { TsToastComponent, TsToastDados, TsToastTipo } from '../shared/ui/ts-toast';
import { mensagemDeErro } from './timesheet-api';

/** Quanto o toast fica na tela (pedido do usuário, DT-29). */
export const DURACAO_TOAST = 2000;
/** Com botão de ação, tempo para clicar. */
export const DURACAO_TOAST_COM_ACAO = 10000;

/**
 * Avisos do app (DT-29): todo resultado de salvar e remover (sucesso,
 * informação, alerta e erro) vai num toast flutuante no canto superior
 * direito, por 2 s. Um por vez: o novo substitui o anterior. Erro é
 * anunciado ao leitor de tela na hora (assertive).
 */
@Injectable({ providedIn: 'root' })
export class Toast {
  private readonly snack = inject(MatSnackBar);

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
    return this.abrir({ tipo, mensagem, acao }, duracao).onAction();
  }

  private abrir(dados: TsToastDados, duracao = DURACAO_TOAST) {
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
