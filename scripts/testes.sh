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
# -v para saber o que foi PULADO: os testes com servidor local (sshd, o
# servidor RDP de exemplo, nano) se pulam quando falta a ferramenta, e um
# CI que pulasse todos passaria verde sem testar nada. Os AoVivo (host de
# verdade, por variável de ambiente) ficam fora da lista: esses se pulam
# sempre aqui.
log=$(mktemp)
trap 'rm -f "$log"' EXIT
if ! go test -count=1 -v ./... >"$log" 2>&1; then
	grep -v -E '^(=== |    --- PASS|--- PASS)' "$log"
	exit 1
fi
grep -E '^(ok|FAIL)' "$log"
pulados=$(grep -E -- '--- SKIP' "$log" | grep -v AoVivo || true)
if [ -n "$pulados" ]; then
	echo "pulados:"
	echo "$pulados"
fi
cd third_party/vt10x
go test -count=1 ./...
