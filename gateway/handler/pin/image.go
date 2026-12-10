package pin

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"time"

	"2026_2_PinPals/gateway/handler"
	pinv1 "2026_2_PinPals/gen/pin/v1"
)

func (h *Handler) ServeImage(w http.ResponseWriter, r *http.Request, filename string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		handler.MethodNotAllowed(w)
		return
	}
	if filename == "" || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		handler.WriteError(w, http.StatusBadRequest, "Некорректное имя файла изображения")
		return
	}
	request := &pinv1.GetImageRequest{Filename: filename}
	response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *pinv1.GetImageRequest) (*pinv1.GetImageResponse, error) {
		return h.client.GetImage(ctx, value)
	})
	if !ok {
		return
	}
	if response.GetContentType() != "" {
		w.Header().Set("Content-Type", response.GetContentType())
	}
	modifiedAt := time.Time{}
	if response.GetModifiedAt() != nil {
		modifiedAt = response.GetModifiedAt().AsTime()
	}
	http.ServeContent(w, r, filename, modifiedAt, bytes.NewReader(response.GetFileData()))
}
