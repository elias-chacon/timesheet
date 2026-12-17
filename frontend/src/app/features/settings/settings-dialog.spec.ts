import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { ConfigPadrao, TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa, clientes, configPadrao } from '../../testing/painel-fixture';
import { ClienteStore } from '../clientes/cliente-store';
import { PeriodStore } from '../dashboard/period-store';
import { letraDaColuna } from './header-preview';
import {
  DadosConfiguracoes,
  SettingsDialogComponent,
  corHex,
  exemploDePeriodo,
} from './settings-dialog';

const esperar = (ms = 0) => new Promise((r) => setTimeout(r, ms));

interface Acesso {
  form: { controls: Record<string, { setValue(v: string | number): void }> };
  rotulosForm: { controls: Record<string, { setValue(v: string): void }> };
  projetos: { set(v: string[]): void };
  logo: { set(v: string): void; (): string };
  logoFundo: () => string;
  definirFundo(cor: string): void;
  escolherLogo(e: Event): void;
}

/** Evento de colar com os itens dados (jsdom não tem DataTransfer). */
function colar(itens: { kind: string; type: string; getAsFile(): File | null }[]): ClipboardEvent {
  const evento = new Event('paste', { cancelable: true }) as ClipboardEvent;
  Object.defineProperty(evento, 'clipboardData', { value: { items: itens } });
  document.dispatchEvent(evento);
  return evento;
}

const PNG = () =>
  new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], 'logo.png', { type: 'image/png' });

async function montar(api = apiFalsa(), dados: DadosConfiguracoes | null = null) {
  const ref = { close: vi.fn() };
  TestBed.configureTestingModule({
    imports: [SettingsDialogComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: MatDialogRef, useValue: ref },
      { provide: MAT_DIALOG_DATA, useValue: dados },
    ],
  });
  await TestBed.inject(PeriodStore).carregar();
  await TestBed.inject(ClienteStore).carregar();
  const fixture = TestBed.createComponent(SettingsDialogComponent);
  fixture.detectChanges();
  await esperar();
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const salvar = () =>
    [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Salvar')!;
  return { fixture, el, api, ref, comp: fixture.componentInstance as unknown as Acesso, salvar };
}

describe('SettingsDialogComponent', () => {
  // Primeiro do arquivo: monta o diálogo inteiro a frio (6 abas), lento com a suíte em paralelo.
  it('mostra o padrão do Go no formulário, na pré-visualização e na lista', async () => {
    const { el } = await montar();
    const previa = el.querySelector('[data-testid="previa-cabecalho"]')!.textContent;
    expect(previa).toContain('Timesheet');
    expect(previa).toContain('Fulano de Tal');
    expect(el.querySelector('[data-testid="posicao-cabecalho"]')!.textContent).toContain('B3:J6');
    expect(
      [...el.querySelectorAll<HTMLInputElement>('ts-list-editor .nome')].map((i) => i.value),
    ).toEqual(['ABC', 'XYZ']);
    expect(el.textContent).toContain('Ajuste (sem rótulo)');
  }, 15_000);

  it('salva cabeçalho, rótulos, logo e lista; atualiza o dashboard e fecha (RF11)', async () => {
    const { fixture, comp, api, ref, salvar } = await montar();
    comp.form.controls['colunaInicial'].setValue('C');
    comp.rotulosForm.controls['colaborador'].setValue('Nome');
    comp.projetos.set(['ABC']);
    comp.logo.set('data:image/png;base64,AAAA');
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('C3:K6');

    salvar().click();
    await vi.waitFor(() =>
      expect(ref.close).toHaveBeenCalledWith(expect.objectContaining({ colunaInicial: 'C' })),
    );

    // O colaborador é da aba Colaborador e grava antes do padrão (RN43).
    expect(api.salvarColaborador).toHaveBeenCalledWith({
      nome: 'Fulano de Tal',
      email: 'fulano@exemplo.test',
    });
    expect(api.salvarColaborador.mock.invocationCallOrder[0]).toBeLessThan(
      api.salvarPadrao.mock.invocationCallOrder[0],
    );
    const enviado = api.salvarPadrao.mock.calls[0][0] as ConfigPadrao;
    expect(enviado).not.toHaveProperty('colaborador');
    expect(enviado).toMatchObject({
      colunaInicial: 'C',
      logo: 'data:image/png;base64,AAAA',
      projetosSistemas: ['ABC'],
    });
    expect(enviado.rotulos.find((r) => r.chave === 'colaborador')?.valor).toBe('Nome');
    expect(TestBed.inject(PeriodStore).projetosSistemas()).toEqual(['ABC']);
    expect(api.painel).toHaveBeenCalledTimes(2); // jornada pode ter mudado: painel recalculado
  });

  it('aba Colaborador: nome vazio volta para ela sem salvar; recusa do Go fica nela (RF33)', async () => {
    const api = apiFalsa();
    api.colaborador.mockResolvedValue({ nome: '', email: '' });
    const { fixture, el, ref, salvar } = await montar(api);
    salvar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain(
        'Preencha o nome do colaborador',
      );
    });
    expect(el.querySelector('app-colaborador-form #form-colaborador')).not.toBeNull();
    expect(api.salvarColaborador).not.toHaveBeenCalled();
    expect(api.salvarPadrao).not.toHaveBeenCalled();

    const nome = el.querySelector<HTMLInputElement>('[formcontrolname="nome"]')!;
    nome.value = 'Beltrano';
    nome.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    expect(el.querySelector('[data-testid="previa-cabecalho"]')?.textContent).toContain('Beltrano');

    api.salvarColaborador.mockRejectedValueOnce(new Error('e-mail inválido'));
    salvar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('app-colaborador-form mat-error')?.textContent).toContain(
        'e-mail inválido',
      );
    });
    expect(api.salvarPadrao).not.toHaveBeenCalled();
    expect(ref.close).not.toHaveBeenCalled();
  });

  it('Como enviar por SMTP sem servidor: volta à aba Colaborador com o motivo (RF34)', async () => {
    const api = apiFalsa();
    api.envio.mockResolvedValue({
      modo: 'smtp',
      servidor: '',
      porta: 587,
      seguranca: 'starttls',
      usuario: '',
      senhaSalva: false,
    });
    const { fixture, el, salvar } = await montar(api);
    salvar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(
        el.querySelector('mat-dialog-content [role="alert"], .erro[role="alert"]'),
      ).not.toBeNull();
      expect(el.textContent).toContain('Informe o servidor SMTP.');
    });
    expect(api.salvarColaborador).not.toHaveBeenCalled();
    expect(api.salvarPadrao).not.toHaveBeenCalled();
  });

  it('dia de início do período vai para o Go e mostra o período que gera (RN28)', async () => {
    const { fixture, el, comp, api, salvar } = await montar();
    expect(el.textContent).toContain('De 16 a 15 do mês seguinte');
    comp.form.controls['diaInicio'].setValue(1);
    fixture.detectChanges();
    expect(el.textContent).toContain('Mês cheio');
    salvar().click();
    await vi.waitFor(() => expect(api.salvarPadrao).toHaveBeenCalled());
    expect((api.salvarPadrao.mock.calls[0][0] as ConfigPadrao).diaInicio).toBe(1);
  });

  it('modelo do nome: campos inseridos, prévia do Go e envio ao salvar (RN30)', async () => {
    const { fixture, el, api, salvar } = await montar();
    await vi.waitFor(() => expect(api.previaDoNome).toHaveBeenCalledWith(''));
    fixture.detectChanges();
    expect(el.querySelector('[data-testid="previa-nome"]')?.textContent).toContain(
      'timesheet-2026-10-16-ate-11-15',
    );

    const campo = el.querySelector<HTMLInputElement>('[data-testid="modelo-arquivo"]')!;
    campo.value = 'TS_';
    campo.dispatchEvent(new Event('input'));
    [...el.querySelectorAll<HTMLButtonElement>('.campos-modelo button')]
      .find((b) => b.textContent?.trim() === '{colaborador}')!
      .click();
    fixture.detectChanges();
    expect(campo.value).toBe('TS_{colaborador}');
    await vi.waitFor(() => expect(api.previaDoNome).toHaveBeenLastCalledWith('TS_{colaborador}'));
    fixture.detectChanges();
    expect(el.querySelector('[data-testid="previa-nome"]')?.textContent).toContain(
      'TS_{colaborador}.xlsx',
    );

    salvar().click();
    await vi.waitFor(() => expect(api.salvarPadrao).toHaveBeenCalled());
    expect((api.salvarPadrao.mock.calls[0][0] as ConfigPadrao).modeloArquivo).toBe(
      'TS_{colaborador}',
    );
  });

  it('modelo inválido mostra o motivo do Go no lugar da prévia', async () => {
    const api = apiFalsa();
    api.previaDoNome.mockImplementation(async (m: string) => {
      if (m.includes('{nada}')) {
        throw new Error('modelo do nome do arquivo inválido: campo desconhecido {nada}');
      }
      return 'ok.xlsx';
    });
    const { fixture, el } = await montar(api);
    const campo = el.querySelector<HTMLInputElement>('[data-testid="modelo-arquivo"]')!;
    campo.value = '{nada}';
    campo.dispatchEvent(new Event('input'));
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[data-testid="previa-nome-erro"]')?.textContent).toContain(
        'campo desconhecido',
      );
    });
  });

  it('exemploDePeriodo descreve o período pelo dia', () => {
    expect(exemploDePeriodo(1)).toBe('Mês cheio, do dia 1 ao último');
    expect(exemploDePeriodo(21)).toBe('De 21 a 20 do mês seguinte');
  });

  it('com vários clientes, diz de qual cliente é o padrão (RF21)', async () => {
    const api = apiFalsa();
    api.clientes.mockResolvedValue(
      clientes([
        { id: 1, nome: 'ABC', planilhas: 1 },
        { id: 2, nome: 'XYZ', planilhas: 0 },
      ]),
    );
    const { el } = await montar(api);
    expect(el.querySelector('[data-testid="cliente-configuracoes"]')?.textContent).toContain('ABC');
    expect(el.textContent).toContain(
      'Notificações, Sistema, Feriados e Destinatários valem para todos os clientes',
    );
  });

  it('com um cliente só, não fala de clientes', async () => {
    const { el } = await montar();
    expect(el.querySelector('[data-testid="cliente-configuracoes"]')).toBeNull();
  });

  it('mostra a recusa do Go e não fecha', async () => {
    const api = apiFalsa();
    api.salvarPadrao.mockRejectedValue(new Error('Projeto/Sistema repetido: "ABC" e "abc"'));
    const { fixture, el, ref, salvar } = await montar(api);
    salvar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('Projeto/Sistema repetido');
    });
    expect(ref.close).not.toHaveBeenCalled();
  });

  it('formulário inválido não chama o Go', async () => {
    const { fixture, el, comp, api, salvar } = await montar();
    comp.form.controls['perfil'].setValue('');
    comp.form.controls['jornada'].setValue('8h');
    salvar().click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(api.salvarPadrao).not.toHaveBeenCalled();
    expect(el.querySelector('[role="alert"]')?.textContent).toContain(
      'Corrija os campos destacados',
    );
  });

  it('recusa arquivo que não é imagem', async () => {
    const { fixture, el, comp } = await montar();
    const arquivo = new File(['texto'], 'logo.txt', { type: 'text/plain' });
    comp.escolherLogo({ target: { files: [arquivo], value: 'x' } } as unknown as Event);
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('não é uma imagem');
    });
    expect(comp.logo()).toBe('');
  });

  it('formato que o navegador não decodifica vira erro, sem trocar a logo', async () => {
    const { fixture, el, comp } = await montar();
    comp.escolherLogo({
      target: { files: [new File(['x'], 'a.tif', { type: 'image/tiff' })], value: 'x' },
    } as unknown as Event);
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain(
        'Formato de imagem não reconhecido',
      );
    });
    expect(comp.logo()).toBe('');
  });

  it('lê PNG como data URL', async () => {
    const { comp } = await montar();
    comp.escolherLogo({ target: { files: [PNG()], value: 'x' } } as unknown as Event);
    await vi.waitFor(() => expect(comp.logo()).toMatch(/^data:image\/png;base64,/));
  });

  it('Ctrl+V com imagem copiada vira a logo; texto colado segue para o campo', async () => {
    const { comp } = await montar();
    const texto = colar([{ kind: 'string', type: 'text/plain', getAsFile: () => null }]);
    expect(texto.defaultPrevented).toBe(false);
    expect(comp.logo()).toBe('');

    const imagem = colar([
      { kind: 'string', type: 'text/html', getAsFile: () => null },
      { kind: 'file', type: 'image/png', getAsFile: PNG },
    ]);
    expect(imagem.defaultPrevented).toBe(true);
    await vi.waitFor(() => expect(comp.logo()).toMatch(/^data:image\/png;base64,/));
  });

  it('amostra e cor digitada vão para a prévia e para o Go; cor inválida é recusada na tela', async () => {
    const { fixture, el, comp, api, salvar } = await montar();
    expect(el.querySelector('[data-testid="logo-fundo-valor"]')!.textContent).toContain('Sem cor');

    el.querySelector<HTMLButtonElement>('button[aria-label="Laranja #F58220"]')!.click();
    fixture.detectChanges();
    expect(comp.logoFundo()).toBe('#F58220');
    expect(
      el.querySelector('button[aria-label="Laranja #F58220"]')!.getAttribute('aria-pressed'),
    ).toBe('true');
    expect(el.querySelector<HTMLElement>('[data-testid="previa-logo"]')!.style.background).toBe(
      'rgb(245, 130, 32)',
    );

    const hex = el.querySelector<HTMLInputElement>('[data-testid="logo-fundo"]')!;
    hex.value = 'zzz';
    hex.dispatchEvent(new Event('change'));
    fixture.detectChanges();
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('use #RRGGBB');
    expect(comp.logoFundo()).toBe('#F58220');
    expect(hex.value).toBe('#F58220');

    hex.value = '0b1641';
    hex.dispatchEvent(new Event('change'));
    fixture.detectChanges();
    expect(comp.logoFundo()).toBe('#0B1641');
    expect(el.querySelector('[role="alert"]')).toBeNull();

    salvar().click();
    await vi.waitFor(() => expect(api.salvarPadrao).toHaveBeenCalled());
    expect((api.salvarPadrao.mock.calls[0][0] as ConfigPadrao).logoFundo).toBe('#0B1641');
  });

  it('corHex aceita com ou sem # e recusa o resto', () => {
    expect(corHex(' #f58220 ')).toBe('#F58220');
    expect(corHex('F58220')).toBe('#F58220');
    expect(corHex('#FFF')).toBeNull();
    expect(corHex('#F5822G')).toBeNull();
    expect(corHex('')).toBeNull();
  });

  it('cor do canto sem decodificador de imagem vira erro na tela', async () => {
    const { fixture, el, comp } = await montar(
      (() => {
        const api = apiFalsa();
        api.padrao.mockResolvedValue(configPadrao({ logo: 'data:image/png;base64,AAAA' }));
        return api;
      })(),
    );
    [...el.querySelectorAll('button')]
      .find((b) => b.textContent?.trim() === 'Cor do canto da logo')!
      .click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain(
        'Não foi possível ler a cor da logo',
      );
    });
    expect(comp.logoFundo()).toBe('');
  });

  it('Sem cor remove o fundo escolhido', async () => {
    const { fixture, el, comp } = await montar(
      (() => {
        const api = apiFalsa();
        api.padrao.mockResolvedValue(configPadrao({ logoFundo: '#0B1641' }));
        return api;
      })(),
    );
    expect(el.querySelector('[data-testid="logo-fundo-valor"]')!.textContent).toContain('#0B1641');
    [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Sem cor')!.click();
    fixture.detectChanges();
    expect(comp.logoFundo()).toBe('');
    expect(el.querySelector<HTMLElement>('[data-testid="previa-logo"]')!.style.background).toBe('');

    // Campo hexadecimal apagado também volta para sem cor.
    comp.definirFundo('#000000');
    const hex = el.querySelector<HTMLInputElement>('[data-testid="logo-fundo"]')!;
    hex.value = '  ';
    hex.dispatchEvent(new Event('change'));
    expect(comp.logoFundo()).toBe('');
  });

  it('nomeia colunas além do Z', () => {
    expect(letraDaColuna(0)).toBe('A');
    expect(letraDaColuna(25)).toBe('Z');
    expect(letraDaColuna(26)).toBe('AA');
    expect(letraDaColuna(33)).toBe('AH');
  });

  it('erro ao carregar aparece na tela', async () => {
    const api = apiFalsa();
    api.padrao.mockRejectedValue(new Error('banco fechado'));
    const { el } = await montar(api);
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('banco fechado');
  });

  it('aba Destinatários lista o cadastro do app; Salvar não grava destinatário (RF07, DT-24)', async () => {
    const api = apiFalsa();
    api.destinatarios.mockResolvedValue([
      {
        id: 1,
        nome: 'Ana',
        email: 'ana@exemplo.test',
        clientes: [{ clienteId: 1, principal: true }],
      },
    ]);
    const { fixture, el, ref, salvar } = await montar(api, { aba: 'destinatarios' });
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('app-destinatarios-form')?.textContent).toContain('ana@exemplo.test');
    });
    expect(el.querySelector('[data-testid="chip-cliente"]')?.textContent?.trim()).toBe(
      '★ Cliente 1',
    );
    salvar().click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());
    expect(api.salvarDestinatario).not.toHaveBeenCalled();
  });

  it('aberto na aba Notificações, salva o lembrete junto com o padrão (RF13)', async () => {
    const { fixture, el, api, ref, salvar } = await montar(apiFalsa(), { aba: 'notificacoes' });
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('app-notificacoes-form mat-radio-group')).not.toBeNull();
    });
    (el.querySelector('mat-radio-button[value="horario"] input') as HTMLInputElement).click();
    fixture.detectChanges();
    salvar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('horário do lembrete');
    });
    expect(api.salvarNotificacoes).not.toHaveBeenCalled();

    const horario = el.querySelector('[data-testid="lembrete-horario"]') as HTMLInputElement;
    horario.value = '08:15';
    horario.dispatchEvent(new Event('input'));
    salvar().click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());
    expect(api.salvarNotificacoes).toHaveBeenCalledWith(
      expect.objectContaining({ modo: 'horario', horario: '08:15' }),
    );
    expect(api.salvarPadrao).toHaveBeenCalled();
  });

  it('aba Sistema: modo logon trava Iniciar com o Windows e as abas salvam em ordem (RF17, RN11)', async () => {
    const api = apiFalsa();
    const ordem: string[] = [];
    api.salvarNotificacoes.mockImplementation(
      async (c) => (ordem.push('notificacoes'), { ...c, iniciarComSistema: true }),
    );
    api.salvarSistema.mockImplementation(async (c) => (ordem.push('sistema'), c));
    api.salvarPadrao.mockImplementation(async (c) => (ordem.push('padrao'), c));
    const { fixture, el, ref, salvar } = await montar(api, { aba: 'sistema' });
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[data-testid="iniciar-sistema"] button')).not.toBeNull();
    });
    expect(el.querySelector('[role=tab][aria-selected=true]')?.textContent).toContain('Sistema');

    const aba = (nome: string) =>
      [...el.querySelectorAll<HTMLElement>('[role=tab]')]
        .find((t) => t.textContent?.includes(nome))!
        .click();
    aba('Notificações');
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('mat-radio-button[value="logon"] input')).not.toBeNull();
    });
    (el.querySelector('mat-radio-button[value="logon"] input') as HTMLInputElement).click();
    aba('Sistema');
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[data-testid="iniciar-sistema"] button')).not.toBeNull();
    });
    const iniciar = el.querySelector('[data-testid="iniciar-sistema"] button') as HTMLButtonElement;
    expect(iniciar.disabled).toBe(true);
    expect(iniciar.getAttribute('aria-checked')).toBe('true');

    salvar().click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());
    expect(ordem).toEqual(['notificacoes', 'sistema', 'padrao']);
    expect(api.salvarSistema).toHaveBeenCalledWith(
      expect.objectContaining({ iniciarComSistema: true }),
    );
  });

  it('aba Jira: salva primeiro e, recusada, volta para ela sem salvar as outras (RF18)', async () => {
    const api = apiFalsa();
    const ordem: string[] = [];
    api.salvarJira.mockImplementationOnce(async () => {
      throw new Error('URL do Jira: use https://');
    });
    api.salvarPadrao.mockImplementation(async (c) => (ordem.push('padrao'), c));
    const { fixture, el, ref, salvar } = await montar(api, { aba: 'jira' });
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[data-testid="jira-url"]')).not.toBeNull();
    });
    expect(el.querySelector('[role=tab][aria-selected=true]')?.textContent).toContain('Jira');
    const digitar = (id: string, valor: string) => {
      const campo = el.querySelector(`[data-testid="${id}"]`) as HTMLInputElement;
      campo.value = valor;
      campo.dispatchEvent(new Event('input'));
    };
    digitar('jira-url', 'http://empresa.atlassian.net');
    digitar('jira-email', 'a@b.com');
    digitar('jira-token', 'segredo');
    [...el.querySelectorAll<HTMLElement>('[role=tab]')]
      .find((t) => t.textContent?.includes('Padrão'))!
      .click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    salvar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('use https://');
      expect(el.querySelector('[role=tab][aria-selected=true]')?.textContent).toContain('Jira');
    });
    expect(ordem).toEqual([]);
    expect(ref.close).not.toHaveBeenCalled();

    api.salvarJira.mockImplementation(
      async (c) => (ordem.push('jira'), { ...c, token: '', tokenSalvo: true }),
    );
    salvar().click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());
    expect(ordem).toEqual(['jira', 'padrao']);
    expect(api.salvarJira).toHaveBeenLastCalledWith(
      expect.objectContaining({
        url: 'http://empresa.atlassian.net',
        email: 'a@b.com',
        token: 'segredo',
      }),
    );
  });
});
