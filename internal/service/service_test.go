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

// TestPublishSupersededVersionLeavesCurrentUnchanged 回归测试：
// 青釉第二版已发布生效后，再尝试发布被取代的第一版会正常返回失败，
// 但失败请求不应改变任何版本状态——当前已发布的第二版必须保持 published，
// 仍可被查询为当前版本，并仍可创建生产批次。
func TestPublishSupersededVersionLeavesCurrentUnchanged(t *testing.T) {
	s := setupService()
	// 创建并发布版本1
	fv1, err := s.CreateFormulaVersion("青釉", "v1", []string{"低温区"})
	if err != nil {
		t.Fatal(err)
	}
	fv1, err = s.PublishFormulaVersion(fv1.ID)
	if err != nil {
		t.Fatalf("发布版本1失败: %v", err)
	}
	// 创建并发布版本2，版本1应被取代
	fv2, err := s.CreateFormulaVersion("青釉", "v2", []string{"低温区", "高温区"})
	if err != nil {
		t.Fatal(err)
	}
	fv2, err = s.PublishFormulaVersion(fv2.ID)
	if err != nil {
		t.Fatalf("发布版本2失败: %v", err)
	}

	// 尝试再次发布已被取代的版本1，应正常返回失败
	_, err = s.PublishFormulaVersion(fv1.ID)
	if err != domain.ErrFormulaVersionAlreadySuperseded {
		t.Fatalf("再次发布被取代版本应返回 %v，实际 %v", domain.ErrFormulaVersionAlreadySuperseded, err)
	}

	// 关键断言：失败后版本2必须仍为 published，未被破坏
	fv2After, _ := s.store.GetFormulaVersion(fv2.ID)
	if fv2After.Status != domain.FormulaStatusPublished {
		t.Fatalf("失败请求不应改变当前已发布版本状态，版本2应为 published，实际 %v", fv2After.Status)
	}
	// 当前版本列表不应变空，仍应返回版本2
	current := s.GetCurrentFormulaVersions()
	if len(current) != 1 || current[0].ID != fv2.ID {
		t.Fatalf("失败后当前有效版本应仍为版本2，实际 %+v", current)
	}
	// 版本2仍可创建生产批次
	if _, err := s.CreateBatch(fv2.ID); err != nil {
		t.Fatalf("失败后版本2应仍可创建生产批次，实际 %v", err)
	}
	// 版本1仍为 superseded，未被误改回其他状态
	fv1After, _ := s.store.GetFormulaVersion(fv1.ID)
	if fv1After.Status != domain.FormulaStatusSuperseded {
		t.Fatalf("版本1状态应保持 superseded，实际 %v", fv1After.Status)
	}
}

// TestRepublishCurrentVersionLeavesOthersUnchanged 回归测试：
// 重复发布当前已发布版本应返回失败，且不触发对同配方其他版本的副作用。
func TestRepublishCurrentVersionLeavesOthersUnchanged(t *testing.T) {
	s := setupService()
	fv1, _ := s.CreateFormulaVersion("青釉", "v1", []string{"低温区"})
	fv1, _ = s.PublishFormulaVersion(fv1.ID)
	fv2, _ := s.CreateFormulaVersion("青釉", "v2", []string{"低温区"})
	fv2, _ = s.PublishFormulaVersion(fv2.ID)
	// fv1 已被取代，fv2 为当前已发布版本

	// 重复发布当前版本2，应失败
	_, err := s.PublishFormulaVersion(fv2.ID)
	if err != domain.ErrFormulaVersionAlreadyPublished {
		t.Fatalf("重复发布当前版本应返回 %v，实际 %v", domain.ErrFormulaVersionAlreadyPublished, err)
	}
	// 版本1、版本2 状态都不应被改动
	fv1After, _ := s.store.GetFormulaVersion(fv1.ID)
	fv2After, _ := s.store.GetFormulaVersion(fv2.ID)
	if fv1After.Status != domain.FormulaStatusSuperseded {
		t.Fatalf("版本1状态不应被改动，实际 %v", fv1After.Status)
	}
	if fv2After.Status != domain.FormulaStatusPublished {
		t.Fatalf("版本2状态不应被改动，实际 %v", fv2After.Status)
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
