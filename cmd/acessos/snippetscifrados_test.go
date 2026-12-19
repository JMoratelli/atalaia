package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"acessos-go/internal/cofre"
	"acessos-go/internal/massa/model"
	"acessos-go/internal/massa/snippets"
)

type escritaFechavel struct{ bytes.Buffer }

func (*escritaFechavel) Close() error { return nil }

// Snippet cifrado: gravado selado pelo cofre, nunca em claro no arquivo;
// a biblioteca abre de volta para editar; a lista e o filtro não mostram
// o conteúdo; a execução em massa não oferece; e o clique no painel do
// terminal digita o texto aberto na sessão.
func TestSnippetCifrado(t *testing.T) {
	const segredo = " s3nh@ do sudo "
	c, _, err := cofre.Criar("mestra de teste")
	if err != nil {
		t.Fatal(err)
	}
	antigo, antigoINI, antigoPedir := cofreAberto, caminhoINI, pedirCofreApp
	t.Cleanup(func() { cofreAberto, caminhoINI, pedirCofreApp = antigo, antigoINI, antigoPedir })
	cofreAberto, pedirCofreApp = c, nil
	caminhoINI = filepath.Join(t.TempDir(), "conexoes.ini")
	p := caminhoSnippets(caminhoINI)

	d := &dlgSnippets{caminho: p, sel: -1}
	d.recarregar() // cria o arquivo de exemplo
	d.descricao.SetText("Senha sudo do PDV")
	d.comando.SetText(segredo)
	d.usaCifra = true
	d.salvar()
	if d.erro != "" {
		t.Fatal(d.erro)
	}
	bruto, _ := os.ReadFile(p)
	if strings.Contains(string(bruto), strings.TrimSpace(segredo)) {
		t.Fatalf("segredo em claro no arquivo:\n%s", bruto)
	}

	todos, _ := snippets.CarregarSnippets(p)
	var s model.Snippet
	for _, x := range todos {
		if x.Descricao == "Senha sudo do PDV" {
			s = x
		}
	}
	if !snippetCifrado(s) {
		t.Fatalf("não foi cifrado: %q", s.Comando)
	}
	if got, err := textoDoSnippet(s); err != nil || got != segredo {
		t.Fatalf("abrir: %q, %v (espaços do segredo têm de voltar)", got, err)
	}
	if strings.Contains(previaSnippet(s), "s3nh") || casaFiltro(s, "s3nh") {
		t.Error("lista ou filtro expõem o conteúdo")
	}
	if !casaFiltro(s, "sudo do pdv") {
		t.Error("filtro pela descrição deixou de achar")
	}
	if len(semCifrados(todos)) != len(todos)-1 {
		t.Error("execução em massa ofereceria o cifrado")
	}

	// biblioteca: escolher devolve o texto aberto para o editor, mascarado
	d.recarregar()
	for i := range d.snips {
		if d.snips[i].ID == s.ID {
			d.escolher(i)
		}
	}
	if d.comando.Text() != segredo || !d.usaCifra {
		t.Fatalf("escolher: %q cifrado=%v", d.comando.Text(), d.usaCifra)
	}

	// terminal: o clique digita o texto aberto, sem Enter
	var saida escritaFechavel
	tab := &sshTab{entrada: &saida}
	tab.inserirSnippet(s)
	if saida.String() != segredo {
		t.Fatalf("digitou %q", saida.String())
	}

	// cofre trancado: não digita nada e avisa sem o conteúdo
	cofreAberto = nil
	if _, err := textoDoSnippet(s); !errors.Is(err, errCofreTrancado) {
		t.Fatalf("trancado: %v", err)
	}
	saida.Reset()
	pedir := pedirCofreApp
	pedirCofreApp = nil // sem a janela do app: cai no aviso de erro
	defer func() { pedirCofreApp = pedir }()
	tab.inserirSnippet(s)
	avisosMu.Lock()
	var avisou []string
	for _, a := range avisos {
		avisou = append(avisou, a.texto)
	}
	avisosMu.Unlock()
	if saida.Len() != 0 || len(avisou) == 0 || strings.Contains(strings.Join(avisou, "|"), "s3nh") {
		t.Fatalf("trancado digitou %q / avisou %q", saida.String(), avisou)
	}
}

// Id de snippet novo não repete o de outro: "Senha PDV" e "senha pdv"
// dariam a mesma seção [senha_pdv].
func TestIDLivreDesempata(t *testing.T) {
	todos := []model.Snippet{{ID: "senha_pdv"}, {ID: "senha_pdv_2"}}
	if got := idLivre("senha_pdv", todos); got != "senha_pdv_3" {
		t.Fatalf("idLivre: %q", got)
	}
	if got := idLivre("outro", todos); got != "outro" {
		t.Fatalf("idLivre sem colisão: %q", got)
	}
}
