package user

import (
	"context"
	"net/http"

	"2026_2_PinPals/gateway/dto"
	"2026_2_PinPals/gateway/handler"
	userv1 "2026_2_PinPals/gen/user/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

type Handler struct {
	client        userv1.UserServiceClient
	rpc           handler.RPC
	secureCookies bool
}

func NewHandler(client userv1.UserServiceClient, rpc handler.RPC, secureCookies bool) *Handler {
	return &Handler{
		client:        client,
		rpc:           rpc,
		secureCookies: secureCookies,
	}
}

func (h *Handler) ServeUsers(w http.ResponseWriter, r *http.Request, parts []string) {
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
