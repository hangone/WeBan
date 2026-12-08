#!/bin/sh
set -eu
root=/outroot
bin=/opt/obscura
rm -rf "$root"
mkdir -p "$root/tmp" "$root/etc/ssl/certs" "$root/app"
chmod 1777 "$root/tmp"
cp /etc/ssl/certs/ca-certificates.crt "$root/etc/ssl/certs/ca-certificates.crt"
printf 'hosts: files dns\n' > "$root/etc/nsswitch.conf"
cp "$bin" "$root/obscura"
chmod 755 "$root/obscura"

copy_file() {
  src=$1
  [ -n "$src" ] || return 0
  [ -e "$src" ] || return 0
  dest=$root$src
  mkdir -p "$(dirname "$dest")"
  cp -L "$src" "$dest"
}

copy_ldd() {
  list=/tmp/weban-ldd.txt
  ldd "$1" >"$list" || {
    echo "ldd 失败: $1" >&2
    exit 1
  }
  while IFS= read -r line; do
    case "$line" in
      *"=>"*)
        copy_file "$(printf '%s\n' "$line" | awk '{print $3}')"
        ;;
    esac
    path=$(printf '%s\n' "$line" | awk '{print $1}')
    case "$path" in
      /*) copy_file "$path" ;;
    esac
  done <"$list"
}

copy_ldd "$bin"
interp=$(awk '{print $1}' /tmp/weban-ldd.txt | awk '/ld-linux/ {print; exit}')
find /lib /usr/lib \( -name 'libnss_dns.so.2' -o -name 'libnss_files.so.2' -o -name 'libresolv.so.2' \) > /tmp/weban-nss.txt
if [ ! -s /tmp/weban-nss.txt ]; then
  echo "没找到 nss 库" >&2
  exit 1
fi
while IFS= read -r lib; do
  copy_file "$lib"
  copy_ldd "$lib"
done < /tmp/weban-nss.txt

if [ -z "$interp" ] || [ ! -e "$root$interp" ]; then
  echo "缺少动态链接器: ${interp:-空}" >&2
  exit 1
fi
for name in libnss_dns.so.2 libnss_files.so.2 libresolv.so.2; do
  if ! find "$root" -name "$name" | grep -q .; then
    echo "缺少 $name" >&2
    exit 1
  fi
done
rm -f /tmp/weban-ldd.txt /tmp/weban-nss.txt
