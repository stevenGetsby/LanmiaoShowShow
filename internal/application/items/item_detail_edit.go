package items

import (
	"context"
	"errors"
	"strings"
)

var (
	// ErrItemEditInvalidInput 表示商品编辑请求参数无效。
	ErrItemEditInvalidInput = errors.New("商品编辑参数无效")
	// ErrItemEditUnsupportedPlatform 表示当前平台客户端不支持商品内容/图片编辑。
	ErrItemEditUnsupportedPlatform = errors.New("当前平台客户端不支持商品编辑")
	// ErrItemEditCredentialChanged 表示调用期间账号凭证发生变化。
	ErrItemEditCredentialChanged = errors.New("账号凭证已变化，请刷新后重试")
	// ErrItemEditCategoryUnsupported 表示该商品类目不支持网页端编辑。
	ErrItemEditCategoryUnsupported = errors.New("该商品类目暂不支持网页端编辑，请在闲鱼 App 中修改")
	// ErrItemEditRiskVerification 表示平台要求安全验证。
	ErrItemEditRiskVerification = errors.New("闲鱼要求安全验证，请先在闲鱼 App 完成验证后再重试")
	// ErrItemEditSessionExpired 表示账号登录会话已失效。
	ErrItemEditSessionExpired = errors.New("账号登录已失效，请重新登录该账号后再试")
	// ErrItemEditSessionPersistence 表示平台已修改成功，但本地会话写回失败。
	ErrItemEditSessionPersistence = errors.New("平台已修改商品，但账号会话写回失败")
)

// ItemDetailImage 描述商品详情页中的一张主图。
type ItemDetailImage struct {
	// URL 是图片地址。
	URL string `json:"url"`
	// Width 与 Height 是图片像素尺寸。
	Width  int `json:"width"`
	Height int `json:"height"`
	// Major 表示是否为主图。
	Major bool `json:"major"`
}

// ItemDetailSnapshot 是读取闲鱼 editDetail 后的非敏感商品详情快照。
type ItemDetailSnapshot struct {
	ItemID             string            `json:"item_id"`
	Status             string            `json:"status"`
	Title              string            `json:"title"`
	Description        string            `json:"description"`
	PriceCents         int64             `json:"price_cents"`
	OriginalPriceCents int64             `json:"original_price_cents"`
	CategoryID         string            `json:"category_id"`
	CategoryName       string            `json:"category_name"`
	ChannelCatID       string            `json:"channel_cat_id"`
	TBCatID            string            `json:"tb_cat_id"`
	Quantity           int               `json:"quantity"`
	MultiSpec          bool              `json:"multi_spec"`
	SKUs               []StockSKU        `json:"skus"`
	Images             []ItemDetailImage `json:"images"`
	VideoURL           string            `json:"video_url,omitempty"`
}

// ItemContentImageInput 表示编辑提交时的一项图片指令。
type ItemContentImageInput struct {
	// ExistingURL 表示保留商品详情中已有的图片 URL。
	ExistingURL string
	// Upload 表示上传一张新图片。
	Upload *Image
}

// ItemContentEditInput 描述一次商品文案/价格/图片平台编辑请求。
type ItemContentEditInput struct {
	Title       *string
	Description *string
	PriceCents  *int64
	// Images 为 nil 表示不修改图片；非 nil 时必须包含 1..9 张图片。
	Images []ItemContentImageInput
}

// ItemContentEditOutcome 是平台编辑成功后的非敏感结果。
type ItemContentEditOutcome struct {
	ItemID          string            `json:"item_id"`
	Title           string            `json:"title"`
	Description     string            `json:"description"`
	PriceCents      int64             `json:"price_cents"`
	Images          []ItemDetailImage `json:"images"`
	Message         string            `json:"message"`
	CookiePersisted bool              `json:"cookie_persisted"`
}

// ItemDetailEditPort 定义商品详情读取与内容/图片编辑所需的最小基础设施端口。
type ItemDetailEditPort interface {
	GetDetail(ctx context.Context, userID int64, cookieID, itemID string) (ItemDetailSnapshot, error)
	EditContent(ctx context.Context, userID int64, cookieID, itemID string, input ItemContentEditInput) (ItemContentEditOutcome, error)
}

// ItemDetailEditService 校验输入并编排商品详情读取与平台内容/图片编辑用例。
type ItemDetailEditService struct {
	port ItemDetailEditPort
}

// NewItemDetailEditService 创建商品详情与内容编辑应用服务。
func NewItemDetailEditService(port ItemDetailEditPort) (*ItemDetailEditService, error) {
	if port == nil {
		return nil, errors.New("商品编辑端口不能为空")
	}
	return &ItemDetailEditService{port: port}, nil
}

// GetDetail 读取指定账号下商品的平台编辑详情。
func (s *ItemDetailEditService) GetDetail(ctx context.Context, userID int64, cookieID, itemID string) (ItemDetailSnapshot, error) {
	cookie, item := strings.TrimSpace(cookieID), strings.TrimSpace(itemID)
	if s == nil || s.port == nil || userID <= 0 || cookie == "" || item == "" {
		return ItemDetailSnapshot{}, ErrItemEditInvalidInput
	}
	return s.port.GetDetail(ctx, userID, cookie, item)
}

// EditContent 校验参数并提交商品文案/价格/图片编辑到闲鱼平台。
func (s *ItemDetailEditService) EditContent(ctx context.Context, userID int64, cookieID, itemID string, input ItemContentEditInput) (ItemContentEditOutcome, error) {
	cookie, item := strings.TrimSpace(cookieID), strings.TrimSpace(itemID)
	if s == nil || s.port == nil || userID <= 0 || cookie == "" || item == "" {
		return ItemContentEditOutcome{}, ErrItemEditInvalidInput
	}
	if input.Images != nil && (len(input.Images) == 0 || len(input.Images) > 9) {
		return ItemContentEditOutcome{}, ErrItemEditInvalidInput
	}
	if input.PriceCents != nil && *input.PriceCents <= 0 {
		return ItemContentEditOutcome{}, ErrItemEditInvalidInput
	}
	if input.Title != nil && strings.TrimSpace(*input.Title) == "" {
		return ItemContentEditOutcome{}, ErrItemEditInvalidInput
	}
	if input.Title == nil && input.Description == nil && input.PriceCents == nil && input.Images == nil {
		return ItemContentEditOutcome{}, ErrItemEditInvalidInput
	}
	return s.port.EditContent(ctx, userID, cookie, item, input)
}
