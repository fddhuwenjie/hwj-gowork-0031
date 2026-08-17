package domain

import "errors"

var (
	ErrFormulaVersionNotFound          = errors.New("配方版本不存在")
	ErrFormulaVersionNotPublished      = errors.New("配方版本未发布")
	ErrFormulaVersionAlreadyPublished  = errors.New("配方版本已发布")
	ErrFormulaVersionAlreadySuperseded = errors.New("配方版本已被新版本取代")
	ErrBatchNotFound                   = errors.New("批次不存在")
	ErrBatchStatusNotAllowed           = errors.New("批次状态不允许此操作")
	ErrSampleBottleNotFound            = errors.New("留样瓶不存在")
	ErrSampleBottleBatchMismatch       = errors.New("留样瓶不属于指定批次")
	ErrSampleBottleCodeExists          = errors.New("同一批次的留样瓶编码已存在")
	ErrZoneNotRequired                 = errors.New("温区不在该配方版本的必需温区集合中")
	ErrRequiredZonesNotSatisfied       = errors.New("必需温区尚未全部具有合格试烧记录")
	ErrConclusionNotFound              = errors.New("放行结论不存在")
	ErrConclusionAlreadyRevoked        = errors.New("放行结论已撤回")
	ErrActiveConclusionExists          = errors.New("批次已存在活跃放行结论")
	ErrInvalidInput                    = errors.New("输入参数无效")
)
