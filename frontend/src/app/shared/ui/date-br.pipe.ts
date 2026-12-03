import { Pipe, PipeTransform } from '@angular/core';

/** AAAA-MM-DD → dd/MM/aaaa, sem fuso (a data vem do Go sem hora). */
export function dataBr(iso: string): string {
  const [ano, mes, dia] = iso.split('-');
  return ano && mes && dia ? `${dia}/${mes}/${ano}` : iso;
}

@Pipe({ name: 'dateBr' })
export class DateBrPipe implements PipeTransform {
  transform(iso: string | null | undefined): string {
    return iso ? dataBr(iso) : '';
  }
}
