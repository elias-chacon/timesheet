import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialog, MatDialogRef } from '@angular/material/dialog';
import { of } from 'rxjs';

import { Destinatario, TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { DestinatarioFormDialogComponent } from './destinatario-form-dialog';
import { DestinatariosDialogComponent } from './destinatarios-dialog';

const ana: Destinatario = { id: 1, nome: 'Ana', email: 'ana@empresa.com', principal: true };
const bruno: Destinatario = { id: 2, nome: 'Bruno', email: 'bruno@empresa.com', principal: false };

const botao = (el: HTMLElement, texto: string) =>
  [...el.querySelectorAll('button')].find(
    (b) => b.textContent?.trim() === texto || b.getAttribute('aria-label') === texto,
  )!;

describe('DestinatarioFormDialogComponent', () => {
  async function montar(dados: Destinatario | null, api = apiFalsa()) {
    const ref = { close: vi.fn() };
    TestBed.configureTestingModule({
      imports: [DestinatarioFormDialogComponent],
      providers: [
        { provide: TimesheetApi, useValue: api },
        { provide: MatDialogRef, useValue: ref },
        { provide: MAT_DIALOG_DATA, useValue: dados },
      ],
    });
    const fixture = TestBed.createComponent(DestinatarioFormDialogComponent);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const campo = (nome: string) =>
      el.querySelector<HTMLInputElement>(
        `[formcontrolname="${nome}"] input, input[formcontrolname="${nome}"]`,
      )!;
    const preencher = (nome: string, valor: string) => {
      campo(nome).value = valor;
      campo(nome).dispatchEvent(new Event('input'));
    };
    return { fixture, el, api, ref, campo, preencher };
  }

  it('insere com id 0 e fecha com o gravado (RF08)', async () => {
    const { fixture, el, api, ref, preencher } = await montar(null);
    expect(el.textContent).toContain('Novo destinatário');
    preencher('nome', 'Carla');
    preencher('email', 'carla@empresa.com');
    el.querySelector<HTMLElement>('mat-checkbox input')!.click();
    fixture.detectChanges();
    botao(el, 'Salvar').click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());
    expect(api.salvarDestinatario).toHaveBeenCalledWith({
      id: 0,
      nome: 'Carla',
      email: 'carla@empresa.com',
      principal: true,
    });
    expect(ref.close.mock.calls[0][0]).toMatchObject({ id: 99, nome: 'Carla' });
  });

  it('edita mantendo o id', async () => {
    const { el, api, ref, campo } = await montar(bruno);
    expect(el.textContent).toContain('Editar destinatário');
    expect(campo('email').value).toBe('bruno@empresa.com');
    botao(el, 'Salvar').click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());
    expect(api.salvarDestinatario).toHaveBeenCalledWith(bruno);
  });

  it('campos vazios não chamam o Go', async () => {
    const { fixture, el, api } = await montar(null);
    botao(el, 'Salvar').click();
    await fixture.whenStable();
    expect(api.salvarDestinatario).not.toHaveBeenCalled();
  });

  it('recusa de e-mail do Go aparece no campo; outra recusa, no alerta', async () => {
    const api = apiFalsa();
    api.salvarDestinatario.mockRejectedValueOnce(new Error('e-mail já cadastrado'));
    const { fixture, el, ref, preencher } = await montar(null, api);
    preencher('nome', 'Carla');
    preencher('email', 'ana@empresa.com');
    botao(el, 'Salvar').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('mat-error')?.textContent).toContain('e-mail já cadastrado');
    });
    expect(ref.close).not.toHaveBeenCalled();

    api.salvarDestinatario.mockRejectedValueOnce(new Error('banco fechado'));
    preencher('email', 'carla@empresa.com');
    botao(el, 'Salvar').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('banco fechado');
    });
  });
});

describe('DestinatariosDialogComponent', () => {
  async function montar(lista: Destinatario[], respostas: unknown[] = []) {
    const api = apiFalsa();
    api.destinatarios.mockResolvedValue(lista);
    const abrir = vi.fn((_componente: unknown, _config?: unknown) => ({
      afterClosed: () => of(respostas.shift()),
    }));
    TestBed.configureTestingModule({
      imports: [DestinatariosDialogComponent],
      providers: [{ provide: TimesheetApi, useValue: api }],
    });
    TestBed.overrideProvider(MatDialog, { useValue: { open: abrir } });
    const fixture = TestBed.createComponent(DestinatariosDialogComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(api.destinatarios).toHaveBeenCalled());
    await fixture.whenStable();
    fixture.detectChanges();
    return { fixture, el: fixture.nativeElement as HTMLElement, api, abrir };
  }

  it('lista nome, e-mail e principal com o total (RF07)', async () => {
    const { el } = await montar([ana, bruno]);
    const linhas = [...el.querySelectorAll('tr.mat-mdc-row')].map((r) => r.textContent);
    expect(linhas[0]).toContain('Ana');
    expect(linhas[0]).toContain('Principal');
    expect(linhas[1]).toContain('bruno@empresa.com');
    expect(el.textContent).toContain('2 destinatários');
    expect(el.querySelector('[data-testid="sem-principal"]')).toBeNull();
  });

  it('sem nenhum principal mostra o aviso da RN07', async () => {
    const { el } = await montar([bruno]);
    expect(el.querySelector('[data-testid="sem-principal"]')?.textContent).toContain(
      'Nenhum destinatário principal',
    );
    expect(el.textContent).toContain('1 destinatário');
  });

  it('lista vazia mostra o estado vazio; inserir abre o formulário e recarrega', async () => {
    const { fixture, el, api, abrir } = await montar([], [{ ...ana }]);
    expect(el.textContent).toContain('Nenhum destinatário');
    api.destinatarios.mockResolvedValue([ana]);
    botao(el, 'Inserir novo').click();
    await vi.waitFor(() => expect(api.destinatarios).toHaveBeenCalledTimes(2));
    expect(abrir.mock.calls[0][0]).toBe(DestinatarioFormDialogComponent);
    expect(abrir.mock.calls[0][1]).toMatchObject({ data: null });
    fixture.detectChanges();
    expect(el.textContent).toContain('ana@empresa.com');
  });

  it('editar passa a linha; formulário cancelado não recarrega', async () => {
    const { el, api, abrir } = await montar([ana], [undefined]);
    botao(el, 'Editar Ana').click();
    await vi.waitFor(() => expect(abrir).toHaveBeenCalled());
    expect(abrir.mock.calls[0][1]).toMatchObject({ data: ana });
    expect(api.destinatarios).toHaveBeenCalledTimes(1);
  });

  it('excluir pede confirmação; confirmado, exclui e recarrega', async () => {
    const { fixture, el, api, abrir } = await montar([ana, bruno], [false, true]);
    botao(el, 'Excluir Bruno').click();
    await vi.waitFor(() => expect(abrir).toHaveBeenCalledTimes(1));
    expect(api.excluirDestinatario).not.toHaveBeenCalled();

    botao(el, 'Excluir Bruno').click();
    await vi.waitFor(() => expect(api.excluirDestinatario).toHaveBeenCalledWith(2));
    expect(api.destinatarios).toHaveBeenCalledTimes(2);

    api.excluirDestinatario.mockRejectedValueOnce(new Error('registro não encontrado'));
    abrir.mockReturnValueOnce({ afterClosed: () => of(true) });
    botao(el, 'Excluir Ana').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('registro não encontrado');
    });
  });
});
