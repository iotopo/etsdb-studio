# ETSDB Studio

ETSDB Studio 是 ETSDB 时序数据库的桌面管理工具，提供实例连接、数据库管理、数据查询、监控分析、备份恢复与维护功能。

应用基于 MyGo 构建桌面窗口，使用 Vue 3、TypeScript、Vite 和 Element Plus 实现界面，通过 ETSDB Go 客户端调用服务端 HTTP API。

## 软件界面

实例概览集中展示服务健康状态、运行时长、存储占用、接口请求统计与数据库列表。

![ETSDB Studio 实例概览](docs/images/overview.png)

## 主要功能

| 模块 | 功能 |
| --- | --- |
| 实例连接 | 保存连接配置，支持匿名、用户名密码和 Bearer Token 认证 |
| 实例概览 | 查看健康状态、运行时长、存储占用和接口请求统计 |
| 数据库管理 | 创建与删除数据库，配置时间精度、数据保留期和压缩窗口，查看数据库存储占用 |
| 数据表管理 | 搜索和分页浏览数据表，查看表结构，删除数据表 |
| 查询工作台 | 按时间范围与标签条件查询，支持原始数据、聚合、降采样和结果分页 |
| 监控分析 | 查看运行统计与历史监控数据 |
| 备份与恢复 | 创建完整备份，查看服务端备份记录与状态，下载备份，恢复完整备份或增量备份链 |
| 维护任务 | 执行数据库压缩，按数据表与时间范围截断数据 |
| 服务设置 | 查看与调整服务端监控配置 |

功能可用性取决于所连接 ETSDB 实例支持的接口和当前账号权限。存储占用为服务端返回的估算值。

## 连接实例

1. 打开应用中的实例连接设置。
2. 输入连接名称和实例地址，例如 `http://127.0.0.1:8381`。地址也支持包含 `/etsdb/api/v1` 前缀。
3. 根据服务端配置选择匿名、用户名密码或 Token 认证，并填写对应信息。
4. 连接成功后，在实例概览查看运行状态，再进入数据库或查询工作台。

可通过浏览器访问健康检查地址，确认服务可达。

```text
http://127.0.0.1:8381/etsdb/api/v1/health
```

连接配置会保存实例名称、地址、认证方式和用户名。勾选“记住认证信息”后，连接成功时将密码或 Token 保存到系统凭据管理器，重新启动后自动连接上次实例。Windows 使用当前用户的凭据管理器。可在连接弹窗中清除已保存凭据，凭据过期或被撤销时需要重新输入。

## 用户与 Token 管理

首次连接尚未初始化内置认证的实例时，选择匿名认证。界面显示“创建管理员”，输入用户名后即可创建首个管理员。Studio 显示一次性明文 Token，并自动使用它连接当前实例。可以复制保存，也可以点击“保存到本机并自动连接”，供下次启动使用。初始化无需停止服务，也不需要从宿主程序的控制台获取 Token。

初始化 ETSDB 内置认证后，使用管理员 Token 连接。Studio 同时检查 capabilities 的 user_management.builtin 和 permissions 的 auth.users.read，满足条件才显示用户管理菜单。未初始化的匿名实例、自定义认证实例和不支持该能力的实例不显示此菜单；能力查询失败会提示错误。

用户管理通过共享 Go 客户端访问服务端接口，显示当前登录用户及 Token 名称，支持创建与编辑用户、启用与禁用账号、编辑多项数据库角色授权，以及创建和撤销多个 Token。Token 明文只在创建后显示一次，请及时保存；列表不返回摘要或明文。权限变更无需重启，版本冲突时刷新后重试。服务会阻止移除最后一个有效管理员凭据。

## 备份与恢复

- 创建备份的任务由 ETSDB 服务端执行，备份文件保存在服务器上，保存期限由服务端配置决定。
- 备份页面会读取服务端记录，重新打开页面或重新连接实例后可以继续查看已有备份。
- 点击下载可将备份文件保存到本机。下载和恢复上传任务由当前 Studio 会话执行。
- 恢复时指定一个新的目标数据库。完整备份可以单独恢复，增量恢复需要按顺序选择完整基础备份及后续增量文件。

## 开发环境

- Go 1.27.3 或更高版本，具体要求见 `go.mod`。
- Node.js 22.12 或更高版本，以及 npm。
- 可访问的 ETSDB 实例，用于联调和功能验证。
- MyGo 对应平台的构建环境，可使用 `npx mygo doctor` 检查。

### 安装依赖与启动

```powershell
git clone https://github.com/iotopo/etsdb-studio.git
cd etsdb-studio
npm ci
go mod download
npm run dev
```

`npm run dev` 启动桌面应用和 Vite 开发服务，支持前端热更新。`npm run dev:web` 可单独启动前端开发服务，调用 Go 功能时需要由 MyGo 桌面环境提供桥接。

### 检查代码

同时开发 Go 客户端时，在 Studio 目录建立本地工作区，仅关联 Studio 和客户端：

```powershell
go work init . ../etsdb-clients/go
```

已有工作区时使用 `go work use` 添加模块。本地 `go.work` 和 `go.work.sum` 不提交到仓库。不要在仓库共同父目录放置工作区，以免 Studio 的 Go 版本和依赖要求影响服务端或客户端的独立开发。Studio 的 Go 版本要求见 `go.mod`；编辑器应使用满足要求的工具链，或允许 `GOTOOLCHAIN=auto` 自动选择。

工作区让 Studio 直接使用本地客户端源码；发布 Studio 前应先发布客户端并将 `go.mod` 的客户端版本更新到包含所需接口的版本。

```powershell
npm run typecheck
go test ./...
go vet ./...
```

修改 Go 与前端之间的桥接接口后，重新生成 TypeScript 绑定。

```powershell
npm run generate
```

### 打包

```powershell
npm run build
```

Windows amd64 构建产物位于 `build/windows-amd64/`，包含应用程序 `ETSDB Studio.exe` 和安装包 `etsdb-studio-setup-<版本号>-amd64.exe`。

安装程序支持英文、简体中文和繁体中文，根据 Windows 显示语言自动选择。应用版本在 `src/app-info.ts` 中维护。

版本发布流程见[发布指南](docs/releasing.md)。

## 项目结构

```text
etsdb-studio/
├── main.go                # 应用入口、连接管理与核心桥接接口
├── query.go               # 数据查询与监控
├── management.go          # 数据库与服务管理
├── operations.go          # 备份恢复及后台任务
├── src/                   # Vue 界面
│   ├── app-info.ts        # 版本与版权信息
│   └── mygo.ts            # 自动生成的 Go 桥接绑定
├── docs/images/           # 文档截图
├── design/app-icon/       # 应用图标资源
├── packaging/             # 安装包配置
└── mygo.config.ts         # 桌面运行与构建配置
```

## 相关项目

- [MyGo 桌面框架](https://github.com/egoist/mygo)
- [ETSDB 客户端](https://github.com/iotopo/etsdb-clients)
- [ETSDB Studio 源码](https://github.com/iotopo/etsdb-studio)

## 版权

© 大连图扑物联科技有限公司

[公司官网](https://www.iotopo.com)
