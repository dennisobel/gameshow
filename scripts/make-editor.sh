#!/usr/bin/env bash
# Creates the account that signs in to the back office, or gives an existing account
# the editor role. Run it on the machine that runs the stack.
#
#   ./scripts/make-editor.sh po@example.com "Pat Owner"
#       asks for a password, twice, without showing it
#   ./scripts/make-editor.sh po@example.com "Pat Owner" --generate
#       makes up a strong password and prints it ONCE, for you to pass on; they
#       should change it the first time they sign in (Account, in the back office)
#   EDITOR_PASSWORD='...' ./scripts/make-editor.sh po@example.com "Pat Owner"
#       takes the password from the environment, for scripts
#   ./scripts/make-editor.sh someone@example.com --no-password
#       an account that already exists keeps its password; only the role changes
#   ... --admin
#       gives the admin role instead of editor (they can do the same things today)
#
# The password is handed to the container through its environment, never on a
# command line, so it is not in a process list or a shell history. Running this on
# an existing account with a password REPLACES the password and signs that person
# out everywhere.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

# Git Bash on Windows rewrites an argument that looks like a Unix path ("/app/api")
# into a Windows one before Docker sees it. Elsewhere this does nothing.
export MSYS_NO_PATHCONV=1

die() { printf 'error: %s\n' "$*" >&2; exit 1; }

email=""
name=""
role="editor"
mode="prompt"   # prompt | generate | none | env
while [ $# -gt 0 ]; do
  case "$1" in
    --generate)    mode="generate" ;;
    --no-password) mode="none" ;;
    --admin)       role="admin" ;;
    -h|--help)     sed -n '2,19p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    -*)            die "unknown option $1" ;;
    *) if   [ -z "$email" ]; then email="$1"
       elif [ -z "$name" ];  then name="$1"
       else die "too many arguments"; fi ;;
  esac
  shift
done
[ -n "$email" ] || die "usage: $0 <email> [\"Display Name\"] [--generate | --no-password] [--admin]"

command -v docker >/dev/null 2>&1 || die "docker is not installed"
docker compose ps --status running --services 2>/dev/null | grep -qx api \
  || die "the stack is not running here. Start it first (make up, or ./scripts/deploy.sh)."

password=""
generated=0
if [ "$mode" = "prompt" ] && [ -n "${EDITOR_PASSWORD:-}" ]; then
  password="$EDITOR_PASSWORD"
else
  case "$mode" in
    generate)
      # No ambiguous characters (0/O, 1/l/I), so it can be read out over the phone.
      password="$(LC_ALL=C tr -dc 'A-HJ-NP-Za-km-z2-9' < /dev/urandom | head -c 20 || true)"
      [ "${#password}" -eq 20 ] || die "could not generate a password"
      generated=1
      ;;
    none) ;;
    prompt)
      [ -t 0 ] || die "no terminal to ask for a password on. Set EDITOR_PASSWORD, or use --generate or --no-password."
      read -r -s -p "Password for $email (at least 10 characters): " password; echo
      read -r -s -p "Again: " again; echo
      [ "$password" = "$again" ] || die "the two passwords differ. Nothing was changed."
      ;;
  esac
fi

EDITOR_PASSWORD="$password" docker compose exec -T -e EDITOR_PASSWORD api \
  /app/api -make-editor -email "$email" -name "$name" -role "$role"

if [ "$generated" = 1 ]; then
  printf '\nPassword: %s\n' "$password"
  printf 'This is the only time it is shown. Give it to them privately and ask them to change it\n'
  printf 'at first sign-in.\n'
fi
if [ -n "$password" ] || [ "$mode" = "none" ]; then
  printf '\nThey sign in at /admin/ on the game'"'"'s address.\n'
fi
