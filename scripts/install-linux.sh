#!/usr/bin/env bash
set -euo pipefail

if (( EUID == 0 )); then
  printf '%s\n' 'Запустите установку от своего пользователя.' >&2
  exit 1
fi

project_dir=$(cd -- "$(dirname -- "$0")/.." && pwd -P)
binary=${1:-}
if [[ ! -f "$binary" || ! -x "$binary" ]]; then
  printf 'Укажите путь к собранному исполняемому файлу TomorrowClient.\n' >&2
  exit 1
fi

install_dir="$HOME/.local/lib/tomorrowclient"
data_dir="${XDG_DATA_HOME:-$HOME/.local/share}"
desktop_dir="$data_dir/applications"
desktop_id=io.github.reateroff.TomorrowClient
launcher="$install_dir/launch"
icon="$install_dir/tomorrowclient.png"
if [[ "$launcher" == *$'\n'* || "$launcher" == *$'\r'* || "$launcher" == *=* ]]; then
  printf '%s\n' 'Путь установки нельзя использовать в меню приложений.' >&2
  exit 1
fi
install -d -m 0700 -- "$install_dir"
mkdir -p "$desktop_dir"

if ! cmp -s -- "$binary" "$install_dir/TomorrowClient"; then
  temporary_binary=$(mktemp "$install_dir/.TomorrowClient-XXXXXX")
  trap 'rm -f -- "$temporary_binary"' EXIT
  install -m 0700 -- "$binary" "$temporary_binary"
  mv -fT -- "$temporary_binary" "$install_dir/TomorrowClient"
  trap - EXIT
fi
install -m 0755 -- "$project_dir/scripts/launch-linux.sh" "$launcher"
install -m 0644 -- "$project_dir/build/appicon.png" "$icon"

# Desktop entries have their own escaping, independent of shell quoting.
exec_path=$(printf '%s' "$launcher" | sed -e 's/\\/\\\\\\\\/g' -e 's/["$\x60]/\\\\&/g' -e 's/%/%%/g')
icon_path=$(printf '%s' "$icon" | sed -e 's/\\/\\\\/g')
desktop_file=$(mktemp "$desktop_dir/.$desktop_id-XXXXXX")
trap 'rm -f -- "$desktop_file"' EXIT
cat > "$desktop_file" <<EOF
[Desktop Entry]
Type=Application
Name=TomorrowClient
GenericName=VPN Client
GenericName[ru]=VPN-клиент
Exec=/usr/bin/env bash "$exec_path"
Icon=$icon_path
Terminal=false
Categories=Network;
Keywords=Tomorrow;VPN;Proxy;Xray;
StartupWMClass=TomorrowClient
EOF
chmod 0644 "$desktop_file"
mv -fT -- "$desktop_file" "$desktop_dir/$desktop_id.desktop"

if command -v update-desktop-database >/dev/null; then
  update-desktop-database "$desktop_dir"
fi
printf '%s\n' "$desktop_dir/$desktop_id.desktop"
