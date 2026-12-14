import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialogModule, MatDialogRef } from '@angular/material/dialog';

import { mensagemDeErro } from '../../core/timesheet-api';
import { TsListEditorComponent } from '../../shared/ui/ts-list-editor';
import { PeriodStore } from './period-store';

/**
 * Cadastro de Projetos/Sistemas aberto pela tela de edição do dia: incluir,
 * renomear, ordenar e remover. Lançamentos já gravados mantêm o texto antigo.
 */
@Component({
  selector: 'app-projetos-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatDialogModule, MatButtonModule, TsListEditorComponent],
  template: `
    <h2 mat-dialog-title>Projetos/Sistemas</h2>
    <mat-dialog-content>
      <p class="dica">
        Opções do campo Projeto/Sistema. Lançamentos já gravados mantêm o nome que tinham.
      </p>
      <ts-list-editor
        [(itens)]="lista"
        rotuloNovo="Novo Projeto/Sistema"
        rotuloLista="Projetos/Sistemas"
        textoVazio="Nenhum Projeto/Sistema cadastrado."
        [maximo]="50"
      />
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" mat-dialog-close>Cancelar</button>
      <button mat-flat-button type="button" [disabled]="ocupado()" (click)="salvar()">
        Salvar lista
      </button>
    </mat-dialog-actions>
  `,
  styles: `
    .dica {
      margin: 0 0 12px;
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    .erro {
      margin: 12px 0 0;
      padding: 8px 12px;
      border-radius: var(--ts-radius-sm);
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
    }
  `,
})
export class ProjetosDialogComponent {
  private readonly store = inject(PeriodStore);
  private readonly ref = inject<MatDialogRef<ProjetosDialogComponent, boolean>>(MatDialogRef);

  protected readonly lista = signal([...this.store.projetosSistemas()]);
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');

  protected async salvar(): Promise<void> {
    this.ocupado.set(true);
    this.erro.set('');
    try {
      await this.store.salvarProjetosSistemas(this.lista());
      this.ref.close(true);
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    } finally {
      this.ocupado.set(false);
    }
  }
}
