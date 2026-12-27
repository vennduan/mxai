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
	// 文件不存在视为成功（幂等）。
	Remove(publicURL string) error
}

// DerivedTierCleaner 清理「原图对应的派生档位文件」，原图本身保留。
//
// 消费方是软删商品这条链路：下架商品后把它自己的档位图删掉，避免攒孤儿档。
// 命名与落盘规则由上传模块负责（与上传期、请求期派生一致），消费方只提供原图 URL。
type DerivedTierCleaner interface {
	// CleanDerivedTiers 删除 originalURLs（/uploads/.../原图.jpg）对应的全部派生档文件。
	//   - dryRun=true：只返回「将要删除的档位 URL 列表」，不删除任何文件；
	//   - dryRun=false：先探测全部目标是否可解析（越界/非法即整体放弃，不做半套删除），
	//     再逐个删除；不存在的档位跳过（幂等），返回实际删除（或已不存在）的档位 URL 列表。
	// 只处理这批原图自己的档位，绝不触碰原图或无关文件。
	CleanDerivedTiers(originalURLs []string, dryRun bool) (targets []string, err error)
}
