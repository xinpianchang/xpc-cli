#!/bin/sh
# 新片场 CLI（xpc）安装：macOS / Linux。在解压后的目录里运行  sh install.sh
# 安装 xpc 到 ~/.local/bin，并把 Skill 装到 Claude Code 与 Codex 的 Skill 目录。不需要 sudo，不会登录。
set -eu
cd "$(dirname "$0")"

os=$(uname -s | tr 'A-Z' 'a-z')
arch=$(uname -m)
case "$arch" in
  arm64|aarch64) arch=arm64 ;;
  x86_64|amd64) arch=amd64 ;;
  *) echo "不支持的 CPU：$arch" >&2; exit 1 ;;
esac
src="bin/xpc-$os-$arch"
[ -f "$src" ] || { echo "没有适合 $os/$arch 的安装文件" >&2; exit 1; }

dest="$HOME/.local/bin"
mkdir -p "$dest"
cp "$src" "$dest/xpc.tmp"
chmod 0755 "$dest/xpc.tmp"
mv -f "$dest/xpc.tmp" "$dest/xpc"
# macOS：去掉下载带来的隔离标记，否则第一次运行会被系统拦截
[ "$os" = darwin ] && xattr -d com.apple.quarantine "$dest/xpc" 2>/dev/null || true

claude_dir="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/skills"
for d in "$claude_dir" "$HOME/.agents/skills"; do
  mkdir -p "$d"
  rm -rf "$d/xinpianchang.tmp"
  cp -R skills/xinpianchang "$d/xinpianchang.tmp"
  rm -rf "$d/xinpianchang"
  mv "$d/xinpianchang.tmp" "$d/xinpianchang"
done

echo "已安装：$("$dest/xpc" --version)"
echo "Skill：$claude_dir/xinpianchang（Claude Code）、$HOME/.agents/skills/xinpianchang（Codex）"
case ":$PATH:" in
  *":$dest:"*) ;;
  *) echo "提示：$dest 不在 PATH 里，请在 ~/.zshrc 或 ~/.bashrc 加一行  export PATH=\"\$HOME/.local/bin:\$PATH\"，或直接用完整路径 $dest/xpc" ;;
esac
echo "下一步：运行  xpc auth login --begin  ，按提示在浏览器里授权。"
