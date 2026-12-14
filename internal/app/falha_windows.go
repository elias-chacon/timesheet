package app

import "golang.org/x/sys/windows"

// AvisarFalha mostra a mensagem numa caixa do Windows: o executável não tem
// console (-H windowsgui), então o log de erro não aparece para ninguém.
func AvisarFalha(mensagem string) {
	texto, err1 := windows.UTF16PtrFromString(mensagem)
	titulo, err2 := windows.UTF16PtrFromString("Timesheet")
	if err1 != nil || err2 != nil {
		return
	}
	windows.MessageBox(0, texto, titulo, windows.MB_OK|windows.MB_ICONERROR)
}
