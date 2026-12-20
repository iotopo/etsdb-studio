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
2. 输入连接名称和实例地址，例如 `http://127.0.0.1:8083`。地址也支持包含 `/etsdb/api/v1` 前缀。
3. 根据服务端配置选择匿名、用户名密码或 Token 认证，并填写对应信息。
4. 连接成功后，在实例概览查看运行状态，再进入数据库或查询工作台。

可通过浏览器访问健康检查地址，确认服务可达。

```text
http://127.0.0.1:8083/etsdb/api/v1/health
```

连接配置会保存实例名称、地址、认证方式和用户名。密码与 Token 仅在当前应用会话中使用，重新启动后需要再次输入。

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
