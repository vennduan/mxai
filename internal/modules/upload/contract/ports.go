package contract

import "io"

// Variant 是原图派生出的等比缩小档位。
type Variant struct {
	Width  int
	URL    string
	Bytes  int64
	Format string // jpeg / png
}

// Result 是上传成功后的文件元数据。
type Result struct {
	URL      string
	Filename string
	MimeType string
	Size     int64
	Width    int
	Height   int
	// Variants 为本次生成的缩略档位，按宽度升序；GIF/SVG 等不生成的场景为空。
	Variants []Variant
}

// StoreInput 描述本地存储文件所需的信息。
type StoreInput struct {
	Source   io.Reader
	Scene    string
	Year     string
	Month    string
	Filename string
}

// Store 是上传应用层写入文件所需的端口。
type Store interface {
	Save(input StoreInput) (publicURL string, err error)
	// Remove 按公开 URL（/uploads/...）删除文件，用于派生档位生成失败时的回滚。
	Remove(publicURL string) error
}
