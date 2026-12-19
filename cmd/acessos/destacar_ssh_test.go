package main

import (
	"testing"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

type dlgVazio struct{}

func (dlgVazio) Titulo() string { return "" }
func (dlgVazio) Corpo(gtx layout.Context, _ *material.Theme) layout.Dimensions {
	return layout.Dimensions{}
}
func (dlgVazio) Largura() unit.Dp { return 100 }

// Diálogo aberto por uma aba destacada é da janela dela: a principal não o
// desenha, a destacada sim; e se a destacada fechar com ele aberto, ele
// volta para a principal (senão ficaria aberto e invisível, prendendo o
// teclado de todas as abas).
func TestDialogoTemDono(t *testing.T) {
	t.Cleanup(fecharDialogo)
	destacada := new(app.Window)

	abrirDialogoEm(destacada, dlgVazio{})
	if dialogoDa(nil) != nil || dialogoDa(destacada) == nil || !temDialogo() {
		t.Fatal("diálogo da destacada desenhado na janela errada")
	}
	devolverDialogo(destacada)
	if dialogoDa(nil) == nil || dialogoDa(destacada) != nil {
		t.Fatal("fechar a destacada não devolveu o diálogo à principal")
	}

	// a janela principal, passada como dono, é a principal
	antiga := janelaPrincipal
	t.Cleanup(func() { janelaPrincipal = antiga })
	janelaPrincipal = new(app.Window)
	abrirDialogoEm(janelaPrincipal, dlgVazio{})
	if dialogoDa(nil) == nil {
		t.Fatal("diálogo com dono = janela principal não ficou na principal")
	}
	abrirDialogo(dlgVazio{})
	if dialogoDa(nil) == nil {
		t.Fatal("abrirDialogo sem dono não ficou na principal")
	}
}

// SSH e SFTP agora se destacam: trocam de janela e de tema, e até a troca
// valem os do nascimento.
func TestSSHESFTPTrocamDeJanela(t *testing.T) {
	th0, th1 := material.NewTheme(), material.NewTheme()
	w0, w1 := new(app.Window), new(app.Window)

	s := &sshTab{th: th0, w: w0}
	var _ abaDestacavel = s
	if s.janela() != w0 || s.temaDaJanela() != th0 {
		t.Fatal("ssh: antes da troca valem os do nascimento")
	}
	s.TrocarJanela(w1, th1)
	if s.janela() != w1 || s.temaDaJanela() != th1 {
		t.Fatal("ssh: a troca não pegou")
	}

	f := &sftpTab{th: th0, w: w0}
	var _ abaDestacavel = f
	f.TrocarJanela(w1, th1)
	if f.janela() != w1 || f.temaDaJanela() != th1 {
		t.Fatal("sftp: a troca não pegou")
	}
	v := &vncTab{w: w0}
	var _ abaDestacavel = v
	if v.janela() != w0 {
		t.Fatal("vnc: antes da troca vale a do nascimento")
	}
	v.jan.Store(w1) // TrocarJanela pede quadro à janela, que aqui não existe
	v.tha.Store(th1)
	if v.janela() != w1 || v.temaDaJanela() != th1 || !ehTelaRemota(v) {
		t.Fatal("vnc: a troca não pegou, ou deixou de ser tela remota")
	}
	if ehTelaRemota(s) || ehTelaRemota(f) {
		t.Fatal("terminal e SFTP destacam em janela normal, não em tela cheia")
	}
}
