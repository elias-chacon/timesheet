import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MAT_DIALOG_DATA, MatDialog, MatDialogModule } from '@angular/material/dialog';
import { firstValueFrom } from 'rxjs';

/** O que a confirmação pergunta. */
export interface TsConfirmacao {
  titulo: string;
  mensagem: string;
  confirmar: string;
  /** Ação destrutiva: botão em vermelho. */
  perigo?: boolean;
}

/** Diálogo de confirmação (exclusões). Fecha com true só ao confirmar. */
@Component({
  selector: 'ts-confirm-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatDialogModule, MatButtonModule],
  template: `
    <h2 mat-dialog-title>{{ dados.titulo }}</h2>
    <mat-dialog-content>{{ dados.mensagem }}</mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" [mat-dialog-close]="false">Cancelar</button>
      <button
        mat-flat-button
        type="button"
        [class.perigo]="dados.perigo"
        [mat-dialog-close]="true"
        cdkFocusInitial
      >
        {{ dados.confirmar }}
      </button>
    </mat-dialog-actions>
  `,
  styles: `
    .perigo {
      --mat-button-filled-container-color: #b3261e;
    }
  `,
})
export class TsConfirmDialogComponent {
  protected readonly dados = inject<TsConfirmacao>(MAT_DIALOG_DATA);
}

/** Abre a confirmação e resolve true só se o usuário confirmar. */
export async function confirmar(dialog: MatDialog, dados: TsConfirmacao): Promise<boolean> {
  const ref = dialog.open<TsConfirmDialogComponent, TsConfirmacao, boolean>(
    TsConfirmDialogComponent,
    {
      data: dados,
      width: '420px',
    },
  );
  return (await firstValueFrom(ref.afterClosed())) === true;
}
