package main

import "sync/atomic"

// MOVIMENTO DO SISTEMA
//
// Animação que não é resposta a um gesto — a onda que passa pela malha de
// hexágonos do Painel — só roda se o sistema não pediu menos movimento:
// quem desliga as animações no desktop (acessibilidade, enjoo de movimento
// ou só gosto) não deve ver o fundo do app se mexendo. As transições de
// hover (anima.go) ficam de fora: são curtas e respondem ao mouse.
//
// A preferência é lida uma vez, em segundo plano, logo na partida
// (movimentoDoSistema, por plataforma). Até a resposta chegar vale
// "ligado", e o primeiro quadro não espera por ela.
var movimentoLigado atomic.Bool

func init() { movimentoLigado.Store(true) }

func lerPreferenciaMovimento() {
	go func() { movimentoLigado.Store(movimentoDoSistema()) }()
}
