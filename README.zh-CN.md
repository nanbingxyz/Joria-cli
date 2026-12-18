# Joria CLI

[English](README.md)

Joria CLI 为 agents 提供笔记列表、详情、关键词和日期搜索，以及篇数和字数统计。macOS 14+ 支持 Apple Silicon 和 Intel。所有笔记命令以 SQLite 只读模式访问 [Joria](https://joria.app)，配置保存在 CLI 自己的文件中。

## 安装和配置

一行命令安装 GitHub 上的最新发行版。

```sh
curl -fsSL https://raw.githubusercontent.com/nanbingxyz/Joria-cli/main/install.sh | sh
```

安装脚本会选择与电脑匹配的架构，校验 SHA-256 后安装到 `~/.local/bin`。如有需要，将该目录加入 `PATH`，再运行 `joria --version` 检查安装。也可以通过 `JORIA_INSTALL_DIR` 指定安装目录。

手动安装时，解压对应架构的发行包，将 `joria` 放到 `PATH` 下的目录中。

Joria 正在运行时，可以查找它已打开的数据库。使用 Joria 自定义存储位置时，也可以直接在 App 设置里确认 `joria.db` 的位置。

```sh
joria config detect-db --json
joria config set db-path "/path/to/joria.db"
joria config show --json
```

探测结果供确认，`config set` 校验并保存选定路径。CLI 路径优先级为 `--db`、`JORIA_DB`、已保存路径。macOS 配置文件位于 `~/Library/Application Support/Joria CLI/config.json`。即使 Joria 已退出，也可从已配置的库读取。迁移存储位置后，重新设置路径即可。用 `joria config unset db-path` 清除保存项。

## 给 agents 的用法

```sh
joria list --json --limit 20
joria list --json --limit 20 --cursor "<next_cursor>"
joria show "<id>" --json
joria show "<id>" --format markdown
joria search "项目复盘" --from 2026-12-01 --to 2026-12-18 --tz Asia/Shanghai --json
joria search --on 2026-12-18 --tz Asia/Shanghai --json
joria stats --group-by day --tz Asia/Shanghai --json
```

- `list` 和 `search` 返回 `items` 与 `next_cursor`。每条笔记包含 `id`、`created_at`、`updated_at`、`pinned` 和 `preview`。`id` 是 Joria Git Backup 的稳定 ID。摘要清理 Markdown 后按可见字符取前 100 个。结果置顶优先，再按创建时间和内部 ID 倒序。续页时保持相同数据库与筛选条件。
- `show --json` 返回 `content` 及元数据。`--format markdown` 按原样输出正文。
- 关键词匹配原始正文的字面子串，传统 ASCII 英文字母忽略大小写。日期基于创建时间，`--from` 和 `--to` 都包含对应的本地日。默认使用系统时区，JSON 时间戳使用 UTC。
- `stats` 返回 `note_count`、`word_count` 和 `time_zone`，`--group-by day` 增加 `days`。合计及分组共用日期筛选。字数基于清理后的全文，汉字逐字计数，其他字母或数字按 Unicode 词段计数。
- `--json` 成功时只向 stdout 写 JSON。搜索无匹配时返回空数组，`next_cursor` 为 `null`。错误写入 stderr，结构为 `{"error":{"code":"note_not_found","message":"note not found"}}`。退出状态 `0` 表示成功，`2` 表示参数或游标错误，`1` 表示操作失败。常用错误码包括 `db_not_configured`、`db_not_found`、`db_access_denied`、`schema_unsupported` 和 `database_busy`。

数据库需要具备当前 Joria 使用的笔记表与稳定 ID 映射。遇到旧数据库结构时，可先在兼容的 Joria App 中打开该库完成迁移。

## 从源码构建

使用 Go 1.27 或更新版本。

```sh
go test ./...
go build -o joria ./cmd/joria
./scripts/package-macos.sh v0.1.0
```

发行脚本在 `dist/` 生成两个架构的压缩包和 `SHA256SUMS`。
