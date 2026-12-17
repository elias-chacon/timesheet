import { TestBed } from '@angular/core/testing';
import { MatDialog } from '@angular/material/dialog';
import { of } from 'rxjs';

import { Envio, TimesheetApi, envioVazio } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { EnvioAjudaComponent, EnvioFormComponent } from './envio-form';

type Api = ReturnType<typeof apiFalsa>;

async function montar(api: Api = apiFalsa(), confirma = true) {
  const abrir = vi.fn().mockReturnValue({ afterClosed: () => of(confirma) });
  TestBed.configureTestingModule({
    imports: [EnvioFormComponent],
    providers: [{ provide: TimesheetApi, useValue: api }],
  });
  TestBed.overrideProvider(MatDialog, { useValue: { open: abrir } });
  const fixture = TestBed.createComponent(EnvioFormComponent);
  fixture.detectChanges();
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const comp = fixture.componentInstance;
  const sel = <T extends Element = HTMLElement>(id: string) =>
    el.querySelector<T>(`[data-testid="${id}"]`);
  const digitar = (id: string, valor: string) => {
    const campo = sel<HTMLInputElement>(id)!;
    campo.value = valor;
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();
  };
  const escolherModo = (rotulo: string) => {
    const radio = [...el.querySelectorAll<HTMLInputElement>('input[type="radio"]')].find((r) =>
      r.closest('mat-radio-button')?.textContent?.includes(rotulo),
    )!;
    radio.click();
    fixture.detectChanges();
  };
  return { fixture, el, comp, api, abrir, sel, digitar, escolherModo };
}

/** Partes protegidas usadas pelo teste da troca de segurança. */
interface Interno {
  form: { controls: { seguranca: { setValue(v: string): void }; porta: { value: number } } };
  trocarSeguranca(): void;
}

const smtp: Envio = {
  modo: 'smtp',
  servidor: 'smtp.exemplo.test',
  porta: 587,
  seguranca: 'starttls',
  usuario: '',
  senhaSalva: true,
};

describe('EnvioFormComponent', () => {
  it('banco novo: cliente de e-mail do computador, com a dica do .eml e sem campos do SMTP (RN50)', async () => {
    const { el, sel, comp } = await montar();
    expect(sel('dica-cliente')?.textContent).toContain('novo Outlook');
    expect(sel('smtp-servidor')).toBeNull();
    expect(comp.problema()).toBe('');
    expect(el.textContent).toContain('Como enviar');
  });

  it('SMTP: exige o servidor, grava modo, servidor e senha nova; senha nunca volta (RF34)', async () => {
    const { fixture, comp, api, sel, digitar, escolherModo } = await montar();
    escolherModo('Servidor SMTP');
    expect(sel('smtp-servidor')).not.toBeNull();
    expect(comp.problema()).toBe('Informe o servidor SMTP.');

    digitar('smtp-servidor', 'smtp.exemplo.test');
    digitar('smtp-usuario', 'conta@exemplo.test');
    digitar('smtp-senha', 'segredo');
    expect(comp.problema()).toBe('');
    await comp.salvar();
    fixture.detectChanges();
    expect(api.salvarEnvio).toHaveBeenCalledWith(
      expect.objectContaining({
        modo: 'smtp',
        servidor: 'smtp.exemplo.test',
        porta: 587,
        usuario: 'conta@exemplo.test',
      }),
      'segredo',
    );
    expect(sel<HTMLInputElement>('smtp-senha')!.value).toBe('');
    expect(sel<HTMLInputElement>('smtp-senha')!.placeholder).toBe('Senha salva');

    digitar('smtp-porta', '0');
    expect(comp.problema()).toBe('Porta de 1 a 65535.');
  });

  it('trocar a segurança troca a porta usual (587 ↔ 465), sem mexer em porta própria', async () => {
    const api = apiFalsa();
    api.envio.mockResolvedValue({ ...smtp });
    const { fixture, comp, sel, digitar } = await montar(api);
    const interno = comp as unknown as Interno;
    const trocar = (valor: string) => {
      interno.form.controls.seguranca.setValue(valor);
      interno.trocarSeguranca();
      fixture.detectChanges();
    };
    trocar('tls');
    expect(interno.form.controls.porta.value).toBe(465);
    trocar('starttls');
    expect(interno.form.controls.porta.value).toBe(587);
    digitar('smtp-porta', '2525');
    trocar('tls');
    expect(Number(sel<HTMLInputElement>('smtp-porta')!.value)).toBe(2525);
  });

  it('Testar conexão manda o que está na tela e mostra o resultado; falha em vermelho', async () => {
    const api = apiFalsa();
    api.envio.mockResolvedValue({ ...smtp });
    const { fixture, sel, digitar } = await montar(api);
    digitar('smtp-senha', 'x');
    sel('smtp-testar')!.click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(sel('smtp-resultado')?.textContent).toContain('Conectado');
    });
    expect(api.testarSmtp).toHaveBeenCalledWith(
      expect.objectContaining({ servidor: 'smtp.exemplo.test', usuario: '' }),
      'x',
    );

    // Usuário vazio: vai o e-mail digitado na aba, mesmo antes de salvar.
    fixture.componentRef.setInput('emailColaborador', ' fulano@exemplo.test ');
    sel('smtp-testar')!.click();
    await vi.waitFor(() =>
      expect(api.testarSmtp).toHaveBeenLastCalledWith(
        expect.objectContaining({ usuario: 'fulano@exemplo.test' }),
        'x',
      ),
    );

    api.testarSmtp.mockRejectedValueOnce(new Error('Usuário ou senha inválidos'));
    sel('smtp-testar')!.click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(sel('smtp-resultado')?.textContent).toContain('Usuário ou senha inválidos');
    });
    expect(sel('smtp-resultado')!.classList).toContain('falha');
  });

  it('Remover senha confirma e apaga do cofre; cancelar não apaga; ajuda abre o modal', async () => {
    const api = apiFalsa();
    api.envio.mockResolvedValue({ ...smtp });
    api.removerSenhaSmtp.mockResolvedValue({ ...smtp, senhaSalva: false });
    const { fixture, sel, abrir } = await montar(api);
    sel('smtp-remover')!.click();
    await vi.waitFor(() => expect(api.removerSenhaSmtp).toHaveBeenCalled());
    fixture.detectChanges();
    expect(sel('smtp-remover')).toBeNull();

    sel('smtp-ajuda')!.click();
    expect(abrir).toHaveBeenLastCalledWith(EnvioAjudaComponent, expect.anything());
  });

  it('cancelar a remoção mantém a senha; erro ao carregar aparece', async () => {
    const api = apiFalsa();
    api.envio.mockResolvedValue({ ...smtp });
    const { fixture, sel } = await montar(api, false);
    sel('smtp-remover')!.click();
    await fixture.whenStable();
    expect(api.removerSenhaSmtp).not.toHaveBeenCalled();

    TestBed.resetTestingModule();
    const ruim = apiFalsa();
    ruim.envio.mockRejectedValue(new Error('cofre fechado'));
    const falha = await montar(ruim);
    await vi.waitFor(() => {
      falha.fixture.detectChanges();
      expect(falha.el.querySelector('[role="alert"]')?.textContent).toContain('cofre fechado');
    });
  });

  it('ajuda do SMTP: passos sem página nem botão de abrir (RF29)', () => {
    TestBed.configureTestingModule({
      imports: [EnvioAjudaComponent],
      providers: [{ provide: TimesheetApi, useValue: apiFalsa() }],
    });
    const fixture = TestBed.createComponent(EnvioAjudaComponent);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.textContent).toContain('senha de app');
    expect(el.querySelector('[data-testid="link-tokens"]')).toBeNull();
    expect(el.querySelector('[data-testid="abrir-pagina-tokens"]')).toBeNull();
  });

  it('envioVazio é o padrão do banco novo', () => {
    expect(envioVazio()).toEqual({
      modo: 'cliente',
      servidor: '',
      porta: 587,
      seguranca: 'starttls',
      usuario: '',
      senhaSalva: false,
    });
  });
});
