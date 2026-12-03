import { ChangeDetectionStrategy, Component, HostListener, computed, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormBuilder, FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { MatTabsModule } from '@angular/material/tabs';

import { ConfigPadrao, RotuloPadrao, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { imagemDaAreaDeTransferencia, logoComoDataUrl } from '../../shared/imagem';
import { TsListEditorComponent } from '../../shared/ui/ts-list-editor';
import { PeriodStore } from '../dashboard/period-store';
import { HeaderPreviewComponent } from './header-preview';

/** Cor mostrada no seletor quando a logo não tem fundo. */
const BRANCO = '#FFFFFF';

/**
 * Editar > Configurações (Design do Dashboard): por enquanto a aba Padrão da
 * planilha (RF11). Validação final e normalização no Go; vale para as próximas
 * planilhas (RN05), exceto a jornada.
 */
@Component({
  selector: 'app-settings-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatDialogModule,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    MatTabsModule,
    TsListEditorComponent,
    HeaderPreviewComponent,
  ],
  templateUrl: './settings-dialog.html',
  styleUrl: './settings-dialog.scss',
})
export class SettingsDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly store = inject(PeriodStore);
  private readonly ref = inject<MatDialogRef<SettingsDialogComponent, boolean>>(MatDialogRef);

  protected readonly colunas = Array.from({ length: 26 }, (_, i) => String.fromCharCode(65 + i));

  protected readonly form = inject(FormBuilder).nonNullable.group({
    titulo: ['', [Validators.required, Validators.maxLength(100)]],
    colaborador: ['', [Validators.required, Validators.maxLength(100)]],
    projeto: ['', [Validators.required, Validators.maxLength(100)]],
    perfil: ['', [Validators.required, Validators.maxLength(100)]],
    colunaInicial: ['B'],
    jornada: ['08:00', [Validators.required, Validators.pattern(/^\d{1,2}:\d{2}$/)]],
  });
  protected readonly rotulosForm = new FormGroup<Record<string, FormControl<string>>>({});

  protected readonly rotulos = signal<RotuloPadrao[]>([]);
  protected readonly logo = signal('');
  /** Cor de fundo da célula da logo (#RRGGBB); vazio = sem cor. */
  protected readonly logoFundo = signal('');
  protected readonly corDoSeletor = computed(() => this.logoFundo() || BRANCO);
  protected readonly projetos = signal<string[]>([]);
  protected readonly carregando = signal(true);
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');

  private readonly valores = toSignal(this.form.valueChanges, { initialValue: this.form.getRawValue() });
  private readonly valoresRotulos = toSignal(this.rotulosForm.valueChanges, { initialValue: {} });

  protected readonly rotulosCabecalho = computed(() => this.rotulos().filter((r) => r.grupo === 'cabecalho'));
  protected readonly rotulosTabela = computed(() => this.rotulos().filter((r) => r.grupo === 'tabela'));
  protected readonly linhasPrevia = computed(() => {
    const v = this.valores();
    const r = this.valoresRotulos() as Record<string, string | undefined>;
    const rotulo = (chave: string) => r[chave] || this.rotulos().find((x) => x.chave === chave)?.padrao || '';
    return [
      { rotulo: rotulo('colaborador'), valor: v.colaborador ?? '' },
      { rotulo: rotulo('projeto'), valor: v.projeto ?? '' },
      { rotulo: rotulo('perfil'), valor: v.perfil ?? '' },
    ];
  });
  protected readonly tituloPrevia = computed(() => this.valores().titulo ?? '');
  protected readonly colunaPrevia = computed(() => this.valores().colunaInicial ?? 'B');

  constructor() {
    this.api
      .padrao()
      .then((config) => this.preencher(config))
      .catch((e: unknown) => this.erro.set(mensagemDeErro(e)))
      .finally(() => this.carregando.set(false));
  }

  protected escolherLogo(evento: Event): void {
    const campo = evento.target as HTMLInputElement;
    const arquivo = campo.files?.[0];
    campo.value = '';
    if (arquivo) {
      void this.usarImagem(arquivo);
    }
  }

  /** Ctrl+V com uma imagem copiada de qualquer origem; texto colado segue para o campo. */
  @HostListener('document:paste', ['$event'])
  protected colar(evento: ClipboardEvent): void {
    const imagem = imagemDaAreaDeTransferencia(evento.clipboardData);
    if (!imagem || this.carregando()) {
      return;
    }
    evento.preventDefault();
    void this.usarImagem(imagem);
  }

  protected escolherFundo(evento: Event): void {
    this.logoFundo.set((evento.target as HTMLInputElement).value.toUpperCase());
  }

  private async usarImagem(arquivo: Blob): Promise<void> {
    try {
      this.logo.set(await logoComoDataUrl(arquivo));
      this.erro.set('');
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    }
  }

  protected async salvar(): Promise<void> {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      this.erro.set('Corrija os campos destacados.');
      return;
    }
    this.ocupado.set(true);
    this.erro.set('');
    try {
      const valoresRotulos = this.rotulosForm.getRawValue();
      const config: ConfigPadrao = {
        ...this.form.getRawValue(),
        logo: this.logo(),
        logoFundo: this.logoFundo(),
        rotulos: this.rotulos().map((r) => ({ ...r, valor: valoresRotulos[r.chave] ?? '' })),
        projetosSistemas: this.projetos(),
      };
      const salvo = await this.api.salvarPadrao(config);
      await this.store.padraoSalvo(salvo);
      this.ref.close(true);
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    } finally {
      this.ocupado.set(false);
    }
  }

  private preencher(config: ConfigPadrao): void {
    this.form.setValue({
      titulo: config.titulo,
      colaborador: config.colaborador,
      projeto: config.projeto,
      perfil: config.perfil,
      colunaInicial: config.colunaInicial,
      jornada: config.jornada,
    });
    for (const r of config.rotulos) {
      this.rotulosForm.addControl(r.chave, new FormControl(r.valor, { nonNullable: true, validators: Validators.maxLength(40) }));
    }
    this.rotulos.set(config.rotulos);
    this.logo.set(config.logo);
    this.logoFundo.set(config.logoFundo);
    this.projetos.set(config.projetosSistemas);
  }
}
