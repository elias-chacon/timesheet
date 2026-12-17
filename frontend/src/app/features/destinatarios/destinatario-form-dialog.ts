import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatChipsModule } from '@angular/material/chips';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';

import {
  Cliente,
  Destinatario,
  TimesheetApi,
  VinculoDestinatario,
  mensagemDeErro,
} from '../../core/timesheet-api';
import { Toast } from '../../core/toast';

/** O que a aba passa ao formulário: o destinatário (null = novo) e os clientes do app. */
export interface DadosDestinatario {
  destinatario: Destinatario | null;
  clientes: Cliente[];
}

/**
 * Inserir (RF08) e editar destinatário: nome, e-mail e os clientes amarrados
 * em chips (DT-24). O combo amarra mais um cliente; ★ no chip liga ou desliga
 * principal naquele cliente; ✕ desamarra. Com um cliente só no app, o novo já
 * vem amarrado a ele. Formato e duplicidade do e-mail são conferidos no Go; a
 * recusa aparece no campo. Fecha com o destinatário gravado.
 */
@Component({
  selector: 'app-destinatario-form-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatDialogModule,
    MatButtonModule,
    MatChipsModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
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

        <span class="rotulo">Clientes</span>
        @if (chips().length === 0) {
          <p class="dica" data-testid="sem-clientes">
            Nenhum cliente amarrado; a pessoa fica no cadastro.
          </p>
        } @else {
          <mat-chip-set aria-label="Clientes amarrados">
            @for (c of chips(); track c.clienteId) {
              <mat-chip data-testid="chip-vinculo" [class.principal]="c.principal">
                <button
                  type="button"
                  class="estrela"
                  [attr.aria-pressed]="c.principal"
                  [attr.aria-label]="'Principal em ' + c.nome"
                  [attr.title]="c.principal ? 'Principal em ' + c.nome : 'Tornar principal'"
                  (click)="alternarPrincipal(c.clienteId)"
                >
                  {{ c.principal ? '★' : '☆' }}
                </button>
                {{ c.nome }}
                <button
                  matChipRemove
                  type="button"
                  [attr.aria-label]="'Desamarrar ' + c.nome"
                  (click)="desamarrar(c.clienteId)"
                >
                  ✕
                </button>
              </mat-chip>
            }
          </mat-chip-set>
        }
        @if (livres().length > 0) {
          <mat-form-field appearance="outline" class="combo">
            <mat-label>Amarrar a um cliente</mat-label>
            <mat-select
              data-testid="amarrar-cliente"
              [value]="null"
              (selectionChange)="amarrar($event.value); $event.source.writeValue(null)"
            >
              @for (c of livres(); track c.id) {
                <mat-option [value]="c.id">{{ c.nome }}</mat-option>
              }
            </mat-select>
          </mat-form-field>
        }
        <p class="dica">★ = principal naquele cliente; recebe quando o envio por e-mail existir.</p>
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
      min-width: 420px;
    }
    .rotulo {
      font-size: 13px;
      font-weight: 600;
      color: var(--ts-text);
    }
    .combo {
      margin-top: 8px;
    }
    .estrela {
      margin-right: 4px;
      border: 0;
      background: none;
      padding: 0;
      cursor: pointer;
      color: inherit;
      font-size: 16px;
      line-height: 1;
    }
    mat-chip.principal {
      font-weight: 600;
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
  private readonly toast = inject(Toast);
  private readonly ref =
    inject<MatDialogRef<DestinatarioFormDialogComponent, Destinatario>>(MatDialogRef);
  private readonly dados = inject<DadosDestinatario>(MAT_DIALOG_DATA);
  protected readonly original = this.dados.destinatario;
  private readonly todos = this.dados.clientes;

  protected readonly form = inject(FormBuilder).nonNullable.group({
    nome: [this.original?.nome ?? '', [Validators.required, Validators.maxLength(100)]],
    email: [this.original?.email ?? '', [Validators.required, Validators.maxLength(254)]],
  });
  protected readonly vinculos = signal<VinculoDestinatario[]>(
    this.original
      ? this.original.clientes.map((v) => ({ ...v }))
      : this.todos.length === 1
        ? [{ clienteId: this.todos[0].id, principal: false }]
        : [],
  );
  protected readonly chips = computed(() =>
    this.vinculos().map((v) => ({
      ...v,
      nome: this.todos.find((c) => c.id === v.clienteId)?.nome ?? `Cliente ${v.clienteId}`,
    })),
  );
  /** Clientes ainda não amarrados: as opções do combo. */
  protected readonly livres = computed(() => {
    const amarrados = new Set(this.vinculos().map((v) => v.clienteId));
    return this.todos.filter((c) => !amarrados.has(c.id));
  });
  protected readonly ocupado = signal(false);
  /** Recusa do Go para o e-mail (inválido ou já cadastrado), mostrada no campo (RF08). */
  protected readonly erroEmail = signal('');

  constructor() {
    this.form.controls.email.valueChanges.subscribe(() => this.erroEmail.set(''));
  }

  protected amarrar(clienteId: number | null): void {
    if (clienteId === null || this.vinculos().some((v) => v.clienteId === clienteId)) {
      return;
    }
    this.vinculos.update((l) => [...l, { clienteId, principal: false }]);
  }

  protected desamarrar(clienteId: number): void {
    this.vinculos.update((l) => l.filter((v) => v.clienteId !== clienteId));
  }

  protected alternarPrincipal(clienteId: number): void {
    this.vinculos.update((l) =>
      l.map((v) => (v.clienteId === clienteId ? { ...v, principal: !v.principal } : v)),
    );
  }

  protected async salvar(): Promise<void> {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      this.toast.aviso('Corrija os campos destacados.');
      return;
    }
    this.ocupado.set(true);
    try {
      const salvo = await this.api.salvarDestinatario({
        id: this.original?.id ?? 0,
        ...this.form.getRawValue(),
        clientes: this.vinculos(),
      });
      this.toast.sucesso(`${salvo.nome} salvo`);
      this.ref.close(salvo);
    } catch (e) {
      const mensagem = mensagemDeErro(e);
      if (mensagem.startsWith('e-mail')) {
        this.erroEmail.set(mensagem);
        this.form.controls.email.setErrors({ go: mensagem });
        this.form.controls.email.markAsTouched();
      }
      this.toast.erro(mensagem);
    } finally {
      this.ocupado.set(false);
    }
  }
}
