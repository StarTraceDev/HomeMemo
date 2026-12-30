#!/usr/bin/env bash
# 在最小系统内解析依赖，避免将构建机已安装的 GTK 等组件误判为可省略。
set -euo pipefail
bundle=${1:?expected staging directory}
repo="$bundle/packages"
test -f "$repo/homememo.deb"
image=ubuntu:24.04
docker run --rm --platform linux/amd64 -v "$repo:/packages" "$image" bash -ec '
  apt-get update
  mkdir -p /tmp/archives/partial
  apt-get -o Dir::Cache::archives=/tmp/archives -y --no-install-recommends \
    --download-only install /packages/homememo.deb
  cp /tmp/archives/*.deb /packages/
'
(
  cd "$repo"
  dpkg-scanpackages . /dev/null > Packages
  sha256sum Packages ./*.deb > SHA256SUMS
)
install -m 755 deploy/linux/install.sh "$bundle/install.sh"
# 在全新、禁网的容器检查实际安装和二次执行。图形桌面启动须另行验收。
docker run --rm --network none --platform linux/amd64 -v "$bundle:/media/HomeMemo:ro" "$image" bash -ec '
  export DEBIAN_FRONTEND=noninteractive
  /media/HomeMemo/install.sh
  /media/HomeMemo/install.sh
  test -x /usr/bin/homememo
  test -s /usr/share/applications/homememo.desktop
  ldd /usr/bin/homememo > /tmp/libs
  if grep "not found" /tmp/libs; then exit 1; fi
'
