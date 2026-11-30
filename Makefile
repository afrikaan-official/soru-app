SHELL := /bin/bash
COMPOSE := docker compose

.PHONY: help env db up down reset logs psql run build vet test

help:
	echo "env     - .env dosyasini olustur (JWT_SECRET uretir)"
	echo "db      - sadece Postgres'i ayaga kaldir"
	echo "up      - db + api birlikte (imaj derler)"
	echo "down    - durdur"
	echo "reset   - veritabanini SIFIRDAN kur (TUM VERI SILINIR)"
	echo "logs    - loglari izle"
	echo "psql    - veritabanina baglan"
	echo "run     - API'yi yerelde calistir (db compose'da olmali)"
	echo "build   - derle"
	echo "vet     - statik analiz"
	echo "test    - testleri kostur"

env:
	bash scripts/dev-env.sh

db:
	$(COMPOSE) up -d db

up:
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down

reset:
	$(COMPOSE) down --volumes
	$(COMPOSE) up -d db

logs:
	$(COMPOSE) logs -f

psql:
	$(COMPOSE) exec db psql -U soruapp -d soruapp

run:
	set -a; source .env; set +a; cd api; go run ./cmd/api

build:
	cd api && go build ./...

vet:
	cd api && go vet ./...

test:
	cd api && go test ./...
