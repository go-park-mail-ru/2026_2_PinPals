package user

import (
	"context"
	"net/http"
	"strconv"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	userv1 "2026_2_PinPals/gen/user/v1"
	"2026_2_PinPals/pkg/images"

	"google.golang.org/protobuf/types/known/emptypb"
)

type Handler struct {
	baseURL       string
	client        userv1.UserServiceClient
	rpc           handler.RPC
	secureCookies bool
}

func NewHandler(client userv1.UserServiceClient, rpc handler.RPC, secureCookies bool, baseURL string) *Handler {
	return &Handler{
		baseURL:       baseURL,
		client:        client,
		rpc:           rpc,
		secureCookies: secureCookies,
	}
}

func (h *Handler) ServeUsers(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 5 && parts[3] == "me" && parts[4] == "subscriptions" {
		h.listSubscriptions(w, r)
		return
	}
	if len(parts) == 4 && parts[3] == "me" {
		h.handleMe(w, r)
		return
	}
	if len(parts) == 4 && parts[3] == "search" {
		if r.Method != http.MethodGet {
			handler.MethodNotAllowed(w)
			return
		}
		query, limit, offset, valid := handler.ParseSearchQuery(r)
		if !valid {
			handler.WriteError(w, http.StatusBadRequest, "некорректные параметры поиска")
			return
		}
		request := &userv1.SearchUsersRequest{Query: query, Limit: int32(limit), Offset: int32(offset)}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *userv1.SearchUsersRequest) (*userv1.SearchUsersResponse, error) {
			return h.client.SearchUsers(ctx, value)
		})
		if ok {
			handler.WriteJSON(w, http.StatusOK, dto.UserSearchToHTTP(response))
		}
		return
	}
	if len(parts) == 5 && parts[4] == "subscription" {
		h.handleSubscription(w, r, parts[3])
		return
	}
	if len(parts) == 4 {
		userID, valid := handler.ParseID(parts[3])
		if !valid {
			handler.WriteError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
			return
		}
		if r.Method != http.MethodGet {
			handler.MethodNotAllowed(w)
			return
		}
		request := &userv1.GetUserRequest{UserId: int32(userID)}
		response, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *userv1.GetUserRequest) (*userv1.PublicUserResponse, error) {
			return h.client.GetUser(ctx, value)
		})
		if ok {
			handler.WriteJSON(w, http.StatusOK, dto.PublicUserToHTTP(response))
		}
		return
	}
	handler.WriteError(w, http.StatusNotFound, "маршрут не найден")
}

func (h *Handler) handleSubscription(w http.ResponseWriter, r *http.Request, rawUserID string) {
	userID, valid := handler.ParseID(rawUserID)
	if !valid {
		handler.WriteError(w, http.StatusBadRequest, "некорректный идентификатор пользователя")
		return
	}
	request := &userv1.SubscribeRequest{UserId: int32(userID)}
	switch r.Method {
	case http.MethodPost:
		_, ok := handler.CallRPC(h.rpc, w, r, request, func(ctx context.Context, value *userv1.SubscribeRequest) (*emptypb.Empty, error) {
			return h.client.Subscribe(ctx, value)
		})
		if ok {
			w.WriteHeader(http.StatusNoContent)
		}
	case http.MethodDelete:
		unsubscribeRequest := &userv1.UnsubscribeRequest{UserId: int32(userID)}
		_, ok := handler.CallRPC(h.rpc, w, r, unsubscribeRequest, func(ctx context.Context, value *userv1.UnsubscribeRequest) (*emptypb.Empty, error) {
			return h.client.Unsubscribe(ctx, value)
		})
		if ok {
			w.WriteHeader(http.StatusNoContent)
		}
	default:
		handler.MethodNotAllowed(w)
	}
}

func (h *Handler) listSubscriptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		handler.MethodNotAllowed(w)
		return
	}
	q := r.URL.Query()
	req := &userv1.ListSubscriptionsRequest{Limit: 20}
	for key, dst := range map[string]*int32{"limit": &req.Limit, "offset": &req.Offset} {
		if !q.Has(key) {
			continue
		}
		n, err := strconv.ParseInt(q.Get(key), 10, 32)
		if err != nil || len(q[key]) != 1 || n < 0 || key == "limit" && (n < 1 || n > 100) {
			handler.WriteError(w, 400, "некорректный "+key)
			return
		}
		*dst = int32(n)
	}
	resp, ok := handler.CallRPC(h.rpc, w, r, req, func(ctx context.Context, v *userv1.ListSubscriptionsRequest) (*userv1.ListSubscriptionsResponse, error) {
		return h.client.ListSubscriptions(ctx, v)
	})
	if !ok {
		return
	}
	out := dto.SubscriptionList{Users: make([]dto.SubscriptionItem, 0, len(resp.Users))}
	for _, u := range resp.Users {
		item := dto.SubscriptionItem{UserID: u.UserId, UserTag: u.UserTag}
		if u.AvatarUrl != nil {
			url := images.PublicURL(h.baseURL, *u.AvatarUrl)
			item.AvatarURL = &url
		}
		out.Users = append(out.Users, item)
	}
	w.Header().Set("Cache-Control", "private, no-store")
	handler.WriteJSON(w, http.StatusOK, out)
}
