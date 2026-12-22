# 飞牛 fpk 打包说明

将本项目构建为飞牛 fnOS 应用（fpk）。目录结构与打包脚本参见同级 `../build.sh`。

> 官方 schema 以 `fnpack create` 生成的官方模板为准，本目录按飞牛官方标准组织。

## 目录结构

```
fnos/
├── build.sh              # 一键构建 + 打包脚本（架构参数 / --pack / --skip-web）
├── icon-src/             # 图标源文件
└── moyue/                # 应用目录（= fpk 包根）
    ├── manifest          # 应用描述（key=value）：appname、version、os_min_version 等
    ├── config/
    │   ├── privilege     # 应用运行用户（JSON）
    │   └── resource      # 资源声明：data-share → 创建 shares/ 并注入 TRIM_APPSHARE
    ├── cmd/
    │   ├── main          # 应用主控：start/stop/status
    │   ├── install_init / install_callback
    │   ├── uninstall_init / uninstall_callback
    │   ├── upgrade_init / upgrade_callback
    │   └── config_init / config_callback
    ├── wizard/           # 安装向导（install / config / uninstall，JSON）
    ├── app/
    │   ├── bin/
    │   │   └── moyue     # Go 单二进制（前端已通过 //go:embed 内嵌）
    │   └── ui/           # 桌面入口：config（.url + 网关配置）+ images（图标）
    ├── ICON.PNG          # 64x64 应用图标
    └── ICON_256.PNG      # 256x256 应用图标
```

> 安装后映射：`app/` → `target/`（`TRIM_APPDEST`）、`etc/` → `@appconf`（`TRIM_PKGETC`）、`var/` → `@appdata`（`TRIM_PKGVAR`）、`shares/` → `@appshare`（`TRIM_APPSHARE`，需 resource 声明）

## 构建步骤

```bash
# 默认 arm64（manifest platform=arm）
./fnos/build.sh

# x86_64
./fnos/build.sh amd64

# 老款 32 位 ARM
./fnos/build.sh armv7

# 构建并生成 .fpk（有 fnpack 用官方工具，否则用内置打包器）
./fnos/build.sh --pack

# 跳过前端构建（沿用已有 frontend/dist，调试后端时提速）
./fnos/build.sh --skip-web
```

脚本会依次完成：

1. 构建前端（注入网关前缀 `VITE_BASE=/app/moyue/`、`VITE_API_BASE=/app/moyue/api`）
2. 同步 `frontend/dist` → `backend/html/dist`（由 `//go:embed` 内嵌进二进制）
3. 交叉编译 Go 服务 → `app/bin/moyue`（`CGO_ENABLED=0`，纯 Go SQLite，无需交叉工具链）
4. 按架构同步 `manifest` 的 `platform` 字段（amd64→x86，arm64/armv7→arm）
5. `--pack` 时生成 `moyue_<version>_<platform>.fpk`，并把 `app.tgz` 的 md5 写入 manifest

生成后在飞牛 **应用中心 → 手动安装** 上传 `.fpk` 即可。

## 开发者证书签名（fnpack 1.3.x / 应用中心上架）

从 fnpack 1.3.x 起，`fnpack build` 默认要求开发者证书签名，缺少证书会直接失败。在飞牛开发者平台用 `developer.csr` 申请并下载证书后，把 `fnpack`、私钥和证书统一放到 `fnos/` 目录：

```
fnos/fnpack
fnos/developer.key
fnos/developer.crt
```

构建机器导入一次即可（在 `fnos/` 目录执行）：

```bash
cd fnos
./fnpack cert import -key ./developer.key -crt ./developer.crt
./fnpack cert status    # 确认 Key / Cert 都不再显示 missing
```

`./fnos/build.sh --pack` 会优先使用 `fnos/fnpack`（其次 PATH 中的 `fnpack`），在检测到 `fnos/developer.key` 与 `fnos/developer.crt` 后自动执行上述导入再打包，生成的 `.fpk` 自动带开发者签名；找不到 fnpack 时走内置打包器，产物**不带签名**。fnpack 1.3.x 默认只输出 `<appname>.fpk`，脚本会自动改名为历史统一格式 `moyue_<version>_<platform>.fpk`（如 `moyue_1.0.6_arm.fpk`）。GitHub Actions 当前未安装 fnpack，使用内置打包器出包，无需证书。

> 私钥与证书仅保存在本地，已加入 `.gitignore`，切勿提交到仓库或 CI 缓存。

## 访问方式

- **统一网关（默认且唯一开放入口）**：桌面图标打开，即 `https://<NAS>/app/moyue`。
  入口在 `app/ui/config` 用 `gatewayPrefix=/app/moyue` + `gatewaySocket=moyue.sock` 注册，
  服务实际监听 `${TRIM_APPDEST}/moyue.sock`（即 `target/` 目录），网关先校验 NAS 登录状态再反代。
- **直连端口（默认关闭，需用户主动开启）**：应用设置 →「直连访问」中选择开启后，才会额外监听 TCP 端口
  （默认 18080），供局域网直连与书籍分享链接使用。选择「仅 IPv4 局域网」只绑定 `0.0.0.0`；
  选择「所有网卡」会绑定 `[::]` 双栈（含公网 IPv6），**服务将直接暴露到网络且不经过网关登录校验，请谨慎**。

`manifest` 声明 `os_min_version=1.1.3100`（统一网关最低系统版本，x86 / ARM 包均使用本 manifest）。
`service_port=18080` 仅用于飞牛「常规」页显示端口，`checkport=false` 关闭系统端口探测；
声明端口不等于后端监听——后端默认 `MB_LISTEN=off` 只监听网关 Socket，不会绑定 TCP，
只有用户在「运行设置」主动开启直连后才按端口监听。

## 环境变量约定（后端自动识别）

| 环境变量 | 安装后目录 | 用途 |
|---------|-----------|------|
| `TRIM_PKGVAR` | `/vol*/@appdata/moyue` | 数据库 `moyue.db`、JWT 密钥、日志、持久化配置 `access.conf` / `port.conf` |
| `TRIM_PKGETC` | `/vol*/@appconf/moyue` | 只读配置 `config.yaml` |
| `TRIM_APPSHARE` | `/vol*/@appshare/moyue` | 上传文件 `uploads/`（用户可在"文件管理"直接访问） |
| `TRIM_APPDEST` | `/vol*/@appcenter/moyue` | 程序目录（含 `bin/moyue` 与网关 Socket `moyue.sock`） |
| `FNNAS_GATEWAY_SOCKET` | - | 网关 Socket 路径，由 `cmd/main` 注入 `${TRIM_APPDEST}/moyue.sock` |
| `FNNAS_GATEWAY_PREFIX` | - | 网关前缀 `/app/moyue`，由 `cmd/main` 注入 |
| `MB_LISTEN` | - | 直连监听范围：`off`（默认）/ `lan`（仅 IPv4）/ `all`（含公网 IPv6，高风险）/ `loopback` |
| `PORT` | - | 直连端口（仅在开启直连时生效），默认 18080 |

直连端口优先级：`PORT` > 持久化配置 `port.conf` > 向导 `wizard_port` > 默认 18080。
网关模式下 `MB_LISTEN=off` 时后端完全不监听 TCP，从根源上避免公网 IPv6/IPv4 暴露。

## 上传文件在共享目录（TRIM_APPSHARE）

上传文件（图书/封面）默认存放于 `$TRIM_APPSHARE/uploads/`，即 `/vol*/@appshare/moyue/uploads/`，用户可在飞牛"文件管理"直接访问。

**关键前提**：必须在 `config/resource` 中声明 `data-share`（本目录已提供），系统才会创建 `shares/` 并注入 `TRIM_APPSHARE`。

### 从旧版升级（数据迁移）

旧版上传文件在 `var/` 下（`/vol*/@appdata/moyue/uploads/`），升级到新版后需手动迁移：

```bash
# 以 SSH 登录飞牛执行（先停止应用）
mv /vol1/@appdata/moyue/uploads/* /vol1/@appshare/moyue/uploads/
chown -R moyue:moyue /vol1/@appshare/moyue/uploads
```

数据库中的旧文件路径由后端 `ResolvePath` 的 `/uploads/` 重映射规则自动兼容，无需改库。

## 文件读写接口权限限制（飞牛 FAQ）

按官方 FAQ「有文件读写接口时要注意什么」及「授权与文件」要求，后端已对**所有用户可控路径**做统一校验：

- 不接受 `../`、URL 编码（如 `%2e%2e%2f`）、反斜杠、NUL 等绕过；先 `Clean` 再校验。
- 飞牛环境只接受**真实存在**的 `/vol<数字>/...` 绝对路径（`/volume-fake` 之类会被拒绝）。
- 按完整目录边界判断是否位于应用已授权目录内（`/vol1/share-other` 不属于 `/vol1/share`）；授权目录通过 `trim.file.getSharedAccessibleFolders` 从宿主查询，缓存 1 分钟。
- 解析父目录符号链接后再判断边界，防止通过软链跳出授权目录。
- 写/删与读取分开检查权限；配置 `MB_FNOS_UID` 后会调用 `trim.file.checkUserACL`，分别要求 `readable` / `writable` / `deletable` 为 `true`（应用自身的 ACL 不等于当前用户权限）。

涉及接口：扫描文件夹、创建/修改媒体库、收藏夹封面路径、分段音频读取；上传文件名只取 `Base` 作为元数据，落盘路径始终由服务端生成。

### 部署前配置

1. `config/resource` 已声明 `api-scope`: `trim.file.sharedAccess`、`trim.file.userAcl`。
2. 在飞牛 **应用设置 → 授权目录** 中为应用授权要扫描的目录（管理员操作）；后端会自动读取。
3. 如需额外放行目录，可在应用环境变量设置 `MB_ALLOWED_PATHS=/vol1/1000/books,/vol2/1000/books`（逗号分隔）。
4. 如需按当前用户做读/写/删校验，设置 `MB_FNOS_UID=<飞牛用户 UID>`；`TRIM_API_TOKEN` 由系统注入，不要手动配置或写入前端。

未配置授权目录时，飞牛环境下用户扫描路径会被拒绝（返回 400），这是预期的安全行为。
