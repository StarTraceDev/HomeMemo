#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
fail() {
  echo "$1" >&2
  if [[ -n ${DISPLAY:-}${WAYLAND_DISPLAY:-} ]] && command -v zenity >/dev/null; then
    zenity --error --text="$1" || true
  fi
  exit 1
}
. /etc/os-release
[[ "$ID" == ubuntu && "$VERSION_ID" == 24.04 && "$(dpkg --print-architecture)" == amd64 ]] ||
  fail "此安装包仅支持 Ubuntu 24.04 x64。 / Ubuntu 24.04 x64 required."
if (( EUID != 0 )); then
  if [[ -t 0 ]]; then
    exec sudo -- "$PWD/install.sh"
  fi
  if ! pkexec "$PWD/install.sh"; then
    fail "安装未完成，请检查授权、安装包和可用空间后重试。 / Check authorization, package and disk space, then retry."
  fi
  if command -v zenity >/dev/null; then
    zenity --info --text="安装完成，请从应用菜单打开 HomeMemo。 / Open HomeMemo from the application menu."
  fi
  exit 0
fi

# 仅在私有临时目录中读取仓库，避免更改系统软件源或信任设置。
scratch=$(mktemp -d /var/tmp/homememo.XXXXXXXX)
trap 'rm -rf -- "$scratch"' EXIT
mkdir "$scratch/lists" "$scratch/repo"
cp -- packages/{Packages,SHA256SUMS,*.deb} "$scratch/repo/"
(cd "$scratch/repo" && sha256sum --quiet --strict -c SHA256SUMS) ||
  fail "安装包损坏，请重新获取。 / Damaged package. Get a fresh copy."
chmod 755 "$scratch"
printf 'deb [trusted=yes] file:%s/repo ./\n' "$scratch" > "$scratch/local.list"
options=(-o "Dir::Etc::sourcelist=$scratch/local.list" -o Dir::Etc::sourceparts=-
         -o "Dir::State::lists=$scratch/lists" -o Acquire::Languages=none
         -o Dir::Cache::pkgcache= -o Dir::Cache::srcpkgcache=)
apt-get "${options[@]}" update &&
  apt-get "${options[@]}" -y --no-remove --no-install-recommends install homememo ||
  fail "请检查可用空间和系统依赖后重试。 / Check free space and dependencies, then retry."
echo "安装完成，请从应用菜单打开 HomeMemo。 / Open HomeMemo from the application menu."
