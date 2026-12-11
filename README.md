# Tesla TeslaMate Telegram Bot

一个基于Go语言开发的Telegram Bot，用于通过TeslaMate API查看和监控Tesla车辆信息。

## 功能特性

- 🚗 **多车支持** - 从 TeslaMate API 读取车辆列表，按会话选择/切换车辆
- 🚗 **车辆信息查询** - 查看车辆详细信息（型号、VIN、外观等）
- ⚡ **实时状态监控** - 查看电量、温度、车门/车窗状态等
- 🔋 **电池健康度** - 监控电池容量和健康状态
- 🔌 **充电记录** - 查看最新的充电记录详情
- 📊 **周报 / 月报 / 年报高清图片** - 纯 Go 无浏览器矢量出图 + 逐秒遥测趣闻挖掘 + OpenAI 兼容模型深度驾驶洞察（支持 `/tmp` 7 天临时缓存与全局并发互斥）
- 🔐 **白名单机制** - 只允许授权用户使用Bot
- 🔄 **一键刷新** - 所有信息页面支持实时刷新
- 📱 **双重交互** - 支持命令和内联键盘两种操作方式

## 多车与选车状态

Bot 支持监控多辆 Tesla。每个 Telegram 会话（`chat_id`）可独立选择当前车辆，选择结果会持久化到本地文件，重启后仍保留。

- `/cars` 或主菜单「切换车辆」：查看车辆列表并切换
- `teslamate.car_id`：默认车辆 ID（可选）；未手动选车时作为 fallback；设为 `0` 则使用 API 返回的第一辆车
- 选车状态固定保存至 `data/car_state.json`（无需配置，首次运行自动创建）

状态文件格式示例：

```json
{
  "selections": {
    "123456789": 1,
    "987654321": 2
  }
}
```

## 周报 / 月报 / 年报图片

Bot 支持生成驾驶导向的高清周期图片报告（纯 Go 矢量渲染，无需浏览器）：

- `/report` 或主菜单「📊 用车报告」：打开周报 / 月报 / 年报选择菜单，支持 `/report last-week`、`/report 2026-11`、`/report yearly`，以及 `/report refresh <周期>` 强制重算
- 年报以 3 张 3:4 卡片相册（`MediaGroup`）发送，包含年度总览、四季温度-续航 U 型曲线、满电续航演进、年度极速档案、单次逐秒遥测奇趣发现与 AI 深度复盘
- **智能临时缓存**：缓存于 `/tmp/teslamate-bot-reports`（已封存完整周期 7 天有效、进行中周期 12 小时有效且互不污染；复用 Telegram `file_id` 零流量秒发；LLM 异常降级时不污染缓存；Bot 重启自动清空）
- **全局并发互斥**：同一时间全 Bot 仅允许生成一份报告（不论周报/月报/年报跨度）

### LLM 与代理配置说明（可选）

在 `config.toml` 中新增 `[llm]` 与 `[report]` 配置段（完整示例见 `config.example.toml`）；未配置 `api_key` 时自动降级为本地规则分析：

```toml
[llm]
api_url = "https://api.openai.com/v1" # 支持任意 OpenAI 兼容接口
api_key = ""                           # 也可通过环境变量 OPENAI_API_KEY 传入
model = "gpt-6-luna"
reasoning_effort = "low"               # gpt-5 / gpt-6 系列生效
timeout = 45
use_proxy = false                      # true 时复用 [telegram].http_proxy，或使用下方独立代理；false 直连
http_proxy = ""                        # 可选独立 LLM 代理地址

[report]
cache_dir = "/tmp/teslamate-bot-reports"
cache_ttl_days = 7
partial_cache_ttl_hours = 12
```

## 部署

### Docker (推荐)

#### 使用 Docker Compose (推荐)

1. 下载 `docker-compose.yml` 和 `config.example.toml`：

```bash
wget https://github.com/SideCloudGroup/TeslaMateAPI_TGbot/raw/refs/heads/main/docker-compose.yml
wget https://github.com/SideCloudGroup/TeslaMateAPI_TGbot/raw/refs/heads/main/config.example.toml -O config.toml
```

2. 编辑 `config.toml` 文件

3. 使用 Docker Compose 运行：

```bash
docker compose up -d
```

#### Docker 持久化说明

选车状态通过**目录挂载**持久化（勿挂载单个文件：宿主机文件不存在时 Docker 会错误地创建同名目录）。

| 宿主机路径 | 容器内路径 | 说明 |
|-----------|-----------|------|
| `./config.toml` | `/app/config.toml` | 配置文件（只读） |
| `./data` | `/app/data` | 数据目录；`car_state.json` 由 Bot 首次运行时自动创建 |

宿主机上的状态文件路径为 `./data/car_state.json`，无需手动创建。若曾误将 `./data/car_state.json` 挂载为单文件导致生成了目录，请先删除该目录再重新 `docker compose up`。

## 许可证

MIT License

## 鸣谢

- [TeslaMate](https://github.com/teslamate-org/teslamate) - Tesla数据记录器
- [TeslaMateApi](https://github.com/tobiasehlert/teslamateapi) - TeslaMate RESTful API
