#!/usr/bin/env bash
# Read-only check of a host against the secrets standard.
# Prints file paths and key names only, never secret values.
#
# Usage: sudo ./check-secrets.sh [root ...]   (default root: /opt)
# Exit code: 0 = all pass, 1 = at least one FAIL.

set -u
roots=("$@")
[ ${#roots[@]} -eq 0 ] && roots=(/opt)

fails=0
warns=0
fail() { echo "FAIL  $*"; fails=$((fails + 1)); }
warn() { echo "WARN  $*"; warns=$((warns + 1)); }

secret_key='(PASS(WORD)?|SECRET|TOKEN|API_?KEY|PRIVATE_?KEY|JWT)'
prune=(-name node_modules -o -name .git -o -name data -o -name models -o -name volumes)

for root in "${roots[@]}"; do
  [ -d "$root" ] || { warn "$root does not exist"; continue; }

  # 1. Secret files and every backup (<file>.bak*): mode 600.
  while IFS= read -r -d '' f; do
    mode=$(stat -c '%a' "$f")
    [ "$mode" = "600" ] || fail "$f is mode $mode (want 600)"
  done < <(find "$root" \( "${prune[@]}" \) -prune -o -type f \
             \( -name '.env' -o -name '*.env' -o -name '*.bak*' \) -print0)

  # 2. Backups older than 7 days. The date in the name wins, since cp -p keeps the old mtime.
  cutoff=$(date -d '7 days ago' +%Y-%m-%d)
  while IFS= read -r -d '' f; do
    d=$(grep -oE 'bak-[0-9]{4}-[0-9]{2}-[0-9]{2}' <<<"$f" | head -1 | cut -c5-)
    if [ -n "$d" ]; then
      [[ "$d" < "$cutoff" ]] && warn "$f is older than 7 days (delete once the change is verified)"
    elif [ -n "$(find "$f" -mtime +7)" ]; then
      warn "$f is older than 7 days, and its name has no bak-YYYY-MM-DD date"
    fi
  done < <(find "$root" \( "${prune[@]}" \) -prune -o -type f -name '*.bak*' -print0)

  # 3. Compose files must reference secrets as ${VAR}, never as typed-in values.
  while IFS= read -r -d '' f; do
    grep -nE "^[[:space:]-]*[A-Z0-9_]*${secret_key}[A-Z0-9_]*[[:space:]]*[:=]" "$f" \
      | grep -vE '[:=][[:space:]]*["'"'"']?\$\{' \
      | grep -vE '[:=][[:space:]]*$' \
      | grep -viE '(_ENABLED|_FILE|_HEADER)[[:space:]]*[:=]|[:=][[:space:]]*["'"'"']?(true|false|yes|no)["'"'"']?[[:space:]]*$' \
      | while IFS= read -r line; do
          key=$(sed -E 's/^([0-9]+):[[:space:]-]*([A-Za-z0-9_]+).*/line \1: \2/' <<<"$line")
          echo "FAIL  $f $key has a literal value (move it to .env)"
        done
  done < <(find "$root" \( "${prune[@]}" \) -prune -o -type f \
             \( -name 'compose.yaml' -o -name 'compose.yml' -o -name 'docker-compose.y*ml' \) -print0)

  # 4. Git repos must not track .env files or backups.
  while IFS= read -r -d '' g; do
    repo=$(dirname "$g")
    tracked=$(git -C "$repo" ls-files 2>/dev/null | grep -E '(^|/)(\.env|[^/]*\.env)(\.bak.*)?$|\.bak' || true)
    if [ -n "$tracked" ]; then
      while IFS= read -r t; do fail "$repo tracks $t in git (git rm --cached it)"; done <<<"$tracked"
    fi
    if ls "$repo"/*/compose.y*ml "$repo"/compose.y*ml >/dev/null 2>&1; then
      git -C "$repo" check-ignore -q .env 2>/dev/null || warn "$repo/.gitignore does not ignore .env"
    fi
  done < <(find "$root" -maxdepth 3 -type d -name .git -print0)
done

# Step 3 runs in a subshell, so count its FAIL lines from a second pass.
compose_fails=$(for root in "${roots[@]}"; do
  [ -d "$root" ] && find "$root" \( "${prune[@]}" \) -prune -o -type f \
    \( -name 'compose.yaml' -o -name 'compose.yml' -o -name 'docker-compose.y*ml' \) \
    -exec grep -hE "^[[:space:]-]*[A-Z0-9_]*${secret_key}[A-Z0-9_]*[[:space:]]*[:=]" {} + 2>/dev/null \
    | grep -vE '[:=][[:space:]]*["'"'"']?\$\{' | grep -vE '[:=][[:space:]]*$' \
    | grep -viE '(_ENABLED|_FILE|_HEADER)[[:space:]]*[:=]|[:=][[:space:]]*["'"'"']?(true|false|yes|no)["'"'"']?[[:space:]]*$'
done | wc -l)
fails=$((fails + compose_fails))

echo "---"
echo "$(hostname): $fails fail, $warns warn"
[ "$fails" -eq 0 ]
