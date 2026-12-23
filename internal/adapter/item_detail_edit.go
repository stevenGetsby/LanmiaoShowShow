package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	itemapp "xianyu-go/internal/application/items"
	"xianyu-go/internal/db"
	"xianyu-go/internal/xianyu/mtop"
)

// 确保发布端口覆盖应用层定义的商品详情与内容编辑接口。
var _ itemapp.ItemDetailEditPort = (*ItemPublishPort)(nil)

// GetDetail 读取指定商品的闲鱼平台编辑详情视图。
func (p *ItemPublishPort) GetDetail(ctx context.Context, userID int64, cookieID, itemID string) (itemapp.ItemDetailSnapshot, error) {
	if p == nil || p.store == nil || p.store.Cookies == nil {
		return itemapp.ItemDetailSnapshot{}, errors.New("商品编辑存储未初始化")
	}
	editClient, ok := p.mtopClient().(mtop.ItemContentEditClient)
	if !ok {
		return itemapp.ItemDetailSnapshot{}, itemapp.ErrItemEditUnsupportedPlatform
	}
	var view mtop.ItemEditDetailView
	persistErr, callErr := p.runItemEditCall(ctx, userID, cookieID, 30*time.Second, itemapp.ErrItemEditCredentialChanged, func(callCtx context.Context, _ mtop.Client, cookies string) (string, error) {
		detail, err := editClient.FetchItemEditDetail(callCtx, cookies, itemID)
		if err != nil {
			return "", err
		}
		if detail == nil {
			return "", errors.New("闲鱼商品编辑详情接口未返回结果")
		}
		view = detail.DetailView()
		return detail.UpdatedCookies, nil
	}, mapItemEditError)
	if callErr != nil {
		return itemapp.ItemDetailSnapshot{}, callErr
	}
	if persistErr != nil {
		p.logger.WarnContext(ctx, "读取商品详情后保存账号会话失败", "account", cookieID, "error", persistErr)
	}
	return toItemDetailSnapshot(view), nil
}

// EditContent 提交商品标题、描述、价格和主图修改到闲鱼平台，并在成功后同步本地商品记录。
func (p *ItemPublishPort) EditContent(ctx context.Context, userID int64, cookieID, itemID string, input itemapp.ItemContentEditInput) (itemapp.ItemContentEditOutcome, error) {
	if p == nil || p.store == nil || p.store.Cookies == nil {
		return itemapp.ItemContentEditOutcome{}, errors.New("商品编辑存储未初始化")
	}
	editClient, ok := p.mtopClient().(mtop.ItemContentEditClient)
	if !ok {
		return itemapp.ItemContentEditOutcome{}, itemapp.ErrItemEditUnsupportedPlatform
	}
	req := toMTopContentEditRequest(itemID, input)
	var edited *mtop.ItemContentEditResult
	persistErr, callErr := p.runItemEditCall(ctx, userID, cookieID, 120*time.Second, itemapp.ErrItemEditCredentialChanged, func(callCtx context.Context, _ mtop.Client, cookies string) (string, error) {
		res, err := editClient.EditItemContent(callCtx, cookies, req)
		if err != nil {
			return "", err
		}
		if res == nil {
			return "", errors.New("闲鱼商品编辑接口未返回结果")
		}
		edited = res
		return res.UpdatedCookies, nil
	}, mapItemEditError)
	if callErr != nil {
		return itemapp.ItemContentEditOutcome{}, callErr
	}

	// 平台已确认修改成功，尽力同步更新本地数据库记录以便列表卡片立即反映最新图/标题/价格。
	p.syncLocalAfterContentEdit(ctx, cookieID, itemID, edited)

	images := make([]itemapp.ItemDetailImage, 0, len(edited.Images))
	for _, img := range edited.Images {
		images = append(images, itemapp.ItemDetailImage{
			URL: img.URL, Width: img.Width, Height: img.Height, Major: img.Major,
		})
	}
	outcome := itemapp.ItemContentEditOutcome{
		ItemID:          edited.ItemID,
		Title:           edited.Title,
		Description:     edited.Description,
		PriceCents:      edited.PriceCents,
		Images:          images,
		Message:         edited.Message,
		CookiePersisted: persistErr == nil,
	}
	if persistErr != nil {
		return outcome, errors.Join(itemapp.ErrItemEditSessionPersistence, persistErr)
	}
	return outcome, nil
}

// syncLocalAfterContentEdit 在平台编辑成功后回写本地 item_info 记录。
func (p *ItemPublishPort) syncLocalAfterContentEdit(ctx context.Context, cookieID, itemID string, edited *mtop.ItemContentEditResult) {
	if p.store == nil || p.store.Items == nil || edited == nil {
		return
	}
	patch := db.ItemPatch{}
	if edited.Title != "" {
		title := edited.Title
		patch.ItemTitle = &title
	}
	if edited.Description != "" {
		desc := edited.Description
		patch.ItemDescription = &desc
	}
	if edited.PriceCents > 0 {
		priceText := fmt.Sprintf("%.2f", float64(edited.PriceCents)/100.0)
		patch.ItemPrice = &priceText
	}
	if len(edited.Images) > 0 {
		detailMap := map[string]any{}
		if existing, err := p.store.Items.GetByCookieItem(ctx, cookieID, itemID); err == nil && existing.ItemDetail != "" {
			_ = json.Unmarshal([]byte(existing.ItemDetail), &detailMap)
		}
		mainURL := edited.Images[0].URL
		detailMap["item_image"] = mainURL
		if picInfo, ok := detailMap["pic_info"].(map[string]any); ok {
			picInfo["picUrl"] = mainURL
		} else {
			detailMap["pic_info"] = map[string]any{"picUrl": mainURL}
		}
		imageURLs := make([]string, 0, len(edited.Images))
		for _, img := range edited.Images {
			imageURLs = append(imageURLs, img.URL)
		}
		detailMap["images"] = imageURLs
		if raw, err := json.Marshal(detailMap); err == nil {
			detailStr := string(raw)
			patch.ItemDetail = &detailStr
		}
	}
	if err := p.store.Items.Patch(ctx, cookieID, itemID, patch); err != nil && !errors.Is(err, db.ErrNotFound) {
		p.logger.WarnContext(ctx, "平台商品编辑成功后更新本地记录失败", "account", cookieID, "item_id", itemID, "error", err)
	}
}

// toItemDetailSnapshot 将 MTOP 详情视图转换为应用层快照。
func toItemDetailSnapshot(view mtop.ItemEditDetailView) itemapp.ItemDetailSnapshot {
	skus := make([]itemapp.StockSKU, 0, len(view.SKUs))
	for _, sku := range view.SKUs {
		skus = append(skus, itemapp.StockSKU{
			Key: sku.Key, Label: sku.Label, PriceCents: sku.PriceCents, Quantity: sku.Quantity,
		})
	}
	images := make([]itemapp.ItemDetailImage, 0, len(view.Images))
	for _, img := range view.Images {
		images = append(images, itemapp.ItemDetailImage{
			URL: img.URL, Width: img.Width, Height: img.Height, Major: img.Major,
		})
	}
	return itemapp.ItemDetailSnapshot{
		ItemID:             view.ItemID,
		Status:             view.Status,
		Title:              view.Title,
		Description:        view.Description,
		PriceCents:         view.PriceCents,
		OriginalPriceCents: view.OriginalPriceCents,
		CategoryID:         view.CategoryID,
		CategoryName:       view.CategoryName,
		ChannelCatID:       view.ChannelCatID,
		TBCatID:            view.TBCatID,
		Quantity:           view.Quantity,
		MultiSpec:          view.MultiSpec,
		SKUs:               skus,
		Images:             images,
		VideoURL:           view.VideoURL,
	}
}

// toMTopContentEditRequest 将应用层编辑请求转换为 MTOP 请求。
func toMTopContentEditRequest(itemID string, input itemapp.ItemContentEditInput) mtop.ItemContentEditRequest {
	req := mtop.ItemContentEditRequest{
		ItemID:      itemID,
		Title:       input.Title,
		Description: input.Description,
		PriceCents:  input.PriceCents,
	}
	if input.Images != nil {
		req.Images = make([]mtop.ItemContentImage, 0, len(input.Images))
		for _, img := range input.Images {
			entry := mtop.ItemContentImage{ExistingURL: img.ExistingURL}
			if img.Upload != nil {
				uploadCopy := mtop.PublishImage{
					Filename:    img.Upload.Filename,
					ContentType: img.Upload.ContentType,
					Data:        img.Upload.Data,
				}
				entry.Upload = &uploadCopy
			}
			req.Images = append(req.Images, entry)
		}
	}
	return req
}

// mapItemEditError 把 MTOP 编辑错误映射为应用层哨兵错误。
func mapItemEditError(err error) error {
	switch {
	case errors.Is(err, mtop.ErrItemEditUnsupported):
		return itemapp.ErrItemEditCategoryUnsupported
	case errors.Is(err, mtop.ErrItemStockInvalid):
		return errors.Join(itemapp.ErrItemEditInvalidInput, err)
	case mtop.IsRiskVerificationErr(err):
		return errors.Join(itemapp.ErrItemEditRiskVerification, err)
	case mtop.IsSessionExpiredErr(err):
		return errors.Join(itemapp.ErrItemEditSessionExpired, err)
	default:
		return err
	}
}
