package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ceramic-glaze-retention/internal/domain"
	"ceramic-glaze-retention/internal/service"
	"ceramic-glaze-retention/internal/store"
)

func setupHandler() *Handler {
	s := service.NewService(store.NewMemoryStore())
	return NewHandler(s)
}

func serveRequest(mux *http.ServeMux, method, target, body string) *httptest.ResponseRecorder {
	req, _ := http.NewRequest(method, target, bytes.NewBufferString(body))
	resp := httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	return resp
}

func TestHTTPValidationAndErrorMapping(t *testing.T) {
	h := setupHandler()
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	resp := serveRequest(mux, http.MethodPost, "/api/formula-versions", `{"formula_name":"青釉","required_zones":["低温区"],"unknown":true}`)
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("未知 JSON 字段应返回 400，实际 %d", resp.Code)
	}
	resp = serveRequest(mux, http.MethodPost, "/api/formula-versions", `{"formula_name":"青釉","required_zones":["低温区"]} {}`)
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("多个 JSON 值应返回 400，实际 %d", resp.Code)
	}
	resp = serveRequest(mux, http.MethodPost, "/api/batches", `{"formula_version_id":"FV-missing"}`)
	if resp.Code != http.StatusNotFound {
		t.Fatalf("不存在的配方版本应返回 404，实际 %d", resp.Code)
	}
	resp = serveRequest(mux, http.MethodPost, "/api/formula-versions", `{"formula_name":"青釉","required_zones":["低温区"]}`)
	if resp.Code != http.StatusCreated {
		t.Fatalf("创建配方失败: %d %s", resp.Code, resp.Body.String())
	}
	var fv domain.FormulaVersion
	_ = json.Unmarshal(resp.Body.Bytes(), &fv)
	resp = serveRequest(mux, http.MethodPost, "/api/batches", `{"formula_version_id":"`+fv.ID+`"}`)
	if resp.Code != http.StatusConflict {
		t.Fatalf("绑定未发布版本应返回 409，实际 %d", resp.Code)
	}
	resp = serveRequest(mux, http.MethodPost, "/api/formula-versions/publish", `{"id":"`+fv.ID+`"}`)
	if resp.Code != http.StatusOK {
		t.Fatalf("发布失败: %d %s", resp.Code, resp.Body.String())
	}
	resp = serveRequest(mux, http.MethodPost, "/api/formula-versions/publish", `{"id":"`+fv.ID+`"}`)
	if resp.Code != http.StatusConflict {
		t.Fatalf("重复发布应返回 409，实际 %d", resp.Code)
	}
	resp = serveRequest(mux, http.MethodGet, "/api/batches/conclusions?batch_id=B-missing", "")
	if resp.Code != http.StatusNotFound {
		t.Fatalf("查询不存在批次的结论应返回 404，实际 %d", resp.Code)
	}
}

func TestHTTPConclusionHistory(t *testing.T) {
	h := setupHandler()
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	fv, _ := h.svc.CreateFormulaVersion("青釉", "", []string{"低温区"})
	fv, _ = h.svc.PublishFormulaVersion(fv.ID)
	batch, _ := h.svc.CreateBatch(fv.ID)
	bottle, _ := h.svc.AddSampleBottle(batch.ID, "S-1")
	_, _ = h.svc.RecordFiring(batch.ID, bottle.ID, "低温区", 1200, domain.FireResultPass)
	_, _ = h.svc.SubmitReview(batch.ID)
	conclusion, _ := h.svc.ConcludeReview(batch.ID, "approved", "", "王工")

	resp := serveRequest(mux, http.MethodGet, "/api/batches/conclusions?batch_id="+batch.ID, "")
	if resp.Code != http.StatusOK {
		t.Fatalf("查询结论历史失败: %d %s", resp.Code, resp.Body.String())
	}
	var history []domain.ReleaseConclusion
	_ = json.Unmarshal(resp.Body.Bytes(), &history)
	if len(history) != 1 || !history[0].Active {
		t.Fatalf("放行后结论历史错误: %+v", history)
	}
	resp = serveRequest(mux, http.MethodPost, "/api/conclusions/revoke", `{"conclusion_id":"`+conclusion.ID+`"}`)
	if resp.Code != http.StatusOK {
		t.Fatalf("撤回结论失败: %d %s", resp.Code, resp.Body.String())
	}
	resp = serveRequest(mux, http.MethodGet, "/api/batches/conclusions?batch_id="+batch.ID, "")
	_ = json.Unmarshal(resp.Body.Bytes(), &history)
	if len(history) != 1 || history[0].Active {
		t.Fatalf("撤回后历史应保留且非活跃: %+v", history)
	}
}

func TestHTTPFlow(t *testing.T) {
	h := setupHandler()
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	client := &http.Client{}

	// 创建配方版本
	createFVBody := `{"formula_name":"青釉","required_zones":["低温区","高温区"]}`
	req, _ := http.NewRequest(http.MethodPost, "/api/formula-versions", bytes.NewBufferString(createFVBody))
	resp := httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("创建配方版本失败: %d %s", resp.Code, resp.Body.String())
	}
	var fvResp map[string]interface{}
	_ = json.Unmarshal(resp.Body.Bytes(), &fvResp)
	fvID := fvResp["id"].(string)

	// 发布
	publishBody := `{"id":"` + fvID + `"}`
	req, _ = http.NewRequest(http.MethodPost, "/api/formula-versions/publish", bytes.NewBufferString(publishBody))
	resp = httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("发布失败: %d %s", resp.Code, resp.Body.String())
	}

	// 创建批次
	createBatchBody := `{"formula_version_id":"` + fvID + `"}`
	req, _ = http.NewRequest(http.MethodPost, "/api/batches", bytes.NewBufferString(createBatchBody))
	resp = httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("创建批次失败: %d %s", resp.Code, resp.Body.String())
	}
	var batchResp map[string]interface{}
	_ = json.Unmarshal(resp.Body.Bytes(), &batchResp)
	batchID := batchResp["id"].(string)

	// 添加留样瓶
	addBottleBody := `{"code":"B-1"}`
	url := "/api/batches/samples?batch_id=" + batchID
	req, _ = http.NewRequest(http.MethodPost, url, bytes.NewBufferString(addBottleBody))
	resp = httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("添加留样瓶失败: %d %s", resp.Code, resp.Body.String())
	}
	var bottleResp map[string]interface{}
	_ = json.Unmarshal(resp.Body.Bytes(), &bottleResp)
	bottleID := bottleResp["id"].(string)

	// 登记试烧（低温合格）
	fireBody := `{"bottle_id":"` + bottleID + `","zone":"低温区","temperature":1200,"result":"pass"}`
	url = "/api/batches/firing-records?batch_id=" + batchID
	req, _ = http.NewRequest(http.MethodPost, url, bytes.NewBufferString(fireBody))
	resp = httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("登记试烧失败: %d %s", resp.Code, resp.Body.String())
	}

	// 提交复核（缺失高温区，应失败）
	req, _ = http.NewRequest(http.MethodPost, "/api/batches/submit-review?batch_id="+batchID, nil)
	resp = httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code == http.StatusOK {
		t.Fatalf("缺失温区提交复核应失败")
	}

	// 登记高温区合格
	fireBody2 := `{"bottle_id":"` + bottleID + `","zone":"高温区","temperature":1300,"result":"pass"}`
	url = "/api/batches/firing-records?batch_id=" + batchID
	req, _ = http.NewRequest(http.MethodPost, url, bytes.NewBufferString(fireBody2))
	resp = httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("登记高温区失败: %d %s", resp.Code, resp.Body.String())
	}

	// 再次提交复核应成功
	req, _ = http.NewRequest(http.MethodPost, "/api/batches/submit-review?batch_id="+batchID, nil)
	resp = httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("提交复核失败: %d %s", resp.Code, resp.Body.String())
	}

	// 放行结论
	conclBody := `{"conclusion":"approved","note":"合格","reviewer":"李工"}`
	req, _ = http.NewRequest(http.MethodPost, "/api/batches/conclusion?batch_id="+batchID, bytes.NewBufferString(conclBody))
	resp = httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("放行失败: %d %s", resp.Code, resp.Body.String())
	}

	// 查询待办应为空
	req, _ = http.NewRequest(http.MethodGet, "/api/pending-batches", nil)
	resp = httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("查询待办失败: %d", resp.Code)
	}
	var pending []map[string]interface{}
	_ = json.Unmarshal(resp.Body.Bytes(), &pending)
	if len(pending) != 0 {
		t.Fatalf("待办不应为空，实际 %d", len(pending))
	}

	// 使用 client 变量避免未使用（或者删除）
	_ = client
}
