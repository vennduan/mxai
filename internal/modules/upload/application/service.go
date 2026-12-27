package application

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/dujiao-next/internal/logger"
	"github.com/dujiao-next/internal/modules/upload/contract"
	"github.com/dujiao-next/internal/shared/imagevariant"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/google/uuid"
)

var allowedUploadScenes = map[string]struct{}{
	"product":  {},
	"post":     {},
	"banner":   {},
	"editor":   {},
	"common":   {},
	"category": {},
	"telegram": {},
	"reseller": {},
}

// telegram 场景（Bot 广播附件 / 设置页封面）需要发送图片和常见文档，但落盘目录 /uploads 是公开可读的，
// 因此不能沿用「telegram 跳过白名单」的旁路：浏览器可执行的主动内容（.html/.htm/.xhtml/.svg/.js 等）
// 一旦写入即可被同源渲染，构成存储型 XSS。这里为该场景单独定义白名单，仍走与默认场景一致的校验逻辑。
var telegramAllowedExtensions = []string{
	// 图片
	".jpg", ".jpeg", ".png", ".gif", ".webp",
	// 文档
	".pdf", ".txt", ".csv", ".zip", ".rar", ".7z",
	".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx",
	// 音视频
	".mp4", ".mov", ".mp3", ".m4a", ".wav",
}

// telegramAllowedTypes 与 telegramAllowedExtensions 对应的 MIME 白名单。
// http.DetectContentType 对 zip 容器（.docx/.xlsx/.pptx）和旧版 OLE 文档只能识别为
// application/zip 或 application/octet-stream，故显式收容这两种值；真正的边界是上面的扩展名白名单。
var telegramAllowedTypes = []string{
	"image/jpeg", "image/png", "image/gif", "image/webp",
	"application/pdf",
	"text/plain; charset=utf-8", "text/csv; charset=utf-8",
	"application/zip", "application/x-rar-compressed", "application/x-7z-compressed",
	"application/msword",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"application/vnd.ms-excel",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"application/vnd.ms-powerpoint",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation",
	"video/mp4", "video/quicktime", "audio/mpeg", "audio/mp4", "audio/wav", "audio/x-wav",
	// http.DetectContentType 对 RIFF/WAVE 返回的是 audio/wave（不是 audio/wav / audio/x-wav），
	// .wav 扩展名在白名单内，这个 MIME 也必须放行，否则 Bot 广播附件会被误拒。
	"audio/wave",
	"application/octet-stream",
}

// Service 文件上传服务。
type Service struct {
	policy Policy
	store  contract.Store
	// slots 限制同时进行的图片派生数量。2 核机器上 4096×4096 解码后单张 RGBA 约 67MB，
	// admin 前端又是 3 并发上传，不限制会瞬间吃掉大量内存。
	slots chan struct{}
	// processingTimeout 是单次上传图片派生的时间预算；装配时用默认值，测试可覆盖。
	processingTimeout time.Duration
}

// Policy 定义文件上传校验策略。
type Policy struct {
	MaxSize           int64
	AllowedTypes      []string
	AllowedExtensions []string
	MaxWidth          int
	MaxHeight         int
}

// 图片派生总预算。超时整张上传失败并回滚，避免留下半套档位。
// 30s：在既有 PNG/JPEG 档之外还额外编码一整套 WebP 档（wasm2go 纯 Go 编码器），
// 4096px 上限图的全套派生需要更宽的预算，避免新增 WebP 反而让大图上传超时失败。
const variantProcessingTimeout = 30 * time.Second

// 同时进行派生的上限，与 2 核部署机匹配。
const variantProcessingConcurrency = 2

func newUploadValidationError(format string, args ...interface{}) error {
	return &contract.ValidationError{Message: fmt.Sprintf(format, args...)}
}

// NewService 创建文件上传服务实例。
func NewService(policy Policy, store contract.Store) *Service {
	if store == nil {
		panic("upload service: store is nil")
	}
	return &Service{
		policy:            policy,
		store:             store,
		slots:             make(chan struct{}, variantProcessingConcurrency),
		processingTimeout: variantProcessingTimeout,
	}
}

// SaveFileWithMeta 保存上传的文件并返回完整元数据
func (s *Service) SaveFileWithMeta(file *multipart.FileHeader, scene string) (*contract.Result, error) {
	normalizedScene := normalizeUploadScene(scene)

	// 验证文件大小
	if file.Size > s.policy.MaxSize {
		return nil, newUploadValidationError("文件大小超过限制（最大 %d MB）", s.policy.MaxSize/1024/1024)
	}

	// 获取文件扩展名
	ext := strings.ToLower(filepath.Ext(file.Filename))
	// .jpeg 与原图后缀 .jpg 等价：归一成 .jpg，保证「原图扩展名 == 档位扩展名」不变式成立，
	// 否则前端按原图后缀推导档位会拼出 .jpeg 而实际档位是 .jpg。
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	// 白名单为空 = 配置缺失，必须 fail-closed 拒绝，绝不退化成「不校验」：
	// 否则任意类型文件都能写入公开可读的 /uploads。
	// telegram 场景用的是代码内置常量（永远非空），行为逐字不变。
	allowedExtensions := normalizeWhitelist(s.allowedExtensionsForScene(normalizedScene))
	if len(allowedExtensions) == 0 {
		logger.Errorw("upload_whitelist_missing",
			"scene", normalizedScene,
			"field", "upload.allowed_extensions")
		return nil, newUploadValidationError("上传白名单配置缺失：upload.allowed_extensions 为空，已拒绝上传，请先配置扩展名白名单")
	}
	if ext == "" || !isAllowedExtension(ext, allowedExtensions) {
		return nil, newUploadValidationError("文件扩展名不被允许: %s", ext)
	}

	// 验证文件类型
	src, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer src.Close()

	// 读取文件头部识别 MIME 类型
	buffer := make([]byte, 512)
	_, err = src.Read(buffer)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if _, err := src.Seek(0, 0); err != nil { // 重置文件读取位置
		return nil, err
	}

	contentType := http.DetectContentType(buffer)
	// http.DetectContentType 无法识别 SVG，需根据扩展名和内容特征补充判断
	if ext == ".svg" && isSVGContent(buffer) {
		contentType = "image/svg+xml"
	}
	allowedTypes := normalizeWhitelist(s.allowedTypesForScene(normalizedScene))
	if len(allowedTypes) == 0 {
		logger.Errorw("upload_whitelist_missing",
			"scene", normalizedScene,
			"field", "upload.allowed_types")
		return nil, newUploadValidationError("上传白名单配置缺失：upload.allowed_types 为空，已拒绝上传，请先配置 MIME 白名单")
	}
	allowed := false
	for _, t := range allowedTypes {
		if strings.EqualFold(contentType, t) {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, newUploadValidationError("文件类型不被允许: %s", contentType)
	}

	var imgWidth, imgHeight int
	if strings.HasPrefix(contentType, "image/") && contentType != "image/svg+xml" {
		if _, err := src.Seek(0, 0); err != nil {
			return nil, err
		}
		width, height, err := decodeImageDimensions(src, contentType)
		if err != nil {
			return nil, newUploadValidationError("%s", err.Error())
		}
		imgWidth = width
		imgHeight = height
		if s.policy.MaxWidth > 0 && width > s.policy.MaxWidth {
			return nil, newUploadValidationError("图片宽度超过限制（最大 %d）", s.policy.MaxWidth)
		}
		if s.policy.MaxHeight > 0 && height > s.policy.MaxHeight {
			return nil, newUploadValidationError("图片高度超过限制（最大 %d）", s.policy.MaxHeight)
		}
	}

	// SVG 安全检查：禁止嵌入脚本和外部引用
	if contentType == "image/svg+xml" {
		if _, err := src.Seek(0, 0); err != nil {
			return nil, err
		}
		svgData, err := io.ReadAll(src)
		if err != nil {
			return nil, err
		}
		if err := validateSVGSafety(svgData); err != nil {
			return nil, newUploadValidationError("%s", err.Error())
		}
		if _, err := src.Seek(0, 0); err != nil {
			return nil, err
		}
	}

	// 派生档位需要原图完整字节：只对 jpeg/png/webp 且非 SVG 读取一份内存副本。
	// 其余体积上限由 MaxSize（10MB）约束。
	var originalData []byte
	if imagevariant.IsDerivableMIME(contentType) {
		if _, err := src.Seek(0, 0); err != nil {
			return nil, err
		}
		originalData, err = io.ReadAll(src)
		if err != nil {
			return nil, err
		}
	}

	if _, err := src.Seek(0, 0); err != nil {
		return nil, err
	}
	// 生成唯一文件名
	filename := fmt.Sprintf("%s%s", uuid.New().String(), ext)
	now := time.Now()
	year := now.Format("2006")
	month := now.Format("01")
	storedURL, err := s.store.Save(contract.StoreInput{
		Source:   src,
		Scene:    normalizedScene,
		Year:     year,
		Month:    month,
		Filename: filename,
	})
	if err != nil {
		return nil, err
	}

	// 原图由本次请求新建，因此失败时可以整体删除；
	// 注释见 rollbackDerived 的所有权说明。
	result := &contract.Result{
		URL:      storedURL,
		Filename: file.Filename,
		MimeType: contentType,
		Size:     file.Size,
		Width:    imgWidth,
		Height:   imgHeight,
	}
	if len(originalData) == 0 {
		// 不派生的格式（webp/gif/svg）返回空 variants，前端按后缀白名单直接不请求档位。
		// 显式记一条 info，便于确认「没有档位」是设计行为而非生成失败。
		logger.Infow("upload_variants_skipped",
			"filename", file.Filename,
			"mime", contentType,
			"reason", "format_not_derivable")
		return result, nil
	}

	variants, err := s.generateVariants(normalizedScene, year, month, storageBaseName(filename), ext, originalData)
	if err != nil {
		// 此处删除原图仅当本次请求新建了它；若将来支持「重新处理已有图」，
		// 必须先判断所有权（createdByThisRequest == true）再删，不能无条件删。
		s.rollbackUpload(storedURL)
		return nil, err
	}
	result.Variants = variants
	return result, nil
}

func storageBaseName(filename string) string {
	return strings.TrimSuffix(filename, filepath.Ext(filename))
}

// generateVariants 在独立 goroutine 中生成档位并落盘；主线程按 15s 预算等待。
// 超时或任一档位失败都会把已写入的档位文件全部删掉，保证不出现半套档位。
// 清理责任统一放在接收方（receiver），这样无论主线程提前返回还是正常收到结果，
// 已写文件都有且只有一个负责删除的人。
func (s *Service) generateVariants(scene, year, month, baseName, ext string, data []byte) ([]contract.Variant, error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.processingTimeout)
	defer cancel()

	type outcome struct {
		variants []contract.Variant
		err      error
	}
	done := make(chan outcome, 1)

	go func() {
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-ctx.Done():
			done <- outcome{err: &contract.ProcessingTimeoutError{}}
			return
		}

		encoded, err := imagevariant.DeriveTiers(ctx, data, ext)
		if err != nil {
			if errors.Is(err, imagevariant.ErrPixelLimitExceeded) {
				// 解码内存超限：跳过派生，但**上传本身不算失败**。
				// 原图照常入库，请求期补派生遇到同样的上限会回原图字节（200），
				// 前端因此不会拿到 404 或断图。
				logger.Infow("upload_variants_skipped",
					"reason", "pixel_limit_exceeded",
					"error", err.Error())
				done <- outcome{}
				return
			}
			done <- outcome{err: err}
			return
		}

		// WebP 档与既有 PNG/JPEG 档并存（不删/不改既有档位）：
		// 不透明图额外产出 <base>-<w>.webp；透明 PNG 只保留原有 PNG 档。
		webpTiers, err := imagevariant.DeriveWebPTiers(ctx, data, ext)
		if err != nil && !errors.Is(err, imagevariant.ErrPixelLimitExceeded) {
			done <- outcome{err: err}
			return
		}
		encoded = append(encoded, webpTiers...)

		written := make([]contract.Variant, 0, len(encoded))
		for _, variant := range encoded {
			if ctx.Err() != nil {
				done <- outcome{err: &contract.ProcessingTimeoutError{}, variants: written}
				return
			}
			filename := imagevariant.TierFilenameForTier(baseName, ext, variant.Width, variant.Format)
			variantURL, err := s.store.Save(contract.StoreInput{
				Source:   bytes.NewReader(variant.Data),
				Scene:    scene,
				Year:     year,
				Month:    month,
				Filename: filename,
			})
			if err != nil {
				done <- outcome{err: err, variants: written}
				return
			}
			written = append(written, contract.Variant{
				Width:  variant.Width,
				URL:    variantURL,
				Bytes:  int64(len(variant.Data)),
				Format: variant.Format,
			})
		}
		done <- outcome{variants: written}
	}()

	select {
	case result := <-done:
		if result.err != nil {
			s.rollbackVariants(result.variants)
			return nil, result.err
		}
		return result.variants, nil
	case <-ctx.Done():
		// 主线程先返回；goroutine 可能刚写完档位还没来得及上报。
		// 起一个收尾 goroutine 等它结束并删掉它写的档位（解码无法中途打断，但一定会结束）。
		go func() {
			result := <-done
			s.rollbackVariants(result.variants)
		}()
		return nil, &contract.ProcessingTimeoutError{}
	}
}

// rollbackVariants 删除已写入的档位文件。仅用于本次请求新建的档位。
func (s *Service) rollbackVariants(variants []contract.Variant) {
	for _, variant := range variants {
		_ = s.store.Remove(variant.URL)
	}
}

// rollbackUpload 删除本次请求新建的原图（所有权见调用处注释）。
func (s *Service) rollbackUpload(publicURL string) {
	_ = s.store.Remove(publicURL)
}

// allowedExtensionsForScene 返回该上传场景使用的扩展名白名单：
// telegram 场景用专属的文档/媒体白名单，其余场景用配置里的默认白名单。
func (s *Service) allowedExtensionsForScene(scene string) []string {
	if scene == "telegram" {
		return telegramAllowedExtensions
	}
	return s.policy.AllowedExtensions
}

// allowedTypesForScene 返回该上传场景使用的 MIME 白名单，语义同 allowedExtensionsForScene。
func (s *Service) allowedTypesForScene(scene string) []string {
	if scene == "telegram" {
		return telegramAllowedTypes
	}
	return s.policy.AllowedTypes
}

func normalizeUploadScene(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "common"
	}
	if _, ok := allowedUploadScenes[value]; ok {
		return value
	}
	return "common"
}

// normalizeWhitelist 去掉白名单里的空串项，返回清洗后的列表。
// 清洗后为空即视为「白名单缺失」：配置里写 [""] / [" "] 与写 [] 同样是无有效白名单，
// 此时必须 fail-closed 拒绝，而不是当作「不做校验」。
func normalizeWhitelist(list []string) []string {
	cleaned := make([]string, 0, len(list))
	for _, item := range list {
		if strings.TrimSpace(item) == "" {
			continue
		}
		cleaned = append(cleaned, item)
	}
	return cleaned
}

func isAllowedExtension(ext string, allowed []string) bool {
	for _, allowedExt := range allowed {
		normalized := strings.ToLower(strings.TrimSpace(allowedExt))
		if normalized == "" {
			continue
		}
		if !strings.HasPrefix(normalized, ".") {
			normalized = "." + normalized
		}
		if strings.EqualFold(ext, normalized) {
			return true
		}
	}
	return false
}

func decodeImageDimensions(src io.ReadSeeker, contentType string) (int, int, error) {
	if strings.EqualFold(contentType, "image/webp") {
		width, height, err := decodeWebPDimensions(src)
		if err != nil {
			return 0, 0, fmt.Errorf("无法解析 WebP 图片: %w", err)
		}
		return width, height, nil
	}

	if _, err := src.Seek(0, 0); err != nil {
		return 0, 0, err
	}
	cfg, _, err := image.DecodeConfig(src)
	if err != nil {
		return 0, 0, fmt.Errorf("无法解析图片: %w", err)
	}
	return cfg.Width, cfg.Height, nil
}

// isSVGContent 通过文件内容判断是否为 SVG
func isSVGContent(buf []byte) bool {
	content := strings.TrimSpace(string(buf))
	// SVG 文件通常以 XML 声明或 <svg 标签开头
	return strings.HasPrefix(content, "<?xml") ||
		strings.HasPrefix(content, "<svg") ||
		strings.Contains(content, "<svg")
}

// validateSVGSafety 用 XML 解析器逐 token 检查 SVG，禁止脚本、事件属性、危险元素与协议。
// 用解析器而非字符串匹配：`onload<Tab>=`、换行、实体编码等写法在浏览器里都会生效，正则黑名单无法穷举。
func validateSVGSafety(data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true // 浏览器把 SVG 当 XML 解析，格式错误同样拒绝，二者行为一致
	for {
		tok, err := dec.RawToken()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("SVG 文件解析失败: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if name == "script" {
				return fmt.Errorf("SVG 文件不允许包含 <script> 标签")
			}
			if name == "foreignobject" {
				return fmt.Errorf("SVG 文件不允许包含 <foreignObject> 元素")
			}
			for _, attr := range t.Attr {
				aname := strings.ToLower(attr.Name.Local)
				if strings.HasPrefix(aname, "on") {
					return fmt.Errorf("SVG 文件不允许包含事件处理属性: %s", aname)
				}
				val := strings.ToLower(strings.TrimSpace(attr.Value))
				val = strings.Map(func(r rune) rune { // 去掉控制/空白字符，浏览器解析 URL 时会忽略它们
					if r <= ' ' {
						return -1
					}
					return r
				}, val)
				if strings.HasPrefix(val, "javascript:") {
					return fmt.Errorf("SVG 文件不允许包含 javascript: 协议")
				}
				if strings.HasPrefix(val, "data:text/html") || strings.HasPrefix(val, "data:application") || strings.HasPrefix(val, "data:image/svg") {
					return fmt.Errorf("SVG 文件不允许包含危险的 data: URI")
				}
			}
		case xml.ProcInst:
			if strings.ToLower(t.Target) != "xml" {
				return fmt.Errorf("SVG 文件不允许包含处理指令: %s", t.Target)
			}
		case xml.Directive:
			if strings.Contains(strings.ToLower(string(t)), "<!entity") {
				return fmt.Errorf("SVG 文件不允许声明实体")
			}
		}
	}
}

func decodeWebPDimensions(src io.ReadSeeker) (int, int, error) {
	if _, err := src.Seek(0, 0); err != nil {
		return 0, 0, err
	}

	header := make([]byte, 12)
	if _, err := io.ReadFull(src, header); err != nil {
		return 0, 0, err
	}
	if string(header[0:4]) != "RIFF" || string(header[8:12]) != "WEBP" {
		return 0, 0, fmt.Errorf("无效的 WebP 文件头")
	}

	for {
		chunkHeader := make([]byte, 8)
		if _, err := io.ReadFull(src, chunkHeader); err != nil {
			return 0, 0, err
		}
		chunkType := string(chunkHeader[0:4])
		chunkSize := int(binary.LittleEndian.Uint32(chunkHeader[4:8]))
		if chunkSize < 0 {
			return 0, 0, fmt.Errorf("无效的 WebP chunk")
		}

		data := make([]byte, chunkSize)
		if _, err := io.ReadFull(src, data); err != nil {
			return 0, 0, err
		}

		if chunkType == "VP8X" {
			if len(data) < 10 {
				return 0, 0, fmt.Errorf("VP8X chunk 长度不足")
			}
			width := 1 + int(data[4]) + int(data[5])<<8 + int(data[6])<<16
			height := 1 + int(data[7]) + int(data[8])<<8 + int(data[9])<<16
			return width, height, nil
		}
		if chunkType == "VP8 " {
			if len(data) < 10 {
				return 0, 0, fmt.Errorf("VP8 chunk 长度不足")
			}
			width := int(binary.LittleEndian.Uint16(data[6:8]) & 0x3FFF)
			height := int(binary.LittleEndian.Uint16(data[8:10]) & 0x3FFF)
			return width, height, nil
		}
		if chunkType == "VP8L" {
			if len(data) < 5 {
				return 0, 0, fmt.Errorf("VP8L chunk 长度不足")
			}
			if data[0] != 0x2f {
				return 0, 0, fmt.Errorf("VP8L 签名无效")
			}
			bits := binary.LittleEndian.Uint32(data[1:5])
			width := int(bits&0x3FFF) + 1
			height := int((bits>>14)&0x3FFF) + 1
			return width, height, nil
		}

		if chunkSize%2 == 1 {
			if _, err := src.Seek(1, io.SeekCurrent); err != nil {
				return 0, 0, err
			}
		}
	}
}
