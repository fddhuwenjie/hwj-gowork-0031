package store

import (
	"sort"
	"sync"
	"time"

	"ceramic-glaze-retention/internal/domain"
)

// MemoryStore 在单个锁内完成每次业务状态转换。
type MemoryStore struct {
	mu              sync.RWMutex
	formulaVersions map[string]*domain.FormulaVersion
	batches         map[string]*domain.ProductionBatch
	bottles         map[string]*domain.SampleBottle
	firingRecords   map[string]*domain.FiringRecord
	conclusions     map[string]*domain.ReleaseConclusion
	nextID          uint64
	formulaNameSeq  map[string]int
}

type Snapshot struct {
	FormulaVersions map[string]*domain.FormulaVersion
	Batches         []*domain.ProductionBatch
	FiringRecords   []*domain.FiringRecord
	Conclusions     []*domain.ReleaseConclusion
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		formulaVersions: make(map[string]*domain.FormulaVersion),
		batches:         make(map[string]*domain.ProductionBatch),
		bottles:         make(map[string]*domain.SampleBottle),
		firingRecords:   make(map[string]*domain.FiringRecord),
		conclusions:     make(map[string]*domain.ReleaseConclusion),
		formulaNameSeq:  make(map[string]int),
	}
}

func (s *MemoryStore) nextIDLocked(prefix string) string {
	s.nextID++
	return prefix + "-" + uitoa(s.nextID)
}

func (s *MemoryStore) GenerateID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nextIDLocked(prefix)
}

func uitoa(n uint64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func (s *MemoryStore) NextFormulaVersion(formulaName string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.formulaNameSeq[formulaName]++
	return s.formulaNameSeq[formulaName]
}

func cloneFormulaVersion(fv *domain.FormulaVersion) *domain.FormulaVersion {
	if fv == nil {
		return nil
	}
	cp := *fv
	cp.RequiredZones = append([]string(nil), fv.RequiredZones...)
	if fv.PublishedAt != nil {
		publishedAt := *fv.PublishedAt
		cp.PublishedAt = &publishedAt
	}
	return &cp
}

func cloneBatch(batch *domain.ProductionBatch) *domain.ProductionBatch {
	if batch == nil {
		return nil
	}
	cp := *batch
	return &cp
}

func cloneBottle(bottle *domain.SampleBottle) *domain.SampleBottle {
	if bottle == nil {
		return nil
	}
	cp := *bottle
	return &cp
}

func cloneFiringRecord(record *domain.FiringRecord) *domain.FiringRecord {
	if record == nil {
		return nil
	}
	cp := *record
	return &cp
}

func cloneConclusion(conclusion *domain.ReleaseConclusion) *domain.ReleaseConclusion {
	if conclusion == nil {
		return nil
	}
	cp := *conclusion
	return &cp
}

func (s *MemoryStore) CreateFormulaVersion(formulaName, description string, requiredZones []string, now time.Time) *domain.FormulaVersion {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.formulaNameSeq[formulaName]++
	fv := &domain.FormulaVersion{
		ID:            s.nextIDLocked("FV"),
		FormulaName:   formulaName,
		Version:       s.formulaNameSeq[formulaName],
		Status:        domain.FormulaStatusDraft,
		Description:   description,
		RequiredZones: append([]string(nil), requiredZones...),
		CreatedAt:     now,
	}
	s.formulaVersions[fv.ID] = fv
	return cloneFormulaVersion(fv)
}

func (s *MemoryStore) PublishFormulaVersion(id string, now time.Time) (*domain.FormulaVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fv, ok := s.formulaVersions[id]
	if !ok {
		return nil, domain.ErrFormulaVersionNotFound
	}
	switch fv.Status {
	case domain.FormulaStatusPublished:
		return nil, domain.ErrFormulaVersionAlreadyPublished
	case domain.FormulaStatusSuperseded:
		return nil, domain.ErrFormulaVersionAlreadySuperseded
	}
	for _, other := range s.formulaVersions {
		if other.ID != fv.ID && other.FormulaName == fv.FormulaName && other.Status == domain.FormulaStatusPublished {
			other.Status = domain.FormulaStatusSuperseded
		}
	}
	fv.Status = domain.FormulaStatusPublished
	fv.PublishedAt = &now
	return cloneFormulaVersion(fv), nil
}

func (s *MemoryStore) CreateBatch(formulaVersionID string, now time.Time) (*domain.ProductionBatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fv, ok := s.formulaVersions[formulaVersionID]
	if !ok {
		return nil, domain.ErrFormulaVersionNotFound
	}
	if fv.Status != domain.FormulaStatusPublished {
		return nil, domain.ErrFormulaVersionNotPublished
	}
	batch := &domain.ProductionBatch{
		ID:               s.nextIDLocked("B"),
		FormulaName:      fv.FormulaName,
		FormulaVersionID: fv.ID,
		FormulaVersion:   fv.Version,
		Status:           domain.BatchStatusCreated,
		CreatedAt:        now,
	}
	s.batches[batch.ID] = batch
	return cloneBatch(batch), nil
}

func (s *MemoryStore) AddSampleBottle(batchID, code string, now time.Time) (*domain.SampleBottle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	batch, ok := s.batches[batchID]
	if !ok {
		return nil, domain.ErrBatchNotFound
	}
	if batch.Status != domain.BatchStatusCreated && batch.Status != domain.BatchStatusSampled {
		return nil, domain.ErrBatchStatusNotAllowed
	}
	for _, existing := range s.bottles {
		if existing.BatchID == batchID && existing.Code == code {
			return nil, domain.ErrSampleBottleCodeExists
		}
	}
	bottle := &domain.SampleBottle{
		ID:        s.nextIDLocked("S"),
		BatchID:   batchID,
		Code:      code,
		CreatedAt: now,
	}
	s.bottles[bottle.ID] = bottle
	batch.Status = domain.BatchStatusSampled
	return cloneBottle(bottle), nil
}

func (s *MemoryStore) RecordFiring(batchID, bottleID, zone string, temperature float64, result domain.FireResult, now time.Time) (*domain.FiringRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	batch, ok := s.batches[batchID]
	if !ok {
		return nil, domain.ErrBatchNotFound
	}
	if batch.Status != domain.BatchStatusSampled && batch.Status != domain.BatchStatusTesting && batch.Status != domain.BatchStatusReviewSubmitted {
		return nil, domain.ErrBatchStatusNotAllowed
	}
	bottle, ok := s.bottles[bottleID]
	if !ok {
		return nil, domain.ErrSampleBottleNotFound
	}
	bottleBatch, ok := s.batches[bottle.BatchID]
	if !ok {
		return nil, domain.ErrBatchNotFound
	}
	if bottleBatch.FormulaVersionID != batch.FormulaVersionID {
		return nil, domain.ErrSampleBottleBatchMismatch
	}
	fv, ok := s.formulaVersions[batch.FormulaVersionID]
	if !ok {
		return nil, domain.ErrFormulaVersionNotFound
	}
	if !contains(fv.RequiredZones, zone) {
		return nil, domain.ErrZoneNotRequired
	}
	record := &domain.FiringRecord{
		ID:          s.nextIDLocked("FR"),
		BottleID:    bottleID,
		BatchID:     batchID,
		Zone:        zone,
		Temperature: temperature,
		Result:      result,
		RecordedAt:  now,
	}
	s.firingRecords[record.ID] = record
	if batch.Status == domain.BatchStatusSampled {
		batch.Status = domain.BatchStatusTesting
	}
	return cloneFiringRecord(record), nil
}

func (s *MemoryStore) SubmitReview(batchID string) (*domain.ProductionBatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	batch, ok := s.batches[batchID]
	if !ok {
		return nil, domain.ErrBatchNotFound
	}
	if batch.Status != domain.BatchStatusTesting && batch.Status != domain.BatchStatusReviewSubmitted {
		return nil, domain.ErrBatchStatusNotAllowed
	}
	fv, ok := s.formulaVersions[batch.FormulaVersionID]
	if !ok {
		return nil, domain.ErrFormulaVersionNotFound
	}
	passZones := make(map[string]bool)
	for _, record := range s.firingRecords {
		if record.BatchID == batchID && record.Result == domain.FireResultPass {
			passZones[record.Zone] = true
		}
	}
	for _, zone := range fv.RequiredZones {
		if !passZones[zone] {
			return nil, domain.ErrRequiredZonesNotSatisfied
		}
	}
	batch.Status = domain.BatchStatusReviewSubmitted
	return cloneBatch(batch), nil
}

func (s *MemoryStore) ConcludeReview(batchID, conclusion, note, reviewer string, now time.Time) (*domain.ReleaseConclusion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	batch, ok := s.batches[batchID]
	if !ok {
		return nil, domain.ErrBatchNotFound
	}
	if batch.Status != domain.BatchStatusReviewSubmitted {
		return nil, domain.ErrBatchStatusNotAllowed
	}
	for _, existing := range s.conclusions {
		if existing.BatchID == batchID && existing.Active {
			return nil, domain.ErrActiveConclusionExists
		}
	}
	conclusionRecord := &domain.ReleaseConclusion{
		ID:         s.nextIDLocked("C"),
		BatchID:    batchID,
		Conclusion: conclusion,
		Note:       note,
		ReviewedAt: now,
		Reviewer:   reviewer,
		Active:     true,
	}
	s.conclusions[conclusionRecord.ID] = conclusionRecord
	if conclusion == "approved" {
		batch.Status = domain.BatchStatusReleased
	} else {
		batch.Status = domain.BatchStatusRejected
	}
	return cloneConclusion(conclusionRecord), nil
}

func (s *MemoryStore) RevokeConclusion(conclusionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	conclusion, ok := s.conclusions[conclusionID]
	if !ok {
		return domain.ErrConclusionNotFound
	}
	if !conclusion.Active {
		return domain.ErrConclusionAlreadyRevoked
	}
	batch, ok := s.batches[conclusion.BatchID]
	if !ok {
		return domain.ErrBatchNotFound
	}
	conclusion.Active = false
	batch.Status = domain.BatchStatusReviewSubmitted
	return nil
}

func (s *MemoryStore) SaveFormulaVersion(fv *domain.FormulaVersion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.formulaVersions[fv.ID] = cloneFormulaVersion(fv)
}

func (s *MemoryStore) GetFormulaVersion(id string) (*domain.FormulaVersion, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fv, ok := s.formulaVersions[id]
	return cloneFormulaVersion(fv), ok
}

func (s *MemoryStore) ListFormulaVersions() []*domain.FormulaVersion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]*domain.FormulaVersion, 0, len(s.formulaVersions))
	for _, fv := range s.formulaVersions {
		list = append(list, cloneFormulaVersion(fv))
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].FormulaName != list[j].FormulaName {
			return list[i].FormulaName < list[j].FormulaName
		}
		return list[i].Version > list[j].Version
	})
	return list
}

func (s *MemoryStore) SaveBatch(batch *domain.ProductionBatch) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.batches[batch.ID] = cloneBatch(batch)
}

func (s *MemoryStore) GetBatch(id string) (*domain.ProductionBatch, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	batch, ok := s.batches[id]
	return cloneBatch(batch), ok
}

func (s *MemoryStore) ListBatches() []*domain.ProductionBatch {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]*domain.ProductionBatch, 0, len(s.batches))
	for _, batch := range s.batches {
		list = append(list, cloneBatch(batch))
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.Before(list[j].CreatedAt)
		}
		return list[i].ID < list[j].ID
	})
	return list
}

func (s *MemoryStore) SaveBottle(bottle *domain.SampleBottle) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bottles[bottle.ID] = cloneBottle(bottle)
}

func (s *MemoryStore) GetBottle(id string) (*domain.SampleBottle, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	bottle, ok := s.bottles[id]
	return cloneBottle(bottle), ok
}

func (s *MemoryStore) ListBottlesByBatch(batchID string) []*domain.SampleBottle {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]*domain.SampleBottle, 0)
	for _, bottle := range s.bottles {
		if bottle.BatchID == batchID {
			list = append(list, cloneBottle(bottle))
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

func (s *MemoryStore) SaveFiringRecord(record *domain.FiringRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.firingRecords[record.ID] = cloneFiringRecord(record)
}

func (s *MemoryStore) ListFiringRecordsByBatch(batchID string) []*domain.FiringRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]*domain.FiringRecord, 0)
	for _, record := range s.firingRecords {
		if record.BatchID == batchID {
			list = append(list, cloneFiringRecord(record))
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].RecordedAt.Equal(list[j].RecordedAt) {
			return list[i].RecordedAt.Before(list[j].RecordedAt)
		}
		return list[i].ID < list[j].ID
	})
	return list
}

func (s *MemoryStore) SaveConclusion(conclusion *domain.ReleaseConclusion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conclusions[conclusion.ID] = cloneConclusion(conclusion)
}

func (s *MemoryStore) GetConclusion(id string) (*domain.ReleaseConclusion, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	conclusion, ok := s.conclusions[id]
	return cloneConclusion(conclusion), ok
}

func (s *MemoryStore) ListConclusionsByBatch(batchID string) []*domain.ReleaseConclusion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]*domain.ReleaseConclusion, 0)
	for _, conclusion := range s.conclusions {
		if conclusion.BatchID == batchID {
			list = append(list, cloneConclusion(conclusion))
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].ReviewedAt.Equal(list[j].ReviewedAt) {
			return list[i].ReviewedAt.Before(list[j].ReviewedAt)
		}
		return list[i].ID < list[j].ID
	})
	return list
}

func (s *MemoryStore) GetActiveConclusionByBatch(batchID string) (*domain.ReleaseConclusion, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, conclusion := range s.conclusions {
		if conclusion.BatchID == batchID && conclusion.Active {
			return cloneConclusion(conclusion), true
		}
	}
	return nil, false
}

func (s *MemoryStore) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot := Snapshot{
		FormulaVersions: make(map[string]*domain.FormulaVersion, len(s.formulaVersions)),
		Batches:         make([]*domain.ProductionBatch, 0, len(s.batches)),
		FiringRecords:   make([]*domain.FiringRecord, 0, len(s.firingRecords)),
		Conclusions:     make([]*domain.ReleaseConclusion, 0, len(s.conclusions)),
	}
	for id, fv := range s.formulaVersions {
		snapshot.FormulaVersions[id] = cloneFormulaVersion(fv)
	}
	for _, batch := range s.batches {
		snapshot.Batches = append(snapshot.Batches, cloneBatch(batch))
	}
	for _, record := range s.firingRecords {
		snapshot.FiringRecords = append(snapshot.FiringRecords, cloneFiringRecord(record))
	}
	for _, conclusion := range s.conclusions {
		snapshot.Conclusions = append(snapshot.Conclusions, cloneConclusion(conclusion))
	}
	return snapshot
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
