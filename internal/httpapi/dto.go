package httpapi

import "ceramic-glaze-retention/internal/domain"

// 请求 DTO
type createFormulaVersionRequest struct {
	FormulaName   string   `json:"formula_name"`
	Description   string   `json:"description,omitempty"`
	RequiredZones []string `json:"required_zones"`
}

type publishFormulaVersionRequest struct {
	ID string `json:"id"`
}

type createBatchRequest struct {
	FormulaVersionID string `json:"formula_version_id"`
}

type addSampleBottleRequest struct {
	Code string `json:"code"`
}

type recordFiringRequest struct {
	BottleID    string  `json:"bottle_id"`
	Zone        string  `json:"zone"`
	Temperature float64 `json:"temperature"`
	Result      string  `json:"result"` // pass / fail
}

type submitReviewRequest struct{}

type concludeReviewRequest struct {
	Conclusion string `json:"conclusion"` // approved / rejected
	Note       string `json:"note,omitempty"`
	Reviewer   string `json:"reviewer"`
}

type revokeConclusionRequest struct {
	ConclusionID string `json:"conclusion_id"`
}

// 响应封装
type errorResponse struct {
	Error string `json:"error"`
}

func convertFireResult(s string) (domain.FireResult, bool) {
	if s == "pass" {
		return domain.FireResultPass, true
	}
	if s == "fail" {
		return domain.FireResultFail, true
	}
	return "", false
}
