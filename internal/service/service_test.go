package service

import (
	"sync"
	"testing"
	"time"

	"ceramic-glaze-retention/internal/domain"
	"ceramic-glaze-retention/internal/store"
)

func setupService() *Service {
	return NewService(store.NewMemoryStore())
}

func TestContinuousBusinessFlow(t *testing.T) {
	s := setupService()

	// 1. 创建配方版本草稿并发布
	fv, err := s.CreateFormulaVersion("青釉", "测试配方", []string{"低温区", "中温区", "高温区"})
	if err != nil {
		t.Fatalf("创建配方版本失败: %v", err)
	}
	fv, err = s.PublishFormulaVersion(fv.ID)
	if err != nil {
		t.Fatalf("发布配方版本失败: %v", err)
	}

	// 2. 创建批次，引用已发布版本
	batch, err := s.CreateBatch(fv.ID)
	if err != nil {
		t.Fatalf("创建批次失败: %v", err)
	}
	if batch.Status != domain.BatchStatusCreated {
		t.Fatalf("批次初始状态错误: %v", batch.Status)
	}

	// 3. 添加留样瓶
	bottle, err := s.AddSampleBottle(batch.ID, "B-001")
	if err != nil {
		t.Fatalf("添加留样瓶失败: %v", err)
	}
	batch, _ = s.store.GetBatch(batch.ID)
	if batch.Status != domain.BatchStatusSampled {
		t.Fatalf("添加留样瓶后状态应为 sampled，实际 %v", batch.Status)
	}

	// 4. 登记三个温区试烧（全部合格）
	_, err = s.RecordFiring(batch.ID, bottle.ID, "低温区", 1200, domain.FireResultPass)
	if err != nil {
		t.Fatalf("登记低温区失败: %v", err)
	}
	_, err = s.RecordFiring(batch.ID, bottle.ID, "中温区", 1250, domain.FireResultPass)
	if err != nil {
		t.Fatalf("登记中温区失败: %v", err)
	}
	_, err = s.RecordFiring(batch.ID, bottle.ID, "高温区", 1300, domain.FireResultPass)
	if err != nil {
		t.Fatalf("登记高温区失败: %v", err)
	}
	batch, _ = s.store.GetBatch(batch.ID)
	if batch.Status != domain.BatchStatusTesting {
		t.Fatalf("登记试烧后状态应为 testing，实际 %v", batch.Status)
	}

	// 5. 提交复核（所有温区合格，应成功）
	batch, err = s.SubmitReview(batch.ID)
	if err != nil {
		t.Fatalf("提交复核失败: %v", err)
	}
	if batch.Status != domain.BatchStatusReviewSubmitted {
		t.Fatalf("提交复核后状态应为 review_submitted，实际 %v", batch.Status)
	}

	// 6. 放行通过
	concl, err := s.ConcludeReview(batch.ID, "approved", "合格", "王工")
	if err != nil {
		t.Fatalf("放行失败: %v", err)
	}
	if !concl.Active {
		t.Fatal("结论应为活跃")
	}
	batch, _ = s.store.GetBatch(batch.ID)
	if batch.Status != domain.BatchStatusReleased {
		t.Fatalf("放行后状态应为 released，实际 %v", batch.Status)
	}

	// 7. 撤回结论
	err = s.RevokeConclusion(concl.ID)
	if err != nil {
		t.Fatalf("撤回失败: %v", err)
	}
	concl, _ = s.store.GetConclusion(concl.ID)
	if concl.Active {
		t.Fatal("撤回后结论应非活跃")
	}
	batch, _ = s.store.GetBatch(batch.ID)
	if batch.Status != domain.BatchStatusReviewSubmitted {
		t.Fatalf("撤回后批次状态应为 review_submitted，实际 %v", batch.Status)
	}
}

func TestFailureStateUnchangedOnMissingZones(t *testing.T) {
	s := setupService()
	fv, _ := s.CreateFormulaVersion("白釉", "测试", []string{"低温区", "高温区"})
	fv, _ = s.PublishFormulaVersion(fv.ID)
	batch, _ := s.CreateBatch(fv.ID)
	bottle, _ := s.AddSampleBottle(batch.ID, "S-1")
	// 只登记一个温区合格，另一个缺失
	_, _ = s.RecordFiring(batch.ID, bottle.ID, "低温区", 1200, domain.FireResultPass)
	before, _ := s.store.GetBatch(batch.ID)
	// 尝试提交复核，应失败且状态不变
	_, err := s.SubmitReview(batch.ID)
	if err != domain.ErrRequiredZonesNotSatisfied {
		t.Fatalf("预期错误 %v，实际 %v", domain.ErrRequiredZonesNotSatisfied, err)
	}
	after, _ := s.store.GetBatch(batch.ID)
	if before.Status != after.Status || before.Status != domain.BatchStatusTesting {
		t.Fatalf("失败后状态应保持 testing，before=%v after=%v", before.Status, after.Status)
	}
}

func TestVersionIsolationAndCurrentFormulaQuery(t *testing.T) {
	s := setupService()
	// 创建并发布版本1
	fv1, _ := s.CreateFormulaVersion("青釉", "v1", []string{"低温区"})
	fv1, _ = s.PublishFormulaVersion(fv1.ID)
	batch, _ := s.CreateBatch(fv1.ID)
	bottle, _ := s.AddSampleBottle(batch.ID, "B-1")
	// 创建并发布版本2
	fv2, _ := s.CreateFormulaVersion("青釉", "v2", []string{"低温区", "高温区"})
	fv2, _ = s.PublishFormulaVersion(fv2.ID)

	// 查询当前有效配方应为版本2
	current := s.GetCurrentFormulaVersions()
	if len(current) != 1 {
		t.Fatalf("当前有效配方数量应为1，实际 %d", len(current))
	}
	if current[0].ID != fv2.ID {
		t.Fatalf("当前有效配方应为 v2，实际 %v", current[0].ID)
	}
	fv1, _ = s.store.GetFormulaVersion(fv1.ID)
	if fv1.Status != domain.FormulaStatusSuperseded {
		t.Fatalf("版本1应被标记为 superseded，实际 %v", fv1.Status)
	}
	if _, err := s.CreateBatch(fv1.ID); err != domain.ErrFormulaVersionNotPublished {
		t.Fatalf("新批次不应继续绑定已取代版本，实际 %v", err)
	}

	// 旧批次仍引用版本1，登记试烧并提交复核应使用版本1的必需温区（仅低温区）
	_, err := s.RecordFiring(batch.ID, bottle.ID, "低温区", 1200, domain.FireResultPass)
	if err != nil {
		t.Fatalf("登记低温区失败: %v", err)
	}
	// 尝试登记高温区（版本1未要求），应失败
	_, err = s.RecordFiring(batch.ID, bottle.ID, "高温区", 1300, domain.FireResultPass)
	if err != domain.ErrZoneNotRequired {
		t.Fatalf("预期温区不匹配错误，实际 %v", err)
	}
	// 提交复核应成功（因为版本1只需低温区）
	_, err = s.SubmitReview(batch.ID)
	if err != nil {
		t.Fatalf("提交复核应成功，实际 %v", err)
	}
}

func TestCompoundConstraintAndPendingSummary(t *testing.T) {
	s := setupService()
	// 两个配方，各创建批次
	fvA, _ := s.CreateFormulaVersion("青釉", "A", []string{"低温区", "中温区"})
	fvA, _ = s.PublishFormulaVersion(fvA.ID)
	batchA, _ := s.CreateBatch(fvA.ID)
	bottleA, _ := s.AddSampleBottle(batchA.ID, "A-1")
	// 只登记低温区合格
	_, _ = s.RecordFiring(batchA.ID, bottleA.ID, "低温区", 1200, domain.FireResultPass)

	fvB, _ := s.CreateFormulaVersion("白釉", "B", []string{"高温区"})
	fvB, _ = s.PublishFormulaVersion(fvB.ID)
	batchB, _ := s.CreateBatch(fvB.ID)
	bottleB, _ := s.AddSampleBottle(batchB.ID, "B-1")
	// 登记高温区不合格（缺失合格记录）
	_, _ = s.RecordFiring(batchB.ID, bottleB.ID, "高温区", 1300, domain.FireResultFail)

	// 查询待办摘要
	summary := s.GetPendingBatchesSummary()
	if len(summary) != 2 {
		t.Fatalf("待办摘要数量应为2，实际 %d", len(summary))
	}
	// 按 Go 字符串升序，白釉在青釉之前。
	if summary[0].FormulaName != "白釉" || summary[1].FormulaName != "青釉" {
		t.Fatalf("排序错误: %+v", summary)
	}
	// 白釉批次缺失高温区（因为不合格记录不算合格）
	if len(summary[0].MissingZones) != 1 || summary[0].MissingZones[0] != "高温区" {
		t.Fatalf("白釉批次缺失温区错误: %v", summary[0].MissingZones)
	}
	// 青釉批次缺失中温区
	if len(summary[1].MissingZones) != 1 || summary[1].MissingZones[0] != "中温区" {
		t.Fatalf("青釉批次缺失温区错误: %v", summary[1].MissingZones)
	}
}

func TestStoreIsolationAndInputNormalization(t *testing.T) {
	s := setupService()
	zones := []string{" 低温区 ", "低温区", "高温区"}
	fv, err := s.CreateFormulaVersion(" 青釉 ", " 说明 ", zones)
	if err != nil {
		t.Fatal(err)
	}
	zones[0] = "被篡改"
	fv.RequiredZones[0] = "被篡改"
	stored, _ := s.store.GetFormulaVersion(fv.ID)
	if stored.FormulaName != "青釉" || stored.Description != "说明" {
		t.Fatalf("文本未正常归一化: %+v", stored)
	}
	if len(stored.RequiredZones) != 2 || stored.RequiredZones[0] != "低温区" {
		t.Fatalf("温区去重或拷贝隔离失败: %v", stored.RequiredZones)
	}
	stored.RequiredZones[0] = "再次篡改"
	again, _ := s.store.GetFormulaVersion(fv.ID)
	if again.RequiredZones[0] != "低温区" {
		t.Fatalf("查询结果可修改内部状态: %v", again.RequiredZones)
	}
	if _, err := s.CreateFormulaVersion(" ", "", []string{" ", ""}); err != domain.ErrInvalidInput {
		t.Fatalf("空白输入应被拒绝，实际 %v", err)
	}
}

func TestMultipleBottlesAndPendingLifecycle(t *testing.T) {
	s := setupService()
	fv, _ := s.CreateFormulaVersion("青釉", "", []string{"低温区", "高温区"})
	fv, _ = s.PublishFormulaVersion(fv.ID)
	batch, _ := s.CreateBatch(fv.ID)

	summary := s.GetPendingBatchesSummary()
	if len(summary) != 1 || len(summary[0].MissingZones) != 2 {
		t.Fatalf("未留样批次应出现在待办中: %+v", summary)
	}
	bottle1, err := s.AddSampleBottle(batch.ID, "S-1")
	if err != nil {
		t.Fatal(err)
	}
	bottle2, err := s.AddSampleBottle(batch.ID, "S-2")
	if err != nil {
		t.Fatalf("同批次第二个留样瓶应可创建: %v", err)
	}
	if bottle1.ID == bottle2.ID {
		t.Fatal("留样瓶 ID 不应重复")
	}
	if _, err := s.AddSampleBottle(batch.ID, "S-2"); err != domain.ErrSampleBottleCodeExists {
		t.Fatalf("同批次重复瓶码应被拒绝，实际 %v", err)
	}
	summary = s.GetPendingBatchesSummary()
	if len(summary) != 1 || len(summary[0].MissingZones) != 2 {
		t.Fatalf("已留样未试烧批次应保留在待办中: %+v", summary)
	}
	if _, err := s.RecordFiring(batch.ID, bottle1.ID, "低温区", -1, domain.FireResultPass); err != domain.ErrInvalidInput {
		t.Fatalf("非正温度应被拒绝，实际 %v", err)
	}
}

func TestConcurrentPublicationAndConclusionAreAtomic(t *testing.T) {
	s := setupService()
	fv1, _ := s.CreateFormulaVersion("青釉", "v1", []string{"低温区"})
	fv2, _ := s.CreateFormulaVersion("青釉", "v2", []string{"低温区"})
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, id := range []string{fv1.ID, fv2.ID} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			<-start
			_, _ = s.PublishFormulaVersion(id)
		}(id)
	}
	close(start)
	wg.Wait()
	published := 0
	for _, fv := range s.store.ListFormulaVersions() {
		if fv.Status == domain.FormulaStatusPublished {
			published++
		}
	}
	if published != 1 {
		t.Fatalf("并发发布后应只有一个当前版本，实际 %d", published)
	}

	current := s.GetCurrentFormulaVersions()[0]
	batch, _ := s.CreateBatch(current.ID)
	bottle, _ := s.AddSampleBottle(batch.ID, "S-1")
	_, _ = s.RecordFiring(batch.ID, bottle.ID, "低温区", 1200, domain.FireResultPass)
	_, _ = s.SubmitReview(batch.ID)
	start = make(chan struct{})
	results := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			conclusion := "approved"
			if i%2 == 1 {
				conclusion = "rejected"
			}
			_, err := s.ConcludeReview(batch.ID, conclusion, "", "复核员")
			results <- err
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("并发放行只能有一次成功，实际 %d", successes)
	}
	if got := s.store.ListConclusionsByBatch(batch.ID); len(got) != 1 {
		t.Fatalf("并发放行不应创建多个结论: %d", len(got))
	}
}

func TestConclusionHistoryAndStablePendingOrder(t *testing.T) {
	s := setupService()
	fv, _ := s.CreateFormulaVersion("青釉", "", []string{"低温区"})
	fv, _ = s.PublishFormulaVersion(fv.ID)
	createdAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.store.SaveBatch(&domain.ProductionBatch{ID: "B-2", FormulaName: fv.FormulaName, FormulaVersionID: fv.ID, FormulaVersion: fv.Version, Status: domain.BatchStatusCreated, CreatedAt: createdAt})
	s.store.SaveBatch(&domain.ProductionBatch{ID: "B-1", FormulaName: fv.FormulaName, FormulaVersionID: fv.ID, FormulaVersion: fv.Version, Status: domain.BatchStatusCreated, CreatedAt: createdAt})
	summary := s.GetPendingBatchesSummary()
	if len(summary) != 2 || summary[0].BatchID != "B-1" || summary[1].BatchID != "B-2" {
		t.Fatalf("相同排序键应按批次 ID 稳定排序: %+v", summary)
	}

	batch, _ := s.CreateBatch(fv.ID)
	bottle, _ := s.AddSampleBottle(batch.ID, "S-1")
	_, _ = s.RecordFiring(batch.ID, bottle.ID, "低温区", 1200, domain.FireResultPass)
	_, _ = s.SubmitReview(batch.ID)
	first, _ := s.ConcludeReview(batch.ID, "approved", "", "王工")
	if err := s.RevokeConclusion(first.ID); err != nil {
		t.Fatal(err)
	}
	second, err := s.ConcludeReview(batch.ID, "rejected", "复审后拒绝", "李工")
	if err != nil {
		t.Fatal(err)
	}
	history, err := s.ListConclusionsByBatch(batch.ID)
	if err != nil || len(history) != 2 {
		t.Fatalf("结论历史不完整: history=%+v err=%v", history, err)
	}
	if history[0].ID != first.ID || history[0].Active || history[1].ID != second.ID || !history[1].Active {
		t.Fatalf("撤回历史或新结论状态错误: %+v", history)
	}
}

// TestPendingSummaryBindsToBatchFormulaVersion 验证待办摘要的缺失温区按批次建批时
// 绑定的配方版本计算，而非当前最新已发布版本；新旧版本的批次互不影响。
func TestPendingSummaryBindsToBatchFormulaVersion(t *testing.T) {
	s := setupService()
	// 青釉 v1：仅要求低温区，发布后建批 B1
	fv1, _ := s.CreateFormulaVersion("青釉", "v1 仅低温区", []string{"低温区"})
	fv1, _ = s.PublishFormulaVersion(fv1.ID)
	batch1, _ := s.CreateBatch(fv1.ID)
	bottle1, _ := s.AddSampleBottle(batch1.ID, "B1-1")
	// 在 B1 试烧前发布 v2：新增高温区，v1 被取代
	fv2, _ := s.CreateFormulaVersion("青釉", "v2 新增高温区", []string{"低温区", "高温区"})
	fv2, _ = s.PublishFormulaVersion(fv2.ID)
	// 新批次 B2 绑定 v2
	batch2, _ := s.CreateBatch(fv2.ID)
	bottle2, _ := s.AddSampleBottle(batch2.ID, "B2-1")

	// B1 仅登记低温区合格（v1 不要求高温区）
	if _, err := s.RecordFiring(batch1.ID, bottle1.ID, "低温区", 1200, domain.FireResultPass); err != nil {
		t.Fatalf("B1 登记低温区失败: %v", err)
	}
	// B2 也登记低温区合格，但高温区仍缺
	if _, err := s.RecordFiring(batch2.ID, bottle2.ID, "低温区", 1200, domain.FireResultPass); err != nil {
		t.Fatalf("B2 登记低温区失败: %v", err)
	}

	summary := s.GetPendingBatchesSummary()
	// 两个批次都未完成，按批次创建时间先后为 B1、B2
	if len(summary) != 2 {
		t.Fatalf("待办摘要数量应为2，实际 %d", len(summary))
	}
	if summary[0].BatchID != batch1.ID || summary[1].BatchID != batch2.ID {
		t.Fatalf("批次顺序错误: %+v", summary)
	}

	// B1 绑定 v1（仅低温区，已合格）→ 不应有缺失温区。
	// 旧版本按建批时绑定计算，v2 新增的高温区不得算到 B1 头上。
	if len(summary[0].MissingZones) != 0 {
		t.Fatalf("B1 应无缺失温区（按 v1 计算），实际 %v", summary[0].MissingZones)
	}
	if summary[0].Version != fv1.Version {
		t.Fatalf("B1 版本号应为 v1(%d)，实际 %d", fv1.Version, summary[0].Version)
	}

	// B2 绑定 v2（低温区已合格，高温区缺失）→ 仅缺高温区
	if len(summary[1].MissingZones) != 1 || summary[1].MissingZones[0] != "高温区" {
		t.Fatalf("B2 缺失温区应仅高温区（按 v2 计算），实际 %v", summary[1].MissingZones)
	}
	if summary[1].Version != fv2.Version {
		t.Fatalf("B2 版本号应为 v2(%d)，实际 %d", fv2.Version, summary[1].Version)
	}

	// 新批次补齐高温区只改变 B2 自身的摘要，不影响旧批次 B1 的缺失温区，
	// 证明新旧版本的批次互不影响。两批次均未放行，故仍都在待办中。
	if _, err := s.RecordFiring(batch2.ID, bottle2.ID, "高温区", 1300, domain.FireResultPass); err != nil {
		t.Fatalf("B2 登记高温区失败: %v", err)
	}
	summary = s.GetPendingBatchesSummary()
	if len(summary) != 2 {
		t.Fatalf("两批次均未放行，待办数量应仍为2，实际 %d", len(summary))
	}
	// B1 仍按 v1 计算，缺失温区保持为空，不因 B2 的试烧而改变
	if summary[0].BatchID != batch1.ID || len(summary[0].MissingZones) != 0 {
		t.Fatalf("B1 缺失温区应保持为空（不受 B2 影响），实际 %v", summary[0].MissingZones)
	}
	// B2 按 v2 计算，高温区补齐后缺失温区为空
	if summary[1].BatchID != batch2.ID || len(summary[1].MissingZones) != 0 {
		t.Fatalf("B2 缺失温区应已为空（按 v2 计算），实际 %v", summary[1].MissingZones)
	}
}
