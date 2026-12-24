package carthttp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	cartapp "github.com/dujiao-next/internal/modules/cart/application"

	"github.com/gin-gonic/gin"
)

type fakeCartService struct {
	listResult  []cartapp.ItemDetail
	listErr     error
	mergeResult []cartapp.MergeItemResult
	mergeErr    error
	mergeInput  cartapp.MergeItemsInput
	clearErr    error
	clearedUser uint
}

func (f *fakeCartService) ListByUser(userID uint) ([]cartapp.ItemDetail, error) {
	return f.listResult, f.listErr
}

func (f *fakeCartService) UpsertItem(input cartapp.UpsertItemInput) error { return nil }

func (f *fakeCartService) RemoveItem(userID, productID, skuID uint) error { return nil }

func (f *fakeCartService) MergeItems(input cartapp.MergeItemsInput) ([]cartapp.MergeItemResult, error) {
	f.mergeInput = input
	return f.mergeResult, f.mergeErr
}

func (f *fakeCartService) Clear(userID uint) error {
	f.clearedUser = userID
	return f.clearErr
}

func TestMergeCartItemsReturnsPerItemResults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &fakeCartService{mergeResult: []cartapp.MergeItemResult{
		{ProductID: 1, SKUID: 10, Status: cartapp.MergeStatusMerged, Quantity: 3},
		{ProductID: 2, SKUID: 0, Status: cartapp.MergeStatusSkipped, Reason: cartapp.MergeReasonProductUnavailable},
	}}
	handler := NewUserHandler(svc)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set("user_id", uint(42))
	body := []byte(`{"items":[{"product_id":1,"sku_id":10,"quantity":3},{"product_id":2,"quantity":1}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/cart/merge", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	handler.MergeCartItems(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("http status = %d", recorder.Code)
	}
	if svc.mergeInput.UserID != 42 || len(svc.mergeInput.Items) != 2 {
		t.Fatalf("unexpected merge input: %+v", svc.mergeInput)
	}
	var resp struct {
		StatusCode int `json:"status_code"`
		Data       struct {
			Results []struct {
				ProductID uint   `json:"product_id"`
				Status    string `json:"status"`
				Reason    string `json:"reason"`
				Quantity  int    `json:"quantity"`
			} `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v body=%s", err, recorder.Body.String())
	}
	if resp.StatusCode != 0 {
		t.Fatalf("status_code = %d body=%s", resp.StatusCode, recorder.Body.String())
	}
	if len(resp.Data.Results) != 2 {
		t.Fatalf("want 2 results, got %d", len(resp.Data.Results))
	}
	if resp.Data.Results[0].Status != cartapp.MergeStatusMerged || resp.Data.Results[0].Quantity != 3 {
		t.Fatalf("unexpected first result: %+v", resp.Data.Results[0])
	}
	if resp.Data.Results[1].Status != cartapp.MergeStatusSkipped || resp.Data.Results[1].Reason != cartapp.MergeReasonProductUnavailable {
		t.Fatalf("unexpected second result: %+v", resp.Data.Results[1])
	}
}

func TestClearCartInvokesService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &fakeCartService{}
	handler := NewUserHandler(svc)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set("user_id", uint(42))
	c.Request = httptest.NewRequest(http.MethodDelete, "/cart", nil)

	handler.ClearCart(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("http status = %d", recorder.Code)
	}
	if svc.clearedUser != 42 {
		t.Fatalf("clear user = %d, want 42", svc.clearedUser)
	}
}
