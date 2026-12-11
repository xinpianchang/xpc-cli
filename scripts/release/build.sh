#!/bin/sh
# 打正式发布包。用法：sh scripts/release/build.sh 0.3.0 <GitHub仓库 owner/name>
# 仓库还没定时第二个参数传 @REPO@，产物里会留占位符，同时不内置版本检查地址。
# 产物：dist/release-v<版本>/ 下的 xpc-cli-v<版本>.zip、checksums.txt、distribution.json、INSTALL.md
set -eu
cd "$(dirname "$0")/../.."
VERSION="$1"
REPO="${2:-@REPO@}"
OUT="dist/release-v${VERSION}"
PKG="xpc-cli-v${VERSION}"
STAGE="$OUT/${PKG}"

LDF="-s -w -X github.com/xinpianchang/xpc-cli/internal/commands.Version=${VERSION} -X github.com/xinpianchang/xpc-cli/internal/commands.DefaultServer=https://app.xinpianchang.com"
if [ "${REPO}" != "@REPO@" ]; then
  LDF="$LDF -X github.com/xinpianchang/xpc-cli/internal/commands.VersionManifestURL=https://raw.githubusercontent.com/${REPO}/main/distribution.json"
  LDF="$LDF -X github.com/xinpianchang/xpc-cli/internal/commands.VersionInstallURL=https://github.com/${REPO}/blob/main/INSTALL.md"
fi

rm -rf "$OUT"
mkdir -p "$STAGE/bin"
for t in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
  os=${t%/*}; arch=${t#*/}; ext=""
  [ "$os" = windows ] && ext=".exe"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "$LDF" -o "$STAGE/bin/xpc-$os-$arch$ext" ./cmd/xpc
done
cp -R skills "$STAGE/skills"
printf '%s\n' "${VERSION}" > "$STAGE/skills/xinpianchang/VERSION"
cp scripts/release/install.sh scripts/release/install.ps1 "$STAGE/"
chmod +x "$STAGE/install.sh"
cat > "$STAGE/README.txt" <<EOF
新片场 CLI（xpc）v${VERSION}，连接新片场正式环境 https://app.xinpianchang.com

安装：macOS / Linux 运行  sh install.sh
     Windows 运行  powershell -ExecutionPolicy Bypass -File install.ps1
登录：xpc auth login --begin ，按提示在浏览器里授权（需要手动输入终端显示的验证码）
完整说明见发行仓库的 INSTALL.md。
EOF

(cd "$OUT" && zip -qr -X "${PKG}.zip" "${PKG}")
SHA=$(shasum -a 256 "$OUT/${PKG}.zip" | cut -d' ' -f1)
(cd "$STAGE/bin" && shasum -a 256 xpc-*) > "$OUT/checksums.txt"
echo "${SHA}  ${PKG}.zip" >> "$OUT/checksums.txt"

cat > "$OUT/distribution.json" <<EOF
{
  "schemaVersion": 1,
  "name": "xpc",
  "version": "${VERSION}",
  "server": "https://app.xinpianchang.com",
  "install_url": "https://github.com/${REPO}/blob/main/INSTALL.md",
  "assets": {
    "${PKG}.zip": {
      "url": "https://github.com/${REPO}/releases/download/v${VERSION}/${PKG}.zip",
      "sha256": "${SHA}"
    }
  }
}
EOF
sed -e "s#@VERSION@#${VERSION}#g" -e "s#@REPO@#${REPO}#g" scripts/release/INSTALL.md.tmpl > "$OUT/INSTALL.md"
rm -rf "$STAGE"
ls -la "$OUT"
