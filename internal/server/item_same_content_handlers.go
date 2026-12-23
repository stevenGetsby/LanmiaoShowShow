package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	itemapp "xianyu-go/internal/application/items"
	"xianyu-go/internal/auth"
)

const maxSameContentDownShelfTargets = 50

type sameContentSourceItem struct {
	ItemID    string `json:"item_id"`
	ItemTitle string `json:"item_title"`
	ItemPrice string `json:"item_price"`
}

type sameContentPreviewRequest struct {
	SourceCookieID   string                  `json:"source_cookie_id"`
	SourceItemID     string                  `json:"source_item_id"`
	SourceItems      []sameContentSourceItem `json:"source_items"`
	ExcludeCookieIDs []string                `json:"exclude_cookie_ids"`
	MatchPrice       bool                    `json:"match_price"`
}

type sameContentMatchDTO struct {
	CookieID        string `json:"cookie_id"`
	AccountNickname string `json:"account_nickname"`
	ItemID          string `json:"item_id"`
	ItemTitle       string `json:"item_title"`
	ItemPrice       string `json:"item_price"`
	ItemImage       string `json:"item_image"`
}

type sameContentGroupDTO struct {
	SourceItemID string                `json:"source_item_id"`
	SourceTitle  string                `json:"source_title"`
	SourcePrice  string                `json:"source_price"`
	Matches      []sameContentMatchDTO `json:"matches"`
}

type sameContentPreviewResponse struct {
	Success bool                  `json:"success"`
	Groups  []sameContentGroupDTO `json:"groups"`
	Total   int                   `json:"total"`
}

type sameContentTarget struct {
	CookieID string `json:"cookie_id"`
	ItemID   string `json:"item_id"`
}

type sameContentDownShelfRequest struct {
	Targets     []sameContentTarget `json:"targets"`
	DeleteLocal bool                `json:"delete_local"`
}

type sameContentDownShelfResult struct {
	CookieID        string `json:"cookie_id"`
	ItemID          string `json:"item_id"`
	Success         bool   `json:"success"`
	Status          string `json:"status"`
	Message         string `json:"message"`
	LocalDeleted    bool   `json:"local_deleted"`
	CookiePersisted bool   `json:"cookie_persisted"`
}

type sameContentDownShelfResponse struct {
	Success       bool                         `json:"success"`
	Total         int                          `json:"total"`
	Succeeded     int                          `json:"succeeded"`
	Failed        int                          `json:"failed"`
	Skipped       int                          `json:"skipped"`
	StoppedReason string                       `json:"stopped_reason,omitempty"`
	Results       []sameContentDownShelfResult `json:"results"`
}

// normalizeMatchTitle 归一化商品标题用于跨账号同内容匹配（去首尾空白、折叠连续空白、转小写）。
func normalizeMatchTitle(raw string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	return strings.Join(fields, " ")
}

// normalizeMatchPrice 归一化价格字符串（去除货币符号和空白）。
func normalizeMatchPrice(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "¥")
	s = strings.TrimPrefix(s, "￥")
	return strings.TrimSpace(s)
}

// previewSameContentItems 查找当前用户其他账号下与源商品同内容的在售本地记录，仅预览不修改任何平台或本地数据。
func (s *Server) previewSameContentItems(w http.ResponseWriter, r *http.Request) {
	sess := auth.SessionFromContext(r.Context())
	if sess == nil {
		writeErr(w, http.StatusUnauthorized, "未授权访问")
		return
	}
	var req sameContentPreviewRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	allItems, err := s.itemCatalogApplication().ListForUser(r.Context(), sess.UserID, "")
	if err != nil {
		writeInternalErr(w, r, http.StatusInternalServerError, "查询商品失败", err)
		return
	}

	nicknames := map[string]string{}
	if accounts, accErr := s.accountSummaryApplication().ListSummaries(r.Context(), sess.UserID); accErr == nil {
		for _, acc := range accounts {
			label := strings.TrimSpace(acc.Nickname)
			if label == "" {
				label = strings.TrimSpace(acc.Remark)
			}
			if label == "" {
				label = acc.ID
			}
			nicknames[acc.ID] = label
		}
	}

	sources := append([]sameContentSourceItem(nil), req.SourceItems...)
	excludeCookies := map[string]struct{}{}
	for _, cid := range req.ExcludeCookieIDs {
		if trimmed := strings.TrimSpace(cid); trimmed != "" {
			excludeCookies[trimmed] = struct{}{}
		}
	}

	if srcCID, srcIID := strings.TrimSpace(req.SourceCookieID), strings.TrimSpace(req.SourceItemID); srcCID != "" && srcIID != "" {
		excludeCookies[srcCID] = struct{}{}
		for _, it := range allItems {
			if it.CookieID == srcCID && it.ItemID == srcIID {
				sources = append(sources, sameContentSourceItem{
					ItemID: it.ItemID, ItemTitle: it.ItemTitle, ItemPrice: it.ItemPrice,
				})
				break
			}
		}
	}

	if len(sources) == 0 {
		writeJSON(w, http.StatusOK, sameContentPreviewResponse{Success: true, Groups: []sameContentGroupDTO{}, Total: 0})
		return
	}

	groups := make([]sameContentGroupDTO, 0, len(sources))
	seenTarget := map[string]struct{}{}
	total := 0
	for _, src := range sources {
		normTitle := normalizeMatchTitle(src.ItemTitle)
		if normTitle == "" {
			continue
		}
		normPrice := normalizeMatchPrice(src.ItemPrice)
		group := sameContentGroupDTO{
			SourceItemID: src.ItemID,
			SourceTitle:  src.ItemTitle,
			SourcePrice:  src.ItemPrice,
			Matches:      []sameContentMatchDTO{},
		}
		for _, cand := range allItems {
			if _, excluded := excludeCookies[cand.CookieID]; excluded {
				continue
			}
			if normalizeMatchTitle(cand.ItemTitle) != normTitle {
				continue
			}
			if req.MatchPrice && normPrice != "" && normalizeMatchPrice(cand.ItemPrice) != normPrice {
				continue
			}
			targetKey := cand.CookieID + "::" + cand.ItemID
			if _, dup := seenTarget[targetKey]; dup {
				continue
			}
			seenTarget[targetKey] = struct{}{}
			nick := nicknames[cand.CookieID]
			if nick == "" {
				nick = cand.CookieID
			}
			group.Matches = append(group.Matches, sameContentMatchDTO{
				CookieID:        cand.CookieID,
				AccountNickname: nick,
				ItemID:          cand.ItemID,
				ItemTitle:       cand.ItemTitle,
				ItemPrice:       cand.ItemPrice,
				ItemImage:       itemImageFromDetail(cand.ItemDetail),
			})
			total++
		}
		if len(group.Matches) > 0 {
			groups = append(groups, group)
		}
	}

	writeJSON(w, http.StatusOK, sameContentPreviewResponse{Success: true, Groups: groups, Total: total})
}

// batchDownShelfSameContentItems 串行调用已验证的平台下架接口（mtop.taobao.idle.item.downshelf/2.0）下架用户确认的跨账号目标，
// 遇到会话失效或风控错误立即中止剩余项，避免扩大账号风险。
func (s *Server) batchDownShelfSameContentItems(w http.ResponseWriter, r *http.Request) {
	sess := auth.SessionFromContext(r.Context())
	if sess == nil {
		writeErr(w, http.StatusUnauthorized, "未授权访问")
		return
	}
	var req sameContentDownShelfRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if len(req.Targets) == 0 {
		writeErr(w, http.StatusBadRequest, "请至少选择一个目标商品")
		return
	}
	if len(req.Targets) > maxSameContentDownShelfTargets {
		writeErr(w, http.StatusBadRequest, "单次最多下架 50 个商品")
		return
	}

	// 去重并预先核对每个目标账号归属当前用户。
	seen := map[string]struct{}{}
	targets := make([]sameContentTarget, 0, len(req.Targets))
	for _, t := range req.Targets {
		cid := strings.TrimSpace(t.CookieID)
		iid := strings.TrimSpace(t.ItemID)
		if cid == "" || iid == "" {
			writeErr(w, http.StatusBadRequest, "目标商品的账号 ID 和商品 ID 不能为空")
			return
		}
		if !s.cookieOwnedByUser(r.Context(), sess.UserID, cid) {
			writeErr(w, http.StatusForbidden, "无权限操作账号: "+cid)
			return
		}
		key := cid + "::" + iid
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		targets = append(targets, sameContentTarget{CookieID: cid, ItemID: iid})
	}

	results := make([]sameContentDownShelfResult, 0, len(targets))
	succeeded, failed, skipped := 0, 0, 0
	stoppedReason := ""

	for i, target := range targets {
		if stoppedReason != "" {
			skipped++
			results = append(results, sameContentDownShelfResult{
				CookieID: target.CookieID, ItemID: target.ItemID,
				Success: false, Status: "skipped", Message: stoppedReason,
			})
			continue
		}
		if r.Context().Err() != nil {
			stoppedReason = "请求已取消"
			skipped++
			results = append(results, sameContentDownShelfResult{
				CookieID: target.CookieID, ItemID: target.ItemID,
				Success: false, Status: "skipped", Message: stoppedReason,
			})
			continue
		}
		// 串行温和节流：两个平台下架请求之间间隔 800ms。
		if i > 0 {
			timer := time.NewTimer(800 * time.Millisecond)
			select {
			case <-timer.C:
			case <-r.Context().Done():
				timer.Stop()
				stoppedReason = "请求已取消"
				skipped++
				results = append(results, sameContentDownShelfResult{
					CookieID: target.CookieID, ItemID: target.ItemID,
					Success: false, Status: "skipped", Message: stoppedReason,
				})
				continue
			}
		}

		outcome, err := s.itemPlatformLifecycleApplication().DownShelf(r.Context(), sess.UserID, target.CookieID, target.ItemID)
		res := sameContentDownShelfResult{
			CookieID:        target.CookieID,
			ItemID:          target.ItemID,
			CookiePersisted: outcome.CookiePersisted,
		}
		if err != nil {
			if outcome.PlatformSuccess {
				res.Success = true
				res.Status = "off_sale"
				res.Message = "平台已确认下架，但会话写回失败"
				succeeded++
				if req.DeleteLocal {
					if delErr := s.itemCatalogMutationApplication().Delete(r.Context(), target.CookieID, target.ItemID); delErr == nil {
						res.LocalDeleted = true
					}
				}
			} else {
				res.Success = false
				res.Status = "failed"
				res.Message = err.Error()
				failed++
				if errors.Is(err, itemapp.ErrDownShelfCredentialChanged) ||
					strings.Contains(err.Error(), "安全验证") ||
					strings.Contains(err.Error(), "登录已失效") {
					stoppedReason = "检测到账号验证或会话失效，已中止后续任务"
				}
			}
			results = append(results, res)
			continue
		}
		res.Success = outcome.PlatformSuccess
		res.Status = outcome.Status
		res.Message = outcome.Message
		if outcome.PlatformSuccess {
			succeeded++
			if req.DeleteLocal {
				if delErr := s.itemCatalogMutationApplication().Delete(r.Context(), target.CookieID, target.ItemID); delErr == nil {
					res.LocalDeleted = true
				}
			}
		} else {
			failed++
		}
		results = append(results, res)
	}

	setNoStore(w)
	writeJSON(w, http.StatusOK, sameContentDownShelfResponse{
		Success:       failed == 0 && skipped == 0,
		Total:         len(targets),
		Succeeded:     succeeded,
		Failed:        failed,
		Skipped:       skipped,
		StoppedReason: stoppedReason,
		Results:       results,
	})
}
