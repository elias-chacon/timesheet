import {
  ChangeDetectionStrategy,
  Component,
  HostListener,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';
import {
  FormBuilder,
  FormControl,
  FormGroup,
  ReactiveFormsModule,
  Validators,
} from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { MatTabsModule } from '@angular/material/tabs';
import { catchError, debounceTime, from, map, of, startWith, switchMap } from 'rxjs';

import { ConfigPadrao, RotuloPadrao, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { Toast } from '../../core/toast';
import { corDoCanto, imagemDaAreaDeTransferencia, logoComoDataUrl } from '../../shared/imagem';
import { TsListEditorComponent } from '../../shared/ui/ts-list-editor';
import { ClienteStore } from '../clientes/cliente-store';
import { ColaboradorFormComponent } from './colaborador-form';
import { DestinatariosFormComponent } from '../destinatarios/destinatarios-form';
import { PeriodStore } from '../dashboard/period-store';
import { HeaderPreviewComponent } from './header-preview';
import { FeriadosFormComponent } from './feriados-form';
import { JiraFormComponent } from './jira-form';
import { NotificacoesFormComponent } from './notificacoes-form';
import { SistemaFormComponent } from './sistema-form';

/** Aba inicial do diálogo (a bandeja abre direto em Notificações, RF16). */
export interface DadosConfiguracoes {
  aba?:
    'colaborador' | 'padrao' | 'notificacoes' | 'sistema' | 'jira' | 'feriados' | 'destinatarios';
}

/** Ordem das abas no diálogo. */
const ABAS: readonly NonNullable<DadosConfiguracoes['aba']>[] = [
  'colaborador',
  'padrao',
  'notificacoes',
  'sistema',
  'jira',
  'feriados',
  'destinatarios',
];

/** Amostras do fundo da logo: tokens do app e cores comuns de marca. */
const CORES = [
  { nome: 'Branco', valor: '#FFFFFF' },
  { nome: 'Cinza claro', valor: '#EEF0F3' },
  { nome: 'Navy', valor: '#0B1641' },
  { nome: 'Azul', valor: '#0068CC' },
  { nome: 'Azul claro', valor: '#DCECFA' },
  { nome: 'Laranja', valor: '#F58220' },
  { nome: 'Verde', valor: '#1F6E3A' },
  { nome: 'Vermelho', valor: '#B42318' },
  { nome: 'Amarelo', valor: '#FFF4CC' },
  { nome: 'Preto', valor: '#000000' },
] as const;

/** Campos do modelo do nome do arquivo (RN30), na ordem de domain.CamposDoModelo. */
export const CAMPOS_DO_MODELO = [
  'cliente',
  'titulo',
  'projeto',
  'colaborador',
  'perfil',
  'computador',
  'inicio',
  'fim',
] as const;

/** Texto de exemplo do período pelo dia de início: 16 → "De 16 a 15 do mês seguinte" (RN28). */
export function exemploDePeriodo(dia: number): string {
  return dia === 1 ? 'Mês cheio, do dia 1 ao último' : `De ${dia} a ${dia - 1} do mês seguinte`;
}

/** #RRGGBB em maiúsculas, ou null se o texto não for uma cor (sem regex, Diretriz 1.6). */
export function corHex(texto: string): string | null {
  let cor = texto.trim().toUpperCase();
  if (cor && !cor.startsWith('#')) {
    cor = '#' + cor;
  }
  if (cor.length !== 7) {
    return null;
  }
  return [...cor.slice(1)].every((c) => '0123456789ABCDEF'.includes(c)) ? cor : null;
}

/**
 * Editar > Configurações (Design do Dashboard): abas Colaborador (RF33),
 * Padrão da planilha
 * (RF11), Notificações (RF13), Sistema (RF17), Jira (RF18), Feriados (RF23) e
 * Destinatários (RF07; grava na hora, DT-24). Validação final e normalização
 * no Go; o padrão vale para as próximas planilhas e as em aberto (RN05).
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
    ColaboradorFormComponent,
    NotificacoesFormComponent,
    SistemaFormComponent,
    JiraFormComponent,
    FeriadosFormComponent,
    DestinatariosFormComponent,
  ],
  templateUrl: './settings-dialog.html',
  styleUrl: './settings-dialog.scss',
})
export class SettingsDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly toast = inject(Toast);
  private readonly store = inject(PeriodStore);
  private readonly ref = inject<MatDialogRef<SettingsDialogComponent, ConfigPadrao>>(MatDialogRef);
  private readonly dados = inject<DadosConfiguracoes | null>(MAT_DIALOG_DATA, { optional: true });
  private readonly colaborador = viewChild(ColaboradorFormComponent);
  private readonly notificacoes = viewChild(NotificacoesFormComponent);
  private readonly sistema = viewChild(SistemaFormComponent);
  private readonly jira = viewChild(JiraFormComponent);
  private readonly feriados = viewChild(FeriadosFormComponent);
  protected readonly abaInicial = ABAS.indexOf(this.dados?.aba ?? 'padrao');
  protected readonly aba = signal(this.abaInicial);

  protected readonly colunas = Array.from({ length: 26 }, (_, i) => String.fromCharCode(65 + i));
  /** Dia de início do período: 1 a 28, todo mês tem (RN28). */
  protected readonly dias = Array.from({ length: 28 }, (_, i) => i + 1);
  protected readonly clientes = inject(ClienteStore);
  /** Campos do modelo do nome do arquivo (RN30), na ordem de domain.CamposDoModelo. */
  protected readonly camposDoModelo = CAMPOS_DO_MODELO;
  /** Exemplos da dica (chaves no template seriam lidas como ICU pelo Angular). */
  protected readonly exemplos = { data: '{inicio:aaaamm}', cliente: '{cliente}' };
  /** Nome que o modelo dá, calculado no Go; ou o motivo de o modelo não valer. */
  protected readonly previaNome = signal<{ nome: string; erro: string }>({ nome: '', erro: '' });

  protected readonly form = inject(FormBuilder).nonNullable.group({
    titulo: ['', [Validators.required, Validators.maxLength(100)]],
    projeto: ['', [Validators.required, Validators.maxLength(100)]],
    perfil: ['', [Validators.required, Validators.maxLength(100)]],
    colunaInicial: ['B'],
    jornada: ['08:00', [Validators.required, Validators.pattern(/^\d{1,2}:\d{2}$/)]],
    diaInicio: [16],
    modeloArquivo: ['', Validators.maxLength(150)],
  });
  protected readonly rotulosForm = new FormGroup<Record<string, FormControl<string>>>({});

  protected readonly rotulos = signal<RotuloPadrao[]>([]);
  protected readonly logo = signal('');
  /** Cor de fundo da célula da logo (#RRGGBB); vazio = sem cor. */
  protected readonly logoFundo = signal('');
  protected readonly cores = CORES;
  protected readonly projetos = signal<string[]>([]);
  protected readonly carregando = signal(true);
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');

  private readonly valores = toSignal(this.form.valueChanges, {
    initialValue: this.form.getRawValue(),
  });
  private readonly valoresRotulos = toSignal(this.rotulosForm.valueChanges, { initialValue: {} });

  protected readonly rotulosCabecalho = computed(() =>
    this.rotulos().filter((r) => r.grupo === 'cabecalho'),
  );
  protected readonly rotulosTabela = computed(() =>
    this.rotulos().filter((r) => r.grupo === 'tabela'),
  );
  protected readonly linhasPrevia = computed(() => {
    const v = this.valores();
    const r = this.valoresRotulos() as Record<string, string | undefined>;
    const rotulo = (chave: string) =>
      r[chave] || this.rotulos().find((x) => x.chave === chave)?.padrao || '';
    return [
      { rotulo: rotulo('colaborador'), valor: this.colaborador()?.nome() ?? '' },
      { rotulo: rotulo('projeto'), valor: v.projeto ?? '' },
      { rotulo: rotulo('perfil'), valor: v.perfil ?? '' },
    ];
  });
  protected readonly tituloPrevia = computed(() => this.valores().titulo ?? '');
  protected readonly colunaPrevia = computed(() => this.valores().colunaInicial ?? 'B');
  /** Mostra o período que o dia escolhido gera (RN28). */
  protected readonly periodoExemplo = computed(() =>
    exemploDePeriodo(this.valores().diaInicio ?? 16),
  );

  constructor() {
    this.form.controls.modeloArquivo.valueChanges
      .pipe(
        startWith(this.form.controls.modeloArquivo.value),
        debounceTime(300),
        switchMap((modelo) =>
          from(this.api.previaDoNome(modelo)).pipe(
            map((nome) => ({ nome, erro: '' })),
            catchError((e: unknown) => of({ nome: '', erro: mensagemDeErro(e) })),
          ),
        ),
        takeUntilDestroyed(),
      )
      .subscribe((previa) => this.previaNome.set(previa));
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

  protected definirFundo(cor: string): void {
    this.logoFundo.set(cor);
    this.erro.set('');
  }

  /** Cor digitada (#RRGGBB ou RRGGBB); vazio = sem cor; inválida mostra o erro e mantém a anterior. */
  protected digitarFundo(evento: Event): void {
    const campo = evento.target as HTMLInputElement;
    if (!campo.value.trim()) {
      this.definirFundo('');
      return;
    }
    const cor = corHex(campo.value);
    if (cor) {
      this.definirFundo(cor);
      campo.value = cor;
    } else {
      this.erro.set('Cor de fundo inválida: use #RRGGBB (ex.: #F58220).');
      campo.value = this.logoFundo();
    }
  }

  /** Acrescenta {campo} ao fim do modelo do nome do arquivo. */
  protected inserirCampo(campo: string): void {
    const controle = this.form.controls.modeloArquivo;
    controle.setValue(controle.value + `{${campo}}`);
    controle.markAsDirty();
  }

  /** Usa a cor do pixel do canto superior esquerdo da logo, para a célula emendar com ela. */
  protected async fundoDoCanto(): Promise<void> {
    try {
      this.definirFundo(await corDoCanto(this.logo()));
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    }
  }

  private async usarImagem(arquivo: Blob): Promise<void> {
    try {
      this.logo.set(await logoComoDataUrl(arquivo));
      this.erro.set('');
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    }
  }

  /**
   * Salva as abas: Jira primeiro (a que mais recusa: URL, token), a chave da
   * feriadosapi (aba Feriados; o resto dela grava na hora), Colaborador,
   * Notificações, Sistema (depois, pois o modo logon liga o início, RN11) e
   * Padrão (o cabeçalho das planilhas em aberto leva o nome já gravado).
   */
  protected async salvar(): Promise<void> {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      this.aba.set(ABAS.indexOf('padrao'));
      this.toast.aviso('Corrija os campos destacados.');
      return;
    }
    const colaborador = this.colaborador();
    const motivo = colaborador?.problema() ?? '';
    if (motivo) {
      this.aba.set(ABAS.indexOf('colaborador'));
      this.toast.aviso(motivo);
      return;
    }
    const notificacoes = this.notificacoes();
    if (notificacoes && !notificacoes.valido()) {
      this.aba.set(ABAS.indexOf('notificacoes'));
      this.toast.aviso('Corrija na aba Notificações: horário do lembrete ou tempo do aviso.');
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
        planilhasAtualizadas: 0,
      };
      try {
        await this.jira()?.salvar();
      } catch (e) {
        this.aba.set(ABAS.indexOf('jira'));
        throw e;
      }
      try {
        await this.feriados()?.salvar();
      } catch (e) {
        this.aba.set(ABAS.indexOf('feriados'));
        throw e;
      }
      try {
        await colaborador?.salvar();
      } catch (e) {
        this.aba.set(ABAS.indexOf('colaborador'));
        throw e;
      }
      await notificacoes?.salvar();
      await this.sistema()?.salvar();
      const salvo = await this.api.salvarPadrao(config);
      await this.store.padraoSalvo(salvo);
      this.ref.close(salvo);
    } catch (e) {
      this.toast.erro(e);
    } finally {
      this.ocupado.set(false);
    }
  }

  private preencher(config: ConfigPadrao): void {
    this.form.setValue({
      titulo: config.titulo,
      projeto: config.projeto,
      perfil: config.perfil,
      colunaInicial: config.colunaInicial,
      jornada: config.jornada,
      diaInicio: config.diaInicio || 16,
      modeloArquivo: config.modeloArquivo,
    });
    for (const r of config.rotulos) {
      this.rotulosForm.addControl(
        r.chave,
        new FormControl(r.valor, { nonNullable: true, validators: Validators.maxLength(40) }),
      );
    }
    this.rotulos.set(config.rotulos);
    this.logo.set(config.logo);
    this.logoFundo.set(config.logoFundo);
    this.projetos.set(config.projetosSistemas);
  }
}
