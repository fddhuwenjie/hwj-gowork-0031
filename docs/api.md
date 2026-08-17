# API 接口文档

所有接口均返回 JSON，基础路径 `/api`。

请求体只允许一个 JSON 值，未知字段会返回 `400`。资源不存在返回 `404`，请求与当前业务状态冲突返回 `409`。

## 1. 创建配方版本

- **POST** `/api/formula-versions`
- 请求体：
```json
{
  "formula_name": "青釉",
  "description": "初始配方",
  "required_zones": ["低温区", "中温区", "高温区"]
}
```
- 响应 `201`：创建的配方版本对象
- 错误 `400`：参数缺失或非法

## 2. 发布配方版本

- **POST** `/api/formula-versions/publish`
- 请求体：
```json
{
  "id": "FV-1"
}
```
- 响应 `200`：更新后的配方版本对象（状态为 published，同配方其他已发布版本变为 superseded）
- 错误 `404`：版本不存在
- 错误 `409`：版本已发布或已取代

## 3. 查询当前有效配方

- **GET** `/api/formula-versions/current`
- 响应 `200`：数组，每个配方名称的最新已发布版本

## 4. 创建批次

- **POST** `/api/batches`
- 请求体：
```json
{
  "formula_version_id": "FV-1"
}
```
- 响应 `201`：创建的批次对象（状态为 created）
- 错误 `404`：版本不存在
- 错误 `409`：版本未发布或已被取代

## 5. 添加留样瓶

- **POST** `/api/batches/samples?batch_id=B-1`
- 请求体：
```json
{
  "code": "B-001"
}
```
- 响应 `201`：创建的留样瓶对象；批次状态变为 sampled，进入试烧前可继续添加其他留样瓶
- 错误 `404`：批次不存在
- 错误 `409`：批次状态不允许，或同批次瓶码重复

## 6. 登记试烧记录

- **POST** `/api/batches/firing-records?batch_id=B-1`
- 请求体：
```json
{
  "bottle_id": "S-1",
  "zone": "低温区",
  "temperature": 1200.5,
  "result": "pass"
}
```
- 响应 `201`：创建的试烧记录对象；批次状态若为 sampled 则变为 testing
- 错误 `400`：温区不属于配方必需温区，温度非正，或结果值非法
- 错误 `404`：批次或留样瓶不存在
- 错误 `409`：留样瓶不属于指定批次，或批次状态不允许

## 7. 提交复核

- **POST** `/api/batches/submit-review?batch_id=B-1`
- 请求体：无
- 响应 `200`：更新后的批次对象（状态为 review_submitted）
- 错误 `400`：批次状态不允许或必需温区未全部有合格记录

## 8. 发布放行结论

- **POST** `/api/batches/conclusion?batch_id=B-1`
- 请求体：
```json
{
  "conclusion": "approved",
  "note": "合格",
  "reviewer": "王工"
}
```
- 响应 `201`：创建的放行结论对象；批次状态变为 released 或 rejected
- 错误 `400`：批次状态不是 review_submitted 或结论值非法

## 9. 查询放行结论历史

- **GET** `/api/batches/conclusions?batch_id=B-1`
- 响应 `200`：该批次的全部结论，按复核时间和结论 ID 升序排列；已撤回结论仍保留且 `active` 为 `false`
- 错误 `404`：批次不存在

## 10. 撤回放行结论

- **POST** `/api/conclusions/revoke`
- 请求体：
```json
{
  "conclusion_id": "C-1"
}
```
- 响应 `200`：`{"status":"revoked"}`；结论标记为非活跃，批次回到 review_submitted
- 错误 `400`：结论不存在或已撤回

## 11. 查询待处理批次

- **GET** `/api/pending-batches`
- 响应 `200`：数组，每个元素包含：
```json
{
  "batch_id": "B-1",
  "formula_name": "青釉",
  "version": 1,
  "batch_time": "2025-01-01T00:00:00Z",
  "missing_zones": ["中温区", "高温区"]
}
```
- 待办范围：`created`、`sampled`、`testing` 和 `review_submitted` 且没有活跃结论的批次
- 排序规则：先按配方名称，再按批次创建时间，最后按批次 ID 升序
