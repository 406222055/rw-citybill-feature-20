# 城配物流订单计费结算平台

这是一个最小闭环的全栈 Web 示例，用于演示城配物流订单从录入、自动计费、生成结算单到确认收款的流程。

## 目录结构

```text
rw-citybill/
  backend/      Go 后端服务，提供 API 与静态页面托管
  frontend/     前端页面、样式和交互脚本
  schema.sql    正式数据库表结构参考脚本
  README.md     项目说明
```

## 主要功能

- 新建城配订单，填写客户、起点、终点、车型、公里数、重量和加急标记。
- 按车型基础价、里程费、超重费和加急费自动计算应收金额。
- 订单状态支持待结算、待收款、已收款、已取消。
- 待结算订单可生成结算单，待收款订单可确认收款。
- 首页展示订单总数、待结应收、已收金额和待收订单数。
- 结算单和操作记录会随订单状态同步更新。
- 数据默认持久化到 `backend/data.json`。

## 启动方式

进入后端目录后构建并启动：

```powershell
cd D:\project\rw-citybill\backend
go build -o backend.exe .
.\backend.exe
```

访问地址：

```text
http://127.0.0.1:8327
```

## API 简表

- `GET /api/overview`：统计概览。
- `GET /api/orders`：订单列表。
- `POST /api/orders`：创建订单并计费。
- `POST /api/orders/{id}/settle`：生成结算单。
- `POST /api/orders/{id}/pay`：确认收款。
- `POST /api/orders/{id}/cancel`：取消订单。
- `GET /api/settlements`：结算单列表。
- `GET /api/audit-logs`：操作记录。

## 注意事项

- 当前项目使用本地 JSON 文件保存演示数据，不依赖外部数据库。
- `schema.sql` 提供正式落库时可参考的订单、结算单和操作记录表结构。
- 后端只监听 `127.0.0.1:8327`，不会监听所有网卡地址。
