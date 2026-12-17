import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed, toObservable, toSignal } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatChipsModule } from '@angular/material/chips';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { DomSanitizer, SafeHtml } from '@angular/platform-browser';
import { catchError, combineLatest, debounceTime, from, map, of, switchMap } from 'rxjs';

import {
  CAMPOS_DO_EMAIL,
  Cliente,
  ModeloEmail,
  TimesheetApi,
  mensagemDeErro,
} from '../../core/timesheet-api';
import { Toast } from '../../core/toast';
import { TsHtmlEditorComponent } from '../../shared/ui/ts-html-editor';

/** O que o formulário recebe: o modelo (null = novo), os clientes e os outros modelos. */
export interface DadosModeloEmail {
  modelo: ModeloEmail | null;
  clientes: Cliente[];
  modelos: ModeloEmail[];
}

/** Chip de um cliente amarrado; `sai` = modelo de onde ele vem (RN46). */
interface ChipModelo {
  id: number;
  nome: string;
  sai: string;
}

/**
 * Inserir e editar modelo de e-mail (RF35): nome, Assunto e Corpo num editor
 * HTML, botões que inserem os campos (RN45) no último campo focado, prévia com
 * os dados do cliente selecionado e clientes em chips (um modelo por cliente:
 * quem vem de outro modelo muda, e o chip avisa de onde sai). Validação final
 * no Go; grava na hora.
 */
@Component({
  selector: 'app-modelo-email-form-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatDialogModule,
    MatButtonModule,
    MatChipsModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    TsHtmlEditorComponent,
  ],
  template: `
    <h2 mat-dialog-title>{{ original ? 'Editar modelo de e-mail' : 'Novo modelo de e-mail' }}</h2>
    <form [formGroup]="form" (ngSubmit)="salvar()" id="form-modelo-email">
      <mat-dialog-content class="corpo">
        <mat-form-field appearance="outline">
          <mat-label>Nome do modelo</mat-label>
          <input
            matInput
            formControlName="nome"
            autocomplete="off"
            maxlength="60"
            cdkFocusInitial
          />
          <mat-error>Obrigatório, até 60 caracteres</mat-error>
        </mat-form-field>
        <mat-form-field appearance="outline">
          <mat-label>Assunto</mat-label>
          <input
            #assunto
            matInput
            formControlName="assunto"
            autocomplete="off"
            maxlength="200"
            (focus)="alvo.set('assunto')"
          />
          <mat-error>Obrigatório, até 200 caracteres</mat-error>
        </mat-form-field>

        <div class="campos" role="group" aria-label="Inserir campo">
          <span class="rotulo"
            >Inserir campo{{ alvo() === 'assunto' ? ' no assunto' : ' no corpo' }}:</span
          >
          @for (c of campos; track c) {
            <button
              mat-stroked-button
              type="button"
              [attr.data-testid]="'campo-' + c"
              (mousedown)="$event.preventDefault()"
              (click)="inserirCampo(c)"
            >
              {{ '{' + c + '}' }}
            </button>
          }
        </div>
        <span class="rotulo">Corpo</span>
        <ts-html-editor
          testid="corpo-email"
          rotulo="Corpo do e-mail"
          [valor]="corpoInicial"
          (mudou)="corpo.set($event)"
          (focado)="alvo.set('corpo')"
        />
        <p class="dica">
          {{ exemplos.data }} usa o formato de data do Modelo do nome (aaaa, aa, mm, dd). Imagens
          PNG ou JPG até 2 MB vão embutidas no e-mail.
        </p>

        <section class="previa" aria-labelledby="titulo-previa" data-testid="previa-email">
          <h3 id="titulo-previa">Prévia</h3>
          @if (previa().erro) {
            <p class="erro-previa" role="status">{{ previa().erro }}</p>
          } @else {
            <p class="assunto-previa"><b>Assunto:</b> {{ previa().assunto }}</p>
            <div class="corpo-previa" [innerHTML]="previa().corpo"></div>
          }
        </section>

        <span class="rotulo">Clientes</span>
        @if (chips().length === 0) {
          <p class="dica" data-testid="sem-clientes-modelo">
            Nenhum cliente: o modelo fica guardado, sem uso no envio.
          </p>
        } @else {
          <mat-chip-set aria-label="Clientes amarrados ao modelo">
            @for (c of chips(); track c.id) {
              <mat-chip data-testid="chip-modelo" [attr.title]="c.sai ? 'Sai de ' + c.sai : c.nome">
                {{ c.nome }}
                @if (c.sai) {
                  <span class="sai">(sai de {{ c.sai }})</span>
                }
                <button
                  matChipRemove
                  type="button"
                  [attr.aria-label]="'Desamarrar ' + c.nome"
                  (click)="desamarrar(c.id)"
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
              data-testid="amarrar-cliente-modelo"
              [value]="null"
              (selectionChange)="amarrar($event.value); $event.source.writeValue(null)"
            >
              @for (c of livres(); track c.id) {
                <mat-option [value]="c.id"
                  >{{ c.nome }}{{ c.modelo ? ' (em ' + c.modelo + ')' : '' }}</mat-option
                >
              }
            </mat-select>
          </mat-form-field>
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
      min-width: 640px;
    }
    .rotulo {
      font-size: 13px;
      font-weight: 600;
      color: var(--ts-text);
    }
    .campos {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 6px;
      margin-bottom: 8px;
    }
    .campos button {
      font-family: var(--ts-font-mono);
      font-size: 12px;
    }
    .dica {
      margin: 4px 0;
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    .previa {
      margin: 8px 0;
      padding: 8px 12px;
      border: 1px dashed var(--ts-border);
      border-radius: var(--ts-radius-sm);
      background: var(--ts-surface);
    }
    .previa h3 {
      margin: 0 0 4px;
      font-size: 12px;
      color: var(--ts-text-muted);
    }
    .assunto-previa {
      margin: 0 0 4px;
      font-size: 13px;
    }
    .corpo-previa {
      font-size: 13px;
      max-height: 200px;
      overflow: auto;
    }
    .corpo-previa img {
      max-width: 100%;
    }
    .erro-previa {
      margin: 0;
      color: var(--ts-idle-fg);
      font-size: 12px;
    }
    .sai {
      margin-left: 4px;
      color: var(--ts-text-muted);
      font-size: 11px;
    }
    .combo {
      margin-top: 8px;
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
export class ModeloEmailFormDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly toast = inject(Toast);
  private readonly ref =
    inject<MatDialogRef<ModeloEmailFormDialogComponent, ModeloEmail>>(MatDialogRef);
  private readonly dados = inject<DadosModeloEmail>(MAT_DIALOG_DATA);
  private readonly sanitizer = inject(DomSanitizer);
  private readonly editor = viewChild.required(TsHtmlEditorComponent);
  private readonly campoAssunto = viewChild.required<ElementRef<HTMLInputElement>>('assunto');
  protected readonly original = this.dados.modelo;
  protected readonly campos = CAMPOS_DO_EMAIL;
  /** Exemplo da dica (chaves no template seriam lidas como ICU pelo Angular). */
  protected readonly exemplos = { data: '{inicio:dd/mm/aaaa}' };

  protected readonly form = inject(FormBuilder).nonNullable.group({
    nome: [this.original?.nome ?? '', [Validators.required, Validators.maxLength(60)]],
    assunto: [
      this.original?.assunto ?? 'Timesheet {inicio} a {fim}',
      [Validators.required, Validators.maxLength(200)],
    ],
  });
  protected readonly corpoInicial = this.original?.corpo ?? '';
  protected readonly corpo = signal(this.corpoInicial);
  /** Onde os botões de campo inserem: o último campo focado. */
  protected readonly alvo = signal<'assunto' | 'corpo'>('corpo');
  protected readonly clientesDoModelo = signal<number[]>([...(this.original?.clientes ?? [])]);
  protected readonly ocupado = signal(false);

  /** Modelo atual de cada cliente (outros modelos), para o aviso "sai de". */
  private readonly modeloDe = new Map(
    this.dados.modelos
      .filter((m) => m.id !== this.original?.id)
      .flatMap((m) => m.clientes.map((c) => [c, m.nome] as const)),
  );
  protected readonly chips = computed<ChipModelo[]>(() =>
    this.clientesDoModelo().map((id) => ({
      id,
      nome: this.dados.clientes.find((c) => c.id === id)?.nome ?? `Cliente ${id}`,
      sai: this.modeloDe.get(id) ?? '',
    })),
  );
  protected readonly livres = computed(() => {
    const amarrados = new Set(this.clientesDoModelo());
    return this.dados.clientes
      .filter((c) => !amarrados.has(c.id))
      .map((c) => ({ id: c.id, nome: c.nome, modelo: this.modeloDe.get(c.id) ?? '' }));
  });

  private readonly assunto = toSignal(this.form.controls.assunto.valueChanges, {
    initialValue: this.form.controls.assunto.value,
  });
  /** Prévia calculada no Go, com espera para não chamar a cada tecla. */
  protected readonly previa = signal<{ assunto: string; corpo: SafeHtml; erro: string }>({
    assunto: '',
    corpo: '',
    erro: '',
  });

  constructor() {
    combineLatest([toObservable(this.assunto), toObservable(this.corpo)])
      .pipe(
        debounceTime(300),
        switchMap(([assunto, corpo]) =>
          from(this.api.previaEmail(assunto, corpo)).pipe(
            // O Go já limpou o corpo (domain.LimparHTMLEmail): cores e imagens ficam.
            map((p) => ({
              assunto: p.assunto,
              corpo: this.sanitizer.bypassSecurityTrustHtml(p.corpo),
              erro: '',
            })),
            catchError((e: unknown) => of({ assunto: '', corpo: '', erro: mensagemDeErro(e) })),
          ),
        ),
        takeUntilDestroyed(),
      )
      .subscribe((p) => this.previa.set(p));
  }

  protected inserirCampo(campo: string): void {
    const texto = `{${campo}}`;
    if (this.alvo() === 'corpo') {
      this.editor().inserir(texto);
      return;
    }
    const entrada = this.campoAssunto().nativeElement;
    const atual = this.form.controls.assunto.value;
    const inicio = entrada.selectionStart ?? atual.length;
    const fim = entrada.selectionEnd ?? inicio;
    this.form.controls.assunto.setValue(atual.slice(0, inicio) + texto + atual.slice(fim));
    entrada.focus();
    entrada.setSelectionRange(inicio + texto.length, inicio + texto.length);
  }

  protected amarrar(clienteId: number | null): void {
    if (clienteId === null || this.clientesDoModelo().includes(clienteId)) {
      return;
    }
    this.clientesDoModelo.update((l) => [...l, clienteId]);
  }

  protected desamarrar(clienteId: number): void {
    this.clientesDoModelo.update((l) => l.filter((id) => id !== clienteId));
  }

  protected async salvar(): Promise<void> {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      this.toast.aviso('Corrija os campos destacados.');
      return;
    }
    this.ocupado.set(true);
    try {
      // Imagem colada ou arrastada (SVG, link externo) ainda em conversão: espera (RN47).
      await this.editor().normalizarImagens();
      const salvo = await this.api.salvarModeloEmail({
        id: this.original?.id ?? 0,
        ...this.form.getRawValue(),
        corpo: this.corpo(),
        clientes: this.clientesDoModelo(),
      });
      this.toast.sucesso(`Modelo ${salvo.nome} salvo`);
      this.ref.close(salvo);
    } catch (e) {
      this.toast.erro(e);
    } finally {
      this.ocupado.set(false);
    }
  }
}
