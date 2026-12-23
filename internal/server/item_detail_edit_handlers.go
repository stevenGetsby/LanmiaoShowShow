package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	itemapp "xianyu-go/internal/application/items"
	"xianyu-go/internal/auth"
)

// ItemDetailEditPort 定义商品详情读取与平台内容/图片编辑的最小用例能力。
type ItemDetailEditPort interface {
	GetDetail(ctx context.Context, userID int64, cookieID, itemID string) (itemapp.ItemDetailSnapshot, error)
	EditContent(ctx context.Context, userID int64, cookieID, itemID string, input itemapp.ItemContentEditInput) (itemapp.ItemContentEditOutcome, error)
}

// itemDetailEditApplication 返回商品详情与内容编辑应用服务。
func (s *Server) itemDetailEditApplication() ItemDetailEditPort {
	return s.applicationServiceSet().itemDetailEdit
}

type itemPlatformDetailResponse struct {
	Success bool                       `json:"success"`
	Data    itemapp.ItemDetailSnapshot `json:"data"`
}

type itemEditPlatformResponse struct {
	Success bool                           `json:"success"`
	Data    itemapp.ItemContentEditOutcome `json:"data"`
}

type itemImageManifestEntry struct {
	Type  string `json:"type"`            // "existing" 或 "upload"
	URL   string `json:"url,omitempty"`   // type=existing 时必填
	Index int    `json:"index,omitempty"` // type=upload 时对应 images 文件数组下标
}

// getItemDetail 读取当前用户拥有的商品在闲鱼平台的最新可编辑详情（含完整主图列表、文案、价格、规格和只读视频链接）。
func (s *Server) getItemDetail(w http.ResponseWriter, r *http.Request) {
	cookieID, itemID, userID, ok := s.itemStockIdentity(w, r)
	if !ok {
		return
	}
	snapshot, err := s.itemDetailEditApplication().GetDetail(r.Context(), userID, cookieID, itemID)
	if err != nil {
		writeItemDetailEditError(w, r, err)
		return
	}
	setNoStore(w)
	writeJSON(w, http.StatusOK, itemPlatformDetailResponse{Success: true, Data: snapshot})
}

// editItemPlatform 接收 multipart/form-data，把修改后的标题、描述、价格和主图列表提交到闲鱼平台并更新本地缓存。
func (s *Server) editItemPlatform(w http.ResponseWriter, r *http.Request) {
	cookieID, itemID, userID, ok := s.itemStockIdentity(w, r)
	if !ok {
		return
	}
	if !parseMultipartRequest(w, r, maxItemPublishBytes, maxOrderImportBytes, "商品图片总大小不能超过 96 MiB") {
		return
	}

	var input itemapp.ItemContentEditInput
	if _, exists := r.MultipartForm.Value["title"]; exists {
		title := strings.TrimSpace(r.FormValue("title"))
		if title == "" {
			writeErr(w, http.StatusBadRequest, "商品标题不能为空")
			return
		}
		input.Title = &title
	}
	if _, exists := r.MultipartForm.Value["description"]; exists {
		desc := strings.TrimSpace(r.FormValue("description"))
		input.Description = &desc
	}
	if _, exists := r.MultipartForm.Value["price"]; exists {
		rawPrice := strings.TrimSpace(r.FormValue("price"))
		if rawPrice != "" {
			cents, err := parseMoneyCents(rawPrice)
			if err != nil || cents <= 0 {
				writeErr(w, http.StatusBadRequest, "商品价格必须大于 0")
				return
			}
			input.PriceCents = &cents
		}
	}

	// 读取可选的新增图片文件。
	uploadedFiles, err := readOptionalPublishImages(r, "images", 9)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	// image_manifest 描述最终主图顺序（保留旧图 + 新上传图片）。
	if rawManifest := strings.TrimSpace(r.FormValue("image_manifest")); rawManifest != "" {
		var manifest []itemImageManifestEntry
		if err := json.Unmarshal([]byte(rawManifest), &manifest); err != nil {
			writeErr(w, http.StatusBadRequest, "image_manifest 格式无效")
			return
		}
		if len(manifest) == 0 || len(manifest) > 9 {
			writeErr(w, http.StatusBadRequest, "商品图片数量必须在 1 到 9 张之间")
			return
		}
		images := make([]itemapp.ItemContentImageInput, 0, len(manifest))
		for _, entry := range manifest {
			switch strings.ToLower(strings.TrimSpace(entry.Type)) {
			case "existing":
				url := strings.TrimSpace(entry.URL)
				if url == "" {
					writeErr(w, http.StatusBadRequest, "保留图片地址不能为空")
					return
				}
				images = append(images, itemapp.ItemContentImageInput{ExistingURL: url})
			case "upload":
				if entry.Index < 0 || entry.Index >= len(uploadedFiles) {
					writeErr(w, http.StatusBadRequest, fmt.Sprintf("上传图片索引无效: %d", entry.Index))
					return
				}
				file := uploadedFiles[entry.Index]
				images = append(images, itemapp.ItemContentImageInput{
					Upload: &itemapp.Image{
						Filename:    file.Filename,
						ContentType: file.ContentType,
						Data:        file.Data,
					},
				})
			default:
				writeErr(w, http.StatusBadRequest, "image_manifest 中存在不支持的图片类型")
				return
			}
		}
		input.Images = images
	} else if len(uploadedFiles) > 0 {
		images := make([]itemapp.ItemContentImageInput, 0, len(uploadedFiles))
		for _, file := range uploadedFiles {
			images = append(images, itemapp.ItemContentImageInput{
				Upload: &itemapp.Image{
					Filename:    file.Filename,
					ContentType: file.ContentType,
					Data:        file.Data,
				},
			})
		}
		input.Images = images
	}

	outcome, err := s.itemDetailEditApplication().EditContent(r.Context(), userID, cookieID, itemID, input)
	if err != nil {
		if errors.Is(err, itemapp.ErrItemEditSessionPersistence) {
			logInternalFailure(r.Context(), http.StatusBadGateway, err)
			setNoStore(w)
			writeErrCode(w, http.StatusBadGateway, "platform_item_updated_cookie_persist_failed",
				"闲鱼平台已修改商品，但本地账号会话写回失败。请先刷新商品详情，不要直接重复提交。", "")
			return
		}
		writeItemDetailEditError(w, r, err)
		return
	}
	setNoStore(w)
	writeJSON(w, http.StatusOK, itemEditPlatformResponse{Success: true, Data: outcome})
}

// lookupItemByID 在当前用户全部自有账号的本地商品库中按 item_id 查找商品摘要，供聊天链接识别使用。
func (s *Server) lookupItemByID(w http.ResponseWriter, r *http.Request) {
	itemID := strings.TrimSpace(r.URL.Query().Get("item_id"))
	if itemID == "" {
		writeErr(w, http.StatusBadRequest, "缺少 item_id 参数")
		return
	}
	sess := auth.SessionFromContext(r.Context())
	if sess == nil {
		writeErr(w, http.StatusUnauthorized, "未授权访问")
		return
	}
	items, err := s.itemCatalogApplication().ListForUser(r.Context(), sess.UserID, "")
	if err != nil {
		writeInternalErr(w, r, http.StatusInternalServerError, "查询商品失败", err)
		return
	}
	for _, it := range items {
		if it.ItemID == itemID {
			writeJSON(w, http.StatusOK, map[string]any{
				"success": true,
				"found":   true,
				"item":    itemToMap(it),
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"found":   false,
	})
}

func writeItemDetailEditError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, itemapp.ErrItemEditInvalidInput):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, itemapp.ErrItemEditCredentialChanged):
		writeErrCode(w, http.StatusConflict, "account_credential_changed", "账号凭证已变化，请刷新账号后重试", "")
	case errors.Is(err, itemapp.ErrItemEditCategoryUnsupported):
		writeErrCode(w, http.StatusUnprocessableEntity, "item_edit_unsupported", "该商品类目暂不支持网页端编辑，请在闲鱼 App 中修改", "")
	case errors.Is(err, itemapp.ErrItemEditUnsupportedPlatform):
		writeErr(w, http.StatusNotImplemented, "当前平台客户端不支持商品编辑")
	case errors.Is(err, itemapp.ErrItemEditRiskVerification):
		logInternalFailure(r.Context(), http.StatusBadGateway, err)
		writeErrCode(w, http.StatusBadGateway, "platform_risk_verification", "闲鱼要求安全验证，请先在闲鱼 App 完成验证后再重试", "")
	case errors.Is(err, itemapp.ErrItemEditSessionExpired):
		logInternalFailure(r.Context(), http.StatusBadGateway, err)
		writeErrCode(w, http.StatusBadGateway, "platform_session_expired", "账号登录已失效，请重新登录该账号后再试", "")
	default:
		writeInternalErr(w, r, http.StatusBadGateway, err.Error(), err)
	}
}
