#!/usr/bin/env bash
# Yerel gelistirme icin .env olusturur ve JWT_SECRET uretir.
# Var olan .env dosyasina dokunmaz.
set -euo pipefail
cd "$(dirname "$0")/.."

if [ -f .env ]; then
  echo ".env zaten var, dokunulmadi."
  exit 0
fi

secret="$(openssl rand -base64 48 | tr -d '\n')"
sed "s|^JWT_SECRET=.*|JWT_SECRET=${secret}|" .env.example > .env
chmod 600 .env
echo ".env olusturuldu (JWT_SECRET uretildi)."
echo "ANTHROPIC_API_KEY'i elle doldurman gerekiyor."
