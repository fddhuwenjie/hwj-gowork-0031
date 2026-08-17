# 可执行调用示例

先在一个终端启动服务：

```bash
go run ./cmd/server
```

再在另一个终端执行下列命令。示例使用 `python3` 从 JSON 响应中提取 ID，不依赖固定的 ID 顺序。

```bash
BASE_URL=http://127.0.0.1:8080/api

FORMULA_ID=$(curl -fsS -X POST "$BASE_URL/formula-versions" \
  -H 'Content-Type: application/json' \
  -d '{"formula_name":"青釉","description":"生产配方","required_zones":["低温区","高温区"]}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')

curl -fsS -X POST "$BASE_URL/formula-versions/publish" \
  -H 'Content-Type: application/json' \
  -d "{\"id\":\"$FORMULA_ID\"}"

BATCH_ID=$(curl -fsS -X POST "$BASE_URL/batches" \
  -H 'Content-Type: application/json' \
  -d "{\"formula_version_id\":\"$FORMULA_ID\"}" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')

BOTTLE_ID=$(curl -fsS -X POST "$BASE_URL/batches/samples?batch_id=$BATCH_ID" \
  -H 'Content-Type: application/json' \
  -d '{"code":"S-001"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')

curl -fsS -X POST "$BASE_URL/batches/samples?batch_id=$BATCH_ID" \
  -H 'Content-Type: application/json' \
  -d '{"code":"S-002"}'

curl -fsS -X POST "$BASE_URL/batches/firing-records?batch_id=$BATCH_ID" \
  -H 'Content-Type: application/json' \
  -d "{\"bottle_id\":\"$BOTTLE_ID\",\"zone\":\"低温区\",\"temperature\":1200,\"result\":\"pass\"}"

curl -fsS -X POST "$BASE_URL/batches/firing-records?batch_id=$BATCH_ID" \
  -H 'Content-Type: application/json' \
  -d "{\"bottle_id\":\"$BOTTLE_ID\",\"zone\":\"高温区\",\"temperature\":1300,\"result\":\"pass\"}"

curl -fsS -X POST "$BASE_URL/batches/submit-review?batch_id=$BATCH_ID"

CONCLUSION_ID=$(curl -fsS -X POST "$BASE_URL/batches/conclusion?batch_id=$BATCH_ID" \
  -H 'Content-Type: application/json' \
  -d '{"conclusion":"approved","note":"各温区试烧合格","reviewer":"王工"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')

curl -fsS "$BASE_URL/batches/conclusions?batch_id=$BATCH_ID"

curl -fsS -X POST "$BASE_URL/conclusions/revoke" \
  -H 'Content-Type: application/json' \
  -d "{\"conclusion_id\":\"$CONCLUSION_ID\"}"

curl -fsS "$BASE_URL/pending-batches"
```

## Docker 构建与离线验证

```bash
./build_docker.sh hwj-gowork-0031:amd64 linux/amd64
./build_docker.sh hwj-gowork-0031:arm64 linux/arm64
docker run --rm --network none hwj-gowork-0031:amd64 go test ./...
```
