#!/bin/sh
# A bateria inteira, do jeito que o CI roda (.github/workflows/testes.yml):
# formatação, os testes do app e os do vt10x, que é módulo à parte.
# Sem go.work (GOWORK=off) e sem vendor/ (-mod=mod): é o que existe num
# clone limpo. Aqui na máquina também serve, de dentro do repositório.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off GOFLAGS=-mod=mod

go version
sem_formato=$(gofmt -l cmd internal)
if [ -n "$sem_formato" ]; then
	echo "fora do gofmt:"
	echo "$sem_formato"
	exit 1
fi
go test -count=1 ./...
cd third_party/vt10x
go test -count=1 ./...
