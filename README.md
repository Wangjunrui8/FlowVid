# FlowVid

FlowVid 是一个面向创作者的二维无限画布 AI 视频工具原型，当前实现覆盖 2.1–2.4：前端画布、Go 应用服务、SQLite 持久化与本地对象存储、统一 AI 能力层（Mock Provider）。

## 目录结构

- `flowvid-frontend/`：Vue3 + Vite 前端画布
- `flowvid-backend/`：Go 后端 API + SQLite + 本地对象存储
- `overall-design.md`：整体方案文档

## 快速启动

1. **启动后端**
   ```powershell
   Set-Location -Path e:\xcx\FlowVid\flowvid-backend
   go mod tidy
   go run .
   ```
   默认监听 `http://localhost:8080`。

2. **启动前端**
   ```powershell
   Set-Location -Path e:\xcx\FlowVid\flowvid-frontend
   npm install
   npm run dev
   ```
   默认访问 `http://localhost:5173`，Vite 已代理 `/api` 与 `/assets` 到后端。

## 一键启动

```powershell
Set-Location -Path e:\xcx\FlowVid
pwsh -ExecutionPolicy Bypass -File .\start.ps1
```


## 关键能力

- 无限画布：缩放/平移/惯性、网格与对齐辅助、节点拖拽连线、分组/锁定/批量编辑
- 任务运行：前端触发后端 `/tasks/run`，轮询状态并展示结果
- 存储与素材：画布与任务落盘到 SQLite，生成素材写入本地对象存储 `后期替换数据库`
- AI 能力层：统一接口，当前使用 Mock Provider（后期替换真实模型）

## 环境变量

后端可配置：

| 变量 | 说明 | 默认值 |
|---|---|---|
| `FLOWVID_DB_PATH` | SQLite 数据库路径 | `data/flowvid.db` |
| `FLOWVID_ASSET_DIR` | 素材落盘目录 | `data/assets` |

前端可配置：

| 变量 | 说明 | 默认值 |
|---|---|---|
| `VITE_API_BASE` | API 前缀 | `/api` |

## 主要接口（简要）

- `POST /users`、`GET /users/{id}`
- `POST /projects`、`GET /projects/{id}`
- `GET /projects/{id}/canvas`、`PUT /projects/{id}/canvas`
- `POST /projects/{id}/tasks/run`、`GET /projects/{id}/tasks`
- `PATCH /tasks/{id}/status`、`POST /tasks/{id}/retry`
- `POST /projects/{id}/assets`、`GET /assets/{id}`、`GET /assets/{id}/file`

## 说明

首次进入会自动创建用户/项目并保存画布，运行节点会提交任务并展示任务结果；媒体结果可通过“打开素材”访问。
