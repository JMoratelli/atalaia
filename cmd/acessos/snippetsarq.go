package main

import (
	"errors"
	"path/filepath"
	"strings"

	"acessos-go/internal/cofre"
	"acessos-go/internal/massa/model"
	"acessos-go/internal/massa/snippets"
)

// snippetsDoArquivo lê o snippets.ini. O formato é o mesmo do comandos.ini
// do Mass SSH Executer (descricao/plataforma/root/ignorar_exit/comando),
// então o leitor portado serve para os dois arquivos sem tradução.
func snippetsDoArquivo(caminho string) ([]model.Snippet, error) {
	return snippets.CarregarSnippets(caminho)
}

// caminhoSnippets acha o snippets.ini ao lado do conexoes.ini — é onde o
// app original guarda, e os dois têm que ler o MESMO arquivo.
func caminhoSnippets(iniConexoes string) string {
	if iniConexoes == "" {
		return "snippets.ini"
	}
	return filepath.Join(filepath.Dir(iniConexoes), "snippets.ini")
}

// Snippet CIFRADO: o comando vai para o snippets.ini selado pelo mesmo
// cofre das senhas das conexões ("enc:v1:…", ver internal/cofre). É para
// guardar, por exemplo, a senha do sudo de uma máquina e digitá-la com um
// clique no painel do terminal. Não há campo novo no arquivo: o prefixo já
// diz que está cifrado, como no conexoes.ini, e o app antigo, que lê o
// mesmo arquivo, só enxerga o texto selado.
//
// O conteúdo aberto só existe em dois lugares: no editor da biblioteca
// (mascarado) e no que é digitado na sessão. Nunca em lista, filtro,
// clipboard ou registro.

func snippetCifrado(s model.Snippet) bool { return cofre.Cifrado(s.Comando) }

// previaSnippet é a linha que as listas mostram embaixo da descrição.
func previaSnippet(s model.Snippet) string {
	if snippetCifrado(s) {
		return "•••••• cifrado"
	}
	return primeiraLinha(s.Comando)
}

// casaFiltro procura na descrição e no comando; no cifrado, só na
// descrição (procurar no texto selado acharia letras ao acaso).
func casaFiltro(s model.Snippet, termo string) bool {
	if termo == "" || strings.Contains(strings.ToLower(s.Descricao), termo) {
		return true
	}
	return !snippetCifrado(s) && strings.Contains(strings.ToLower(s.Comando), termo)
}

var errCofreTrancado = errors.New("cofre trancado")

// textoDoSnippet devolve o que digitar: o comando como está ou, se for
// cifrado, aberto pelo cofre. Com o cofre trancado devolve
// errCofreTrancado — quem chama pede a senha mestra e tenta de novo.
func textoDoSnippet(s model.Snippet) (string, error) {
	if !snippetCifrado(s) {
		return s.Comando, nil
	}
	if cofreAberto == nil {
		return "", errCofreTrancado
	}
	return cofreAberto.Decifrar(s.Comando)
}

// snippetAtual relê o snippet do arquivo pelo id e pela descrição. A
// lista do terminal é lida quando o painel abre, e um cifrado pode ter
// sido recifrado pela troca da senha mestra depois disso. A descrição
// entra na conta porque um arquivo editado à mão pode repetir o [id], e
// digitar a senha de OUTRO snippet é pior que não achar: aí fica o que a
// lista já tinha.
func snippetAtual(caminho string, s model.Snippet) model.Snippet {
	todos, err := snippetsDoArquivo(caminho)
	if err != nil {
		return s
	}
	for _, n := range todos {
		if n.ID == s.ID && n.Descricao == s.Descricao {
			return n
		}
	}
	return s
}

// semCifrados tira os cifrados da lista da execução em massa: lá o
// snippet vira COMANDO, rodado em várias máquinas e anotado no registro.
// Um cifrado é segredo para digitar num prompt (a senha do sudo); rodá-lo
// mandaria a senha para o shell e para o log de cada máquina.
func semCifrados(todos []model.Snippet) []model.Snippet {
	var out []model.Snippet
	for _, s := range todos {
		if !snippetCifrado(s) {
			out = append(out, s)
		}
	}
	return out
}

// pedirCofreApp abre o pedido da senha mestra na janela principal e roda
// `depois` quando o cofre abrir. Quem preenche é o main, que tem o
// inventário em mãos; nil só nos testes.
var pedirCofreApp func(depois func())
