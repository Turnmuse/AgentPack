#!/usr/bin/env bash
set -euo pipefail

# 将当前 AgentPack 开发目录挂入 /usr/local/bin/agentpack
# 每次调用利用 Go 增量缓存自动构建最新源码，并在用户当前工作目录直接运行

REPO_DIR="$(cd "$(dirname "$0")/.." && pwd)"
TARGET_BIN="/usr/local/bin/agentpack"

cat > "$TARGET_BIN" <<EOF
#!/usr/bin/env bash
set -euo pipefail
export PATH="/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:\$PATH"
ORIG_DIR="\$(pwd)"
DEV_BIN="$REPO_DIR/.dev-bin/agentpack"
mkdir -p "$REPO_DIR/.dev-bin"
(cd "$REPO_DIR" && go build -o "\$DEV_BIN" ./cmd/agentpack)
cd "\$ORIG_DIR"
exec "\$DEV_BIN" "\$@"
EOF

chmod +x "$TARGET_BIN"
echo "已将开发目录接入系统环境变量: $TARGET_BIN -> $REPO_DIR"
echo "现在可在任意目录直接运行: agentpack version"
