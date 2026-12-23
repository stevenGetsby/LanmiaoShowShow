package mtop

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ItemDetailImage 描述商品编辑详情中的一张主图元数据。
type ItemDetailImage struct {
	// URL 是图片地址（已规范化协议相对地址为 HTTPS）。
	URL string
	// Width 和 Height 是图片像素尺寸。
	Width  int
	Height int
	// Major 表示是否为首图/主图。
	Major bool
}

// ItemEditDetailView 是 editDetail 返回的完整非敏感商品视图，供详情页展示和图片/文案编辑回填。
type ItemEditDetailView struct {
	// ItemID 是平台商品 ID。
	ItemID string
	// Status 是平台返回的 itemStatus（如 "0" 在售、"-2" 下架）。
	Status string
	// Title 是商品标题。
	Title string
	// Description 是商品描述正文。
	Description string
	// PriceCents 是售价（分）。
	PriceCents int64
	// OriginalPriceCents 是划线原价（分）。
	OriginalPriceCents int64
	// CategoryID、CategoryName、ChannelCatID、TBCatID 是类目信息。
	CategoryID   string
	CategoryName string
	ChannelCatID string
	TBCatID      string
	// Quantity 是单规格库存或多规格库存之和。
	Quantity int
	// MultiSpec 表示是否为多规格商品。
	MultiSpec bool
	// SKUs 是多规格商品的规格行列表。
	SKUs []ItemStockSKU
	// Images 是有序主图列表，首项为主图。
	Images []ItemDetailImage
	// VideoURL 是详情中若存在时提取的只读视频地址（PC 端不支持上传或编辑视频）。
	VideoURL string
	// UpdatedCookies 是本次读取后更新的 Cookie。
	UpdatedCookies string
}

// ItemContentImage 表示提交编辑时的一张目标图片：二选一保留已有地址或上传新图片。
type ItemContentImage struct {
	// ExistingURL 是 editDetail 中已存在的图片地址，保留并按新顺序回填。
	ExistingURL string
	// Upload 是待通过 stream-upload.goofish.com 上传的新图片字节。
	Upload *PublishImage
}

// ItemContentEditRequest 描述一次面向闲鱼 PC edit 接口的商品信息与图片编辑请求。
// Images 非空时会全量替换 imageInfoDOList（1..9 张，首项为主图）；nil 表示保持原图不变。
type ItemContentEditRequest struct {
	// ItemID 是待编辑的商品 ID。
	ItemID string
	// Title 非 nil 时更新 itemTextDTO.title。
	Title *string
	// Description 非 nil 时更新 itemTextDTO.desc。
	Description *string
	// PriceCents 非 nil 时更新 itemPriceDTO.priceInCent（单规格商品必须大于 0）。
	PriceCents *int64
	// Images 非 nil 时按顺序替换商品主图列表（长度需在 1..9 之间）。
	Images []ItemContentImage
}

// ItemContentEditResult 是商品信息/图片编辑提交成功后的非敏感结果。
type ItemContentEditResult struct {
	// ItemID 是被修改的商品 ID。
	ItemID string
	// Title 是提交后的商品标题。
	Title string
	// Description 是提交后的商品描述。
	Description string
	// PriceCents 是提交后的售价（分）。
	PriceCents int64
	// Images 是提交后的有序主图列表。
	Images []ItemDetailImage
	// Message 是平台 ret 的首条文本摘要。
	Message string
	// UpdatedCookies 是两次及以上请求累计更新的 Cookie。
	UpdatedCookies string
}

// ItemContentEditClient 是商品详情读取和内容/图片编辑的可选扩展接口。
type ItemContentEditClient interface {
	// FetchItemEditDetail 读取商品的 PC 编辑详情。
	FetchItemEditDetail(ctx context.Context, cookiesStr, itemID string) (*ItemEditDetail, error)
	// EditItemContent 先读最新详情，按需上传新图片，再全量覆盖提交 edit。
	EditItemContent(ctx context.Context, cookiesStr string, req ItemContentEditRequest) (*ItemContentEditResult, error)
}

// 编译期确认 ClientImpl 实现 ItemContentEditClient。
var _ ItemContentEditClient = (*ClientImpl)(nil)

// DetailView 从已解析的 ItemEditDetail 提取完整详情视图，不暴露 raw map 或任何凭证。
func (detail *ItemEditDetail) DetailView() ItemEditDetailView {
	if detail == nil {
		return ItemEditDetailView{}
	}
	text := mapFromAny(detail.raw["itemTextDTO"])
	price := mapFromAny(detail.raw["itemPriceDTO"])
	cat := mapFromAny(detail.raw["itemCatDTO"])
	priceCents, _ := strconv.ParseInt(strings.TrimSpace(mtopString(price["priceInCent"])), 10, 64)
	origPriceCents, _ := strconv.ParseInt(strings.TrimSpace(mtopString(price["origPriceInCent"])), 10, 64)
	view := ItemEditDetailView{
		ItemID:             detail.ItemID,
		Status:             detail.Status,
		Title:              mtopString(text["title"]),
		Description:        mtopString(text["desc"]),
		PriceCents:         priceCents,
		OriginalPriceCents: origPriceCents,
		CategoryID:         mtopString(cat["catId"]),
		CategoryName:       mtopString(cat["catName"]),
		ChannelCatID:       mtopString(cat["channelCatId"]),
		TBCatID:            mtopString(cat["tbCatId"]),
		Quantity:           detail.Quantity,
		MultiSpec:          detail.MultiSpec,
		SKUs:               append([]ItemStockSKU(nil), detail.SKUs...),
		VideoURL:           extractReadOnlyVideoURL(detail.raw),
		UpdatedCookies:     detail.UpdatedCookies,
	}
	rawImages, _ := detail.raw["imageInfoDOList"].([]any)
	for i, rawImg := range rawImages {
		m := mapFromAny(rawImg)
		url := normalizeDetailImageURL(mtopString(m["url"]))
		if url == "" {
			continue
		}
		major, _ := m["major"].(bool)
		if !major && i == 0 {
			major = true
		}
		view.Images = append(view.Images, ItemDetailImage{
			URL:    url,
			Width:  mtopInt(m["widthSize"]),
			Height: mtopInt(m["heightSize"]),
			Major:  major,
		})
	}
	return view
}

// normalizeDetailImageURL 将协议相对图片 URL 补全为 HTTPS，其余保持原样。
func normalizeDetailImageURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "//") {
		return "https:" + trimmed
	}
	return trimmed
}

// extractReadOnlyVideoURL 从 editDetail 原始字段中尽力提取已有视频地址（仅只读展示）。
func extractReadOnlyVideoURL(raw map[string]any) string {
	if raw == nil {
		return ""
	}
	for _, key := range []string{"videoInfo", "video", "itemVideoDTO"} {
		if m := mapFromAny(raw[key]); m != nil {
			for _, field := range []string{"videoUrl", "url", "playUrl", "mp4Url"} {
				if u := normalizeDetailImageURL(mtopString(m[field])); u != "" {
					return u
				}
			}
		}
	}
	return ""
}

// EditItemContent 先读取最新 editDetail 快照，上传新增图片，再替换指定字段并全量覆盖提交 edit。
func (c *ClientImpl) EditItemContent(ctx context.Context, cookiesStr string, req ItemContentEditRequest) (*ItemContentEditResult, error) {
	itemID := strings.TrimSpace(req.ItemID)
	if itemID == "" {
		return nil, fmt.Errorf("%w: 商品 ID 不能为空", ErrItemStockInvalid)
	}
	if req.Images != nil {
		if len(req.Images) == 0 {
			return nil, fmt.Errorf("%w: 至少保留 1 张商品图片", ErrItemStockInvalid)
		}
		if len(req.Images) > 9 {
			return nil, fmt.Errorf("%w: 商品图片最多 9 张", ErrItemStockInvalid)
		}
	}
	if req.PriceCents != nil && *req.PriceCents <= 0 {
		return nil, fmt.Errorf("%w: 商品价格必须大于 0", ErrItemStockInvalid)
	}

	detail, err := c.FetchItemEditDetail(ctx, cookiesStr, itemID)
	if err != nil {
		return nil, err
	}
	if detail.ItemID != itemID {
		return nil, ErrItemEditDetailUnusable
	}
	currentCookies := cookiesStr
	if detail.UpdatedCookies != "" {
		currentCookies = detail.UpdatedCookies
	}

	payload, err := cloneItemEditPayload(detail, itemID)
	if err != nil {
		return nil, err
	}

	view := detail.DetailView()
	resultTitle := view.Title
	resultDesc := view.Description
	resultPriceCents := view.PriceCents
	resultImages := append([]ItemDetailImage(nil), view.Images...)

	// 更新标题与描述，保持 titleDescSeparate 为 true 以防标题被描述顶替。
	if req.Title != nil || req.Description != nil {
		text := mapFromAny(payload["itemTextDTO"])
		if text == nil {
			text = map[string]any{}
			payload["itemTextDTO"] = text
		}
		if req.Title != nil {
			trimmed := strings.TrimSpace(*req.Title)
			if trimmed == "" {
				return nil, fmt.Errorf("%w: 商品标题不能为空", ErrItemStockInvalid)
			}
			text["title"] = trimmed
			resultTitle = trimmed
		}
		if req.Description != nil {
			desc := strings.TrimSpace(*req.Description)
			text["desc"] = desc
			resultDesc = desc
		}
		if resultTitle != "" && resultDesc != "" && resultTitle != resultDesc {
			text["titleDescSeparate"] = true
		}
	}

	// 更新单规格价格。
	if req.PriceCents != nil {
		priceDTO := mapFromAny(payload["itemPriceDTO"])
		if priceDTO == nil {
			priceDTO = map[string]any{}
			payload["itemPriceDTO"] = priceDTO
		}
		priceDTO["priceInCent"] = typedPriceLike(priceDTO["priceInCent"], *req.PriceCents)
		resultPriceCents = *req.PriceCents
	}

	// 更新商品主图列表（支持保留旧图调整顺序 + 上传新图）。
	if req.Images != nil {
		existingMap := make(map[string]map[string]any)
		if rawList, ok := detail.raw["imageInfoDOList"].([]any); ok {
			for _, rawImg := range rawList {
				if m := mapFromAny(rawImg); m != nil {
					if u := normalizeDetailImageURL(mtopString(m["url"])); u != "" {
						existingMap[u] = m
					}
				}
			}
		}
		newList := make([]any, 0, len(req.Images))
		newView := make([]ItemDetailImage, 0, len(req.Images))
		for i, imgSpec := range req.Images {
			isMajor := i == 0
			if imgSpec.Upload != nil {
				uploaded, updated, uploadErr := c.uploadPublishImage(ctx, currentCookies, *imgSpec.Upload)
				if uploadErr != nil {
					return nil, uploadErr
				}
				if updated != "" {
					currentCookies = updated
				}
				newList = append(newList, publishImagePayload(uploaded, isMajor))
				newView = append(newView, ItemDetailImage{
					URL:    normalizeDetailImageURL(uploaded.URL),
					Width:  uploaded.Width,
					Height: uploaded.Height,
					Major:  isMajor,
				})
				continue
			}
			existingURL := normalizeDetailImageURL(imgSpec.ExistingURL)
			if existingURL == "" {
				return nil, fmt.Errorf("%w: 图片地址不能为空", ErrItemStockInvalid)
			}
			orig, found := existingMap[existingURL]
			if !found {
				return nil, errors.New("保留的图片地址不在当前商品详情中，请刷新后重试")
			}
			cloned, cloneErr := cloneJSONValue(orig)
			if cloneErr != nil {
				return nil, ErrItemEditDetailUnusable
			}
			clonedMap := mapFromAny(cloned)
			if clonedMap == nil {
				return nil, ErrItemEditDetailUnusable
			}
			clonedMap["major"] = isMajor
			if _, ok := clonedMap["status"]; !ok {
				clonedMap["status"] = "done"
			}
			if _, ok := clonedMap["type"]; !ok {
				clonedMap["type"] = 0
			}
			newList = append(newList, clonedMap)
			newView = append(newView, ItemDetailImage{
				URL:    existingURL,
				Width:  mtopInt(clonedMap["widthSize"]),
				Height: mtopInt(clonedMap["heightSize"]),
				Major:  isMajor,
			})
		}
		payload["imageInfoDOList"] = newList
		resultImages = newView
	}

	// 将最新 Cookie 写入 detail 副本以供 submitItemEdit 使用。
	submitDetail := &ItemEditDetail{
		ItemID:         detail.ItemID,
		Status:         detail.Status,
		MultiSpec:      detail.MultiSpec,
		Quantity:       detail.Quantity,
		SKUs:           detail.SKUs,
		UpdatedCookies: currentCookies,
		raw:            detail.raw,
	}
	message, _, finalCookies, err := c.submitItemEdit(ctx, cookiesStr, submitDetail, itemID, payload)
	if err != nil {
		return nil, err
	}
	return &ItemContentEditResult{
		ItemID:         itemID,
		Title:          resultTitle,
		Description:    resultDesc,
		PriceCents:     resultPriceCents,
		Images:         resultImages,
		Message:        message,
		UpdatedCookies: finalCookies,
	}, nil
}

// typedPriceLike 按原字段 JSON 类型写入价格（分）。
func typedPriceLike(original any, cents int64) any {
	if _, isText := original.(string); isText || original == nil {
		return strconv.FormatInt(cents, 10)
	}
	return cents
}
