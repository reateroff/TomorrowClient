#!/usr/bin/env bash
set -u

binary="$(cd -- "$(dirname -- "$0")" && pwd -P)/TomorrowClient"
capability=cap_net_admin=ep

request_tun_access() {
  local setcap_cmd="" candidate result prompt
  for candidate in /usr/sbin/setcap /usr/bin/setcap /sbin/setcap; do
    if [[ -x "$candidate" ]]; then
      setcap_cmd="$candidate"
      break
    fi
  done
  if [[ -z "$setcap_cmd" ]]; then
    printf '%s\n' 'Для настройки TUN нужна команда setcap.' >&2
    return
  fi

  if [[ ! -t 0 ]] && command -v pkexec >/dev/null; then
    pkexec --disable-internal-agent "$setcap_cmd" "$capability" "$binary"
    result=$?
    # 126 means the user dismissed the dialog.
    if (( result != 127 )); then
      return
    fi
  fi

  if ! command -v sudo >/dev/null; then
    printf '%s\n' 'Для настройки TUN через терминал нужна команда sudo.' >&2
    return
  fi
  prompt='Пароль пользователя %p для настройки TUN в TomorrowClient: '
  if [[ -t 0 ]]; then
    sudo -p "$prompt" "$setcap_cmd" "$capability" "$binary"
  elif command -v kitty >/dev/null; then
    kitty --title 'TomorrowClient · доступ к TUN' \
      sudo -p "$prompt" "$setcap_cmd" "$capability" "$binary"
  elif command -v gnome-terminal >/dev/null; then
    gnome-terminal --wait --title='TomorrowClient · доступ к TUN' -- \
      sudo -p "$prompt" "$setcap_cmd" "$capability" "$binary"
  elif command -v xterm >/dev/null; then
    xterm -T 'TomorrowClient · доступ к TUN' -e \
      sudo -p "$prompt" "$setcap_cmd" "$capability" "$binary"
  else
    printf '%s\n' 'Откройте TomorrowClient из терминала, чтобы настроить доступ к TUN.' >&2
  fi
}

if (( EUID != 0 )) && [[ -x "$binary" && -c /dev/net/tun ]]; then
  if [[ "$(getcap "$binary" 2>/dev/null)" != "$binary $capability" ]]; then
    request_tun_access
  fi
fi

exec "$binary" "$@"
