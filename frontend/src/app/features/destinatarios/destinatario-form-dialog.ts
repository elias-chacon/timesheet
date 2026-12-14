import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';

import { Destinatario, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';

/**
 * Editar > Inserir Novo (RF08) e edição de um destinatário. Formato e
 * duplicidade do e-mail são conferidos no Go; a recusa aparece no campo.
 * Fecha com o destinatário gravado.
 */
@Component({
  selector: 'app-destinatario-form-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatDialogModule,
    MatButtonModule,
    MatCheckboxModule,
    MatFormFieldModule,
    MatInputModule,
  ],
  template: `
    <h2 mat-dialog-title>{{ original ? 'Editar destinatário' : 'Novo destinatário' }}</h2>
    <form [formGroup]="form" (ngSubmit)="salvar()" id="form-destinatario">
      <mat-dialog-content class="corpo">
        <mat-form-field appearance="outline">
          <mat-label>Nome</mat-label>
          <input
            matInput
            formControlName="nome"
            autocomplete="off"
            maxlength="100"
            cdkFocusInitial
          />
          <mat-error>Obrigatório, até 100 caracteres</mat-error>
        </mat-form-field>
        <mat-form-field appearance="outline">
          <mat-label>E-mail</mat-label>
          <input matInput type="email" formControlName="email" autocomplete="off" maxlength="254" />
          <mat-error>{{ erroEmail() || 'Obrigatório' }}</mat-error>
        </mat-form-field>
        <mat-checkbox formControlName="principal">Principal</mat-checkbox>
        <p class="dica">Principal recebe o timesheet quando o envio por e-mail existir.</p>
        @if (erro()) {
          <p class="erro" role="alert">{{ erro() }}</p>
        }
      </mat-dialog-content>
      <mat-dialog-actions align="end">
        <button mat-button type="button" mat-dialog-close>Cancelar</button>
        <button mat-flat-button type="submit" [disabled]="ocupado()">Salvar</button>
      </mat-dialog-actions>
    </form>
  `,
  styles: `
    .corpo {
      display: flex;
      flex-direction: column;
      gap: 4px;
      min-width: 380px;
    }
    .dica {
      margin: 0;
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    .erro {
      margin: 8px 0 0;
      padding: 8px 12px;
      border-radius: var(--ts-radius-sm);
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
    }
  `,
})
export class DestinatarioFormDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly ref =
    inject<MatDialogRef<DestinatarioFormDialogComponent, Destinatario>>(MatDialogRef);
  protected readonly original = inject<Destinatario | null>(MAT_DIALOG_DATA, { optional: true });

  protected readonly form = inject(FormBuilder).nonNullable.group({
    nome: [this.original?.nome ?? '', [Validators.required, Validators.maxLength(100)]],
    email: [this.original?.email ?? '', [Validators.required, Validators.maxLength(254)]],
    principal: [this.original?.principal ?? false],
  });
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');
  /** Recusa do Go para o e-mail (inválido ou já cadastrado), mostrada no campo (RF08). */
  protected readonly erroEmail = signal('');

  constructor() {
    this.form.controls.email.valueChanges.subscribe(() => this.erroEmail.set(''));
  }

  protected async salvar(): Promise<void> {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }
    this.ocupado.set(true);
    this.erro.set('');
    try {
      const salvo = await this.api.salvarDestinatario({
        id: this.original?.id ?? 0,
        ...this.form.getRawValue(),
      });
      this.ref.close(salvo);
    } catch (e) {
      const mensagem = mensagemDeErro(e);
      if (mensagem.startsWith('e-mail')) {
        this.erroEmail.set(mensagem);
        this.form.controls.email.setErrors({ go: mensagem });
        this.form.controls.email.markAsTouched();
      } else {
        this.erro.set(mensagem);
      }
    } finally {
      this.ocupado.set(false);
    }
  }
}
