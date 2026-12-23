package mtop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestItemEditDetailViewAndEditItemContent(t *testing.T) {
	var uploadedCount int
	var capturedEdit map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "editDetail"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ret": []string{"SUCCESS::调用成功"},
				"data": map[string]any{
					"itemId":     "123456",
					"itemStatus": "0",
					"quantity":   "5",
					"itemTextDTO": map[string]any{
						"title":             "旧标题",
						"desc":              "旧描述",
						"titleDescSeparate": "true",
					},
					"itemPriceDTO": map[string]any{
						"priceInCent":     "990",
						"origPriceInCent": "1990",
					},
					"itemCatDTO": map[string]any{
						"catId":        "50023914",
						"catName":      "电子资料",
						"channelCatId": "202036301",
					},
					"imageInfoDOList": []any{
						map[string]any{"url": "//img.alicdn.com/old1.jpg", "widthSize": 800, "heightSize": 800, "major": true, "type": 0, "status": "done"},
						map[string]any{"url": "https://img.alicdn.com/old2.jpg", "widthSize": 800, "heightSize": 600, "major": false, "type": 0, "status": "done"},
					},
				},
			})
		case strings.Contains(r.URL.Path, "idleitem.edit"):
			_ = r.ParseForm()
			_ = json.Unmarshal([]byte(r.FormValue("data")), &capturedEdit)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ret":  []string{"SUCCESS::调用成功"},
				"data": map[string]any{"itemId": "123456", "success": true},
			})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.Error(w, "unexpected", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &ClientImpl{
		HTTPClient:        srv.Client(),
		ItemEditDetailURL: srv.URL + "/h5/mtop.idle.pc.idleitem.editDetail/1.0/",
		ItemEditURL:       srv.URL + "/h5/mtop.idle.pc.idleitem.edit/1.0/",
	}
	cookies := "_m_h5_tk=abc_123; unb=10001"

	detail, err := client.FetchItemEditDetail(context.Background(), cookies, "123456")
	if err != nil {
		t.Fatalf("FetchItemEditDetail failed: %v", err)
	}
	view := detail.DetailView()
	if view.Title != "旧标题" || view.PriceCents != 990 || len(view.Images) != 2 {
		t.Fatalf("unexpected view: %+v", view)
	}
	if view.Images[0].URL != "https://img.alicdn.com/old1.jpg" {
		t.Fatalf("expected protocol-relative URL normalized, got %q", view.Images[0].URL)
	}

	// 测试重排已有图片并更新标题/价格（不触发外部上传）。
	newTitle := "新标题"
	newDesc := "新描述"
	newPrice := int64(1290)
	res, err := client.EditItemContent(context.Background(), cookies, ItemContentEditRequest{
		ItemID:      "123456",
		Title:       &newTitle,
		Description: &newDesc,
		PriceCents:  &newPrice,
		Images: []ItemContentImage{
			{ExistingURL: "https://img.alicdn.com/old2.jpg"},
			{ExistingURL: "https://img.alicdn.com/old1.jpg"},
		},
	})
	if err != nil {
		t.Fatalf("EditItemContent failed: %v", err)
	}
	if uploadedCount != 0 {
		t.Fatalf("unexpected upload count: %d", uploadedCount)
	}
	if res.Title != "新标题" || res.PriceCents != 1290 || len(res.Images) != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Images[0].URL != "https://img.alicdn.com/old2.jpg" || !res.Images[0].Major {
		t.Fatalf("expected old2 promoted to major, got %+v", res.Images)
	}
	imgList, _ := capturedEdit["imageInfoDOList"].([]any)
	if len(imgList) != 2 {
		t.Fatalf("expected 2 images in edit payload, got %d", len(imgList))
	}
	firstImg := mapFromAny(imgList[0])
	if mtopString(firstImg["url"]) != "https://img.alicdn.com/old2.jpg" || firstImg["major"] != true {
		t.Fatalf("unexpected first image in payload: %+v", firstImg)
	}
}
