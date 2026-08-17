package service

import (
	"math"
	"sort"
	"strings"
	"time"

	"ceramic-glaze-retention/internal/domain"
	"ceramic-glaze-retention/internal/store"
)

type Service struct {
	store *store.MemoryStore
}

func NewService(s *store.MemoryStore) *Service {
	return &Service{store: s}
}

// CreateFormulaVersion 创建配方版本草稿
func (s *Service) CreateFormulaVersion(formulaName, description string, requiredZones []string) (*domain.FormulaVersion, error) {
	formulaName = strings.TrimSpace(formulaName)
	description = strings.TrimSpace(description)
	requiredZones = normalizeUnique(requiredZones)
	if formulaName == "" || len(requiredZones) == 0 {
		return nil, domain.ErrInvalidInput
	}
	return s.store.CreateFormulaVersion(formulaName, description, requiredZones, time.Now()), nil
}

// PublishFormulaVersion 发布配方版本，使同一配方的其他已发布版本变为 superseded
func (s *Service) PublishFormulaVersion(id string) (*domain.FormulaVersion, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, domain.ErrInvalidInput
	}
	return s.store.PublishFormulaVersion(id, time.Now())
}

// GetCurrentFormulaVersions 返回每个配方名称的最新已发布版本
func (s *Service) GetCurrentFormulaVersions() []*domain.FormulaVersion {
	snapshot := s.store.Snapshot()
	currentMap := make(map[string]*domain.FormulaVersion)
	for _, fv := range snapshot.FormulaVersions {
		if fv.Status != domain.FormulaStatusPublished {
			continue
		}
		if existing, ok := currentMap[fv.FormulaName]; !ok || fv.Version > existing.Version {
			currentMap[fv.FormulaName] = fv
		}
	}
	result := make([]*domain.FormulaVersion, 0, len(currentMap))
	for _, fv := range currentMap {
		result = append(result, fv)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].FormulaName < result[j].FormulaName
	})
	return result
}

// CreateBatch 创建批次，只能引用已发布的配方版本
func (s *Service) CreateBatch(formulaVersionID string) (*domain.ProductionBatch, error) {
	formulaVersionID = strings.TrimSpace(formulaVersionID)
	if formulaVersionID == "" {
		return nil, domain.ErrInvalidInput
	}
	return s.store.CreateBatch(formulaVersionID, time.Now())
}

// AddSampleBottle 为批次添加留样瓶，批次状态从 created 变为 sampled
func (s *Service) AddSampleBottle(batchID, code string) (*domain.SampleBottle, error) {
	batchID = strings.TrimSpace(batchID)
	code = strings.TrimSpace(code)
	if batchID == "" || code == "" {
		return nil, domain.ErrInvalidInput
	}
	return s.store.AddSampleBottle(batchID, code, time.Now())
}

// RecordFiring 登记试烧记录，校验瓶归属、温区匹配，批次状态变为 testing
func (s *Service) RecordFiring(batchID, bottleID, zone string, temperature float64, result domain.FireResult) (*domain.FiringRecord, error) {
	batchID = strings.TrimSpace(batchID)
	bottleID = strings.TrimSpace(bottleID)
	zone = strings.TrimSpace(zone)
	if batchID == "" || bottleID == "" || zone == "" || temperature <= 0 || math.IsNaN(temperature) || math.IsInf(temperature, 0) ||
		(result != domain.FireResultPass && result != domain.FireResultFail) {
		return nil, domain.ErrInvalidInput
	}
	return s.store.RecordFiring(batchID, bottleID, zone, temperature, result, time.Now())
}

// SubmitReview 提交复核，要求所有必需温区均有合格记录
func (s *Service) SubmitReview(batchID string) (*domain.ProductionBatch, error) {
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return nil, domain.ErrInvalidInput
	}
	return s.store.SubmitReview(batchID)
}

// ConcludeReview 发布放行结论，批次状态变为 released 或 rejected
func (s *Service) ConcludeReview(batchID, conclusion, note, reviewer string) (*domain.ReleaseConclusion, error) {
	batchID = strings.TrimSpace(batchID)
	conclusion = strings.TrimSpace(conclusion)
	note = strings.TrimSpace(note)
	reviewer = strings.TrimSpace(reviewer)
	if conclusion != "approved" && conclusion != "rejected" {
		return nil, domain.ErrInvalidInput
	}
	if batchID == "" || reviewer == "" {
		return nil, domain.ErrInvalidInput
	}
	return s.store.ConcludeReview(batchID, conclusion, note, reviewer, time.Now())
}

// RevokeConclusion 撤回放行结论，保留历史，批次回到 review_submitted
func (s *Service) RevokeConclusion(conclusionID string) error {
	conclusionID = strings.TrimSpace(conclusionID)
	if conclusionID == "" {
		return domain.ErrInvalidInput
	}
	return s.store.RevokeConclusion(conclusionID)
}

func (s *Service) ListConclusionsByBatch(batchID string) ([]*domain.ReleaseConclusion, error) {
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return nil, domain.ErrInvalidInput
	}
	if _, ok := s.store.GetBatch(batchID); !ok {
		return nil, domain.ErrBatchNotFound
	}
	return s.store.ListConclusionsByBatch(batchID), nil
}

// GetPendingBatchesSummary 返回待处理批次摘要，按配方、批次时间排序，包含缺失温区
func (s *Service) GetPendingBatchesSummary() []PendingBatchSummary {
	snapshot := s.store.Snapshot()
	currentFormulaVersions := make(map[string]*domain.FormulaVersion)
	for _, formulaVersion := range snapshot.FormulaVersions {
		if formulaVersion.Status == domain.FormulaStatusPublished {
			currentFormulaVersions[formulaVersion.FormulaName] = formulaVersion
		}
	}
	activeConclusions := make(map[string]bool)
	for _, conclusion := range snapshot.Conclusions {
		if conclusion.Active {
			activeConclusions[conclusion.BatchID] = true
		}
	}
	passZonesByBatch := make(map[string]map[string]bool)
	for _, record := range snapshot.FiringRecords {
		if record.Result != domain.FireResultPass {
			continue
		}
		if passZonesByBatch[record.BatchID] == nil {
			passZonesByBatch[record.BatchID] = make(map[string]bool)
		}
		passZonesByBatch[record.BatchID][record.Zone] = true
	}
	result := make([]PendingBatchSummary, 0)
	for _, batch := range snapshot.Batches {
		if batch.Status == domain.BatchStatusReleased || batch.Status == domain.BatchStatusRejected {
			continue
		}
		if activeConclusions[batch.ID] {
			continue
		}
		fv, ok := currentFormulaVersions[batch.FormulaName]
		if !ok {
			continue
		}
		var missingZones []string
		for _, zone := range fv.RequiredZones {
			if !passZonesByBatch[batch.ID][zone] {
				missingZones = append(missingZones, zone)
			}
		}
		sort.Strings(missingZones)
		result = append(result, PendingBatchSummary{
			BatchID:      batch.ID,
			FormulaName:  batch.FormulaName,
			Version:      batch.FormulaVersion,
			BatchTime:    batch.CreatedAt,
			MissingZones: missingZones,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].FormulaName != result[j].FormulaName {
			return result[i].FormulaName < result[j].FormulaName
		}
		if !result[i].BatchTime.Equal(result[j].BatchTime) {
			return result[i].BatchTime.Before(result[j].BatchTime)
		}
		return result[i].BatchID < result[j].BatchID
	})
	return result
}

func normalizeUnique(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// PendingBatchSummary 待处理批次摘要
type PendingBatchSummary struct {
	BatchID      string    `json:"batch_id"`
	FormulaName  string    `json:"formula_name"`
	Version      int       `json:"version"`
	BatchTime    time.Time `json:"batch_time"`
	MissingZones []string  `json:"missing_zones"`
}
