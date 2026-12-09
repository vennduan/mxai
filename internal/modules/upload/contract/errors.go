package contract

// ValidationError 表示上传内容不符合业务校验规则。
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// UploadValidationError 供 HTTP 边界识别可安全展示的校验错误。
func (e *ValidationError) UploadValidationError() {}

// ProcessingTimeoutError 表示派生档位生成超出时间上限，上传整体失败。
// 与 ValidationError 区分：文案由 HTTP 边界按 i18n key 输出，不直接回显 err.Error()。
type ProcessingTimeoutError struct{}

func (e *ProcessingTimeoutError) Error() string { return "image processing timeout" }

// UploadProcessingTimeoutError 供 HTTP 边界识别超时并映射到专属提示。
func (e *ProcessingTimeoutError) UploadProcessingTimeoutError() {}
