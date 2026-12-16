import { ChangeDetectionStrategy, Component } from '@angular/core';
import { MatDialog } from '@angular/material/dialog';

import { PAGINA_TOKENS } from '../../core/timesheet-api';
import { AjudaCredencial, CredencialAjudaComponent } from '../credencial/credencial-ajuda';

/** Passos para criar o token do Jira (RF20, RN24). */
export const AJUDA_TOKEN_JIRA: AjudaCredencial = {
  titulo: 'Como criar o token do Jira',
  passos: [
    'Abra a página de tokens da Atlassian (botão abaixo). Se pedir, entre com a conta Atlassian da empresa.',
    'Clique em <b>Create API token</b>.',
    'Dê um nome, por exemplo <b>Timesheet</b>.',
    'Escolha a data de validade. O app não consegue ler a validade: ao vencer, a situação vira "Token inválido ou expirado".',
    'Clique em <b>Create</b> e depois em <b>Copy</b>. O token aparece uma vez só.',
    'Cole no campo Token da aba Jira, salve e use <b>Testar conexão</b>.',
  ],
  pagina: PAGINA_TOKENS,
  botao: 'Abrir página de tokens',
  avisos: [
    'O token é pessoal: não compartilhe',
    'Não é preciso criar app em developer.atlassian.com',
    'Token vencido: crie outro e substitua na aba Jira',
  ],
  abrir: (api) => api.abrirPaginaTokens(),
};

/**
 * Modal "Como criar o token do Jira" (RF20, RN24) sobre o conteúdo comum das
 * credenciais (RF29). Abre por cima de outro diálogo sem fechá-lo.
 */
@Component({
  selector: 'app-jira-token-help-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CredencialAjudaComponent],
  template: `<app-credencial-ajuda [ajuda]="ajuda" />`,
})
export class JiraTokenHelpDialogComponent {
  protected readonly ajuda = AJUDA_TOKEN_JIRA;
}

/** Abre a ajuda do token por cima do que estiver aberto (RF20). */
export function abrirAjudaDoToken(dialog: MatDialog): void {
  dialog.open(JiraTokenHelpDialogComponent, { width: '560px', maxWidth: 'calc(100vw - 32px)' });
}
