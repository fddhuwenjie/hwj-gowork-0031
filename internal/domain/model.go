package domain

import "time"

type FormulaStatus string

const (
	FormulaStatusDraft      FormulaStatus = "draft"
	FormulaStatusPublished  FormulaStatus = "published"
	FormulaStatusSuperseded FormulaStatus = "superseded"
)

type FormulaVersion struct {
	ID            string       `json:"id"`
	FormulaName   string       `json:"formula_name"`
	Version       int          `json:"version"`
	Status        FormulaStatus `json:"status"`
	Description   string       `json:"description,omitempty"`
	RequiredZones []string     `json:"required_zones"`
	CreatedAt     time.Time    `json:"created_at"`
	PublishedAt   *time.Time   `json:"published_at,omitempty"`
}

type BatchStatus string

const (
	BatchStatusCreated         BatchStatus = "created"
	BatchStatusSampled         BatchStatus = "sampled"
	BatchStatusTesting         BatchStatus = "testing"
	BatchStatusReviewSubmitted BatchStatus = "review_submitted"
	BatchStatusReleased        BatchStatus = "released"
	BatchStatusRejected        BatchStatus = "rejected"
)

type ProductionBatch struct {
	ID               string      `json:"id"`
	FormulaName      string      `json:"formula_name"`
	FormulaVersionID string      `json:"formula_version_id"`
	FormulaVersion   int         `json:"formula_version"`
	Status           BatchStatus `json:"status"`
	CreatedAt        time.Time   `json:"created_at"`
}

type SampleBottle struct {
	ID        string    `json:"id"`
	BatchID   string    `json:"batch_id"`
	Code      string    `json:"code"`
	CreatedAt time.Time `json:"created_at"`
}

type FireResult string

const (
	FireResultPass FireResult = "pass"
	FireResultFail FireResult = "fail"
)

type FiringRecord struct {
	ID          string      `json:"id"`
	BottleID    string      `json:"bottle_id"`
	BatchID     string      `json:"batch_id"`
	Zone        string      `json:"zone"`
	Temperature float64     `json:"temperature"`
	Result      FireResult  `json:"result"`
	RecordedAt  time.Time   `json:"recorded_at"`
}

type ReleaseConclusion struct {
	ID         string    `json:"id"`
	BatchID    string    `json:"batch_id"`
	Conclusion string    `json:"conclusion"` // approved / rejected
	Note       string    `json:"note,omitempty"`
	ReviewedAt time.Time `json:"reviewed_at"`
	Reviewer   string    `json:"reviewer"`
	Active     bool      `json:"active"`
}
