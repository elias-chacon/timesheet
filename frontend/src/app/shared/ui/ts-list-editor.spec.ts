import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { TsListEditorComponent } from './ts-list-editor';

@Component({
  imports: [TsListEditorComponent],
  template: `<ts-list-editor [(itens)]="itens" rotuloNovo="Novo" [maximo]="10" />`,
})
class Hospede {
  readonly itens = signal(['ABC', 'XYZ']);
}

function montar() {
  const fixture = TestBed.createComponent(Hospede);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const nomes = () => [...el.querySelectorAll<HTMLInputElement>('.nome')].map((i) => i.value);
  const botao = (rotulo: string) =>
    el.querySelector<HTMLButtonElement>(`button[aria-label="${rotulo}"]`)!;
  const digitarNovo = (texto: string) => {
    const campo = el.querySelector<HTMLInputElement>('[data-testid="novo-item"]')!;
    campo.value = texto;
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    return campo;
  };
  return { fixture, el, nomes, botao, digitarNovo, host: fixture.componentInstance };
}

describe('TsListEditorComponent', () => {
  it('inclui com Enter ou Adicionar e recusa repetido', () => {
    const { fixture, el, nomes, digitarNovo, host } = montar();
    const campo = digitarNovo('  Novo 1 ');
    campo.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    fixture.detectChanges();
    expect(host.itens()).toEqual(['ABC', 'XYZ', 'Novo 1']);
    expect(nomes()).toEqual(['ABC', 'XYZ', 'Novo 1']);

    digitarNovo('abc');
    const adicionar = [...el.querySelectorAll('button')].find(
      (b) => b.textContent?.trim() === 'Adicionar',
    )!;
    expect(adicionar.disabled).toBe(true);
    expect(el.textContent).toContain('Já está na lista');
  });

  it('renomeia, volta o nome se ficar vazio ou repetido, muda a ordem e remove', () => {
    const { fixture, el, nomes, botao, host } = montar();
    const campos = () => [...el.querySelectorAll<HTMLInputElement>('.nome')];

    campos()[0].value = ' ABD ';
    campos()[0].dispatchEvent(new Event('change'));
    expect(host.itens()).toEqual(['ABD', 'XYZ']);

    campos()[0].value = ' ';
    campos()[0].dispatchEvent(new Event('change'));
    expect(campos()[0].value).toBe('ABD');
    campos()[1].value = 'abd';
    campos()[1].dispatchEvent(new Event('change'));
    expect(campos()[1].value).toBe('XYZ');
    fixture.detectChanges();

    botao('Descer ABD').click();
    fixture.detectChanges();
    expect(nomes()).toEqual(['XYZ', 'ABD']);
    expect(botao('Subir XYZ').disabled).toBe(true);
    expect(botao('Descer ABD').disabled).toBe(true);

    botao('Remover XYZ').click();
    fixture.detectChanges();
    botao('Remover ABD').click();
    fixture.detectChanges();
    expect(host.itens()).toEqual([]);
    expect(el.textContent).toContain('Nenhum item.');
  });
});
