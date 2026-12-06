package handler

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	orderv1 "github.com/RVladislavv/shared/pkg/openapi/order/v1"
	inventoryv1 "github.com/RVladislavv/shared/pkg/proto/inventory/v1"
	paymentv1 "github.com/RVladislavv/shared/pkg/proto/payment/v1"
)

// OrderStatus — статус заказа
type OrderStatus string

const (
	OrderStatusPendingPayment OrderStatus = "PENDING_PAYMENT"
	OrderStatusPaid           OrderStatus = "PAID"
	OrderStatusCancelled      OrderStatus = "CANCELLED"
)

// PaymentMethod — способ оплаты заказа
type PaymentMethod string

const (
	PaymentMethodCard          PaymentMethod = "CARD"
	PaymentMethodSBP           PaymentMethod = "SBP"
	PaymentMethodCreditCard    PaymentMethod = "CREDIT_CARD"
	PaymentMethodInvestorMoney PaymentMethod = "INVESTOR_MONEY"
)

// Order представляет заказ на постройку космического корабля
type Order struct {
	OrderUUID       uuid.UUID
	HullUUID        uuid.UUID
	EngineUUID      uuid.UUID
	ShieldUUID      *uuid.UUID // опциональный
	WeaponUUID      *uuid.UUID // опциональный
	TotalPrice      int64      // в копейках
	TransactionUUID *uuid.UUID
	PaymentMethod   *PaymentMethod
	Status          OrderStatus
	CreatedAt       time.Time
}

// orderStore — хранилище заказов (in-memory)
type orderStore struct {
	mu     sync.RWMutex
	orders map[uuid.UUID]Order
}

// NewOrderStore создаёт новое пустое хранилище заказов
func NewOrderStore() *orderStore {
	return &orderStore{
		orders: make(map[uuid.UUID]Order),
	}
}

// handler реализует интерфейс orderv1.Handler, сгенерированный ogen
type handler struct {
	orderv1.UnimplementedHandler
	inventoryClient inventoryv1.InventoryServiceClient
	paymentClient   paymentv1.PaymentServiceClient
	store           *orderStore
}

// NewHandler создаёт новый обработчик заказов
func NewHandler(
	inventoryClient inventoryv1.InventoryServiceClient,
	paymentClient paymentv1.PaymentServiceClient,
	store *orderStore,
) *handler {
	return &handler{
		inventoryClient: inventoryClient,
		paymentClient:   paymentClient,
		store:           store,
	}
}

// SetupServer создаёт OpenAPI сервер на основе обработчика
func SetupServer(h *handler) (*orderv1.Server, error) {
	return orderv1.NewServer(h)
}

// GetOrder реализует операцию getOrder (пример реализации)
// GET /api/v1/orders/{order_uuid}.
func (h *handler) GetOrder(_ context.Context, params orderv1.GetOrderParams) (orderv1.GetOrderRes, error) {
	// 1. Найти заказ в store (с блокировкой для thread-safety)
	h.store.mu.RLock()
	order, ok := h.store.orders[params.OrderUUID]
	h.store.mu.RUnlock()

	// 2. Если не найден — вернуть 404
	if !ok {
		return &orderv1.GetOrderNotFound{
			Code:    http.StatusNotFound,
			Message: "заказ не найден",
		}, nil
	}

	// 3. Преобразовать в DTO и вернуть
	var shieldUUID orderv1.OptNilUUID
	if order.ShieldUUID != nil {
		shieldUUID = orderv1.NewOptNilUUID(*order.ShieldUUID)
	}

	var weaponUUID orderv1.OptNilUUID
	if order.WeaponUUID != nil {
		weaponUUID = orderv1.NewOptNilUUID(*order.WeaponUUID)
	}

	var transactionUUID orderv1.OptNilUUID
	if order.TransactionUUID != nil {
		transactionUUID = orderv1.NewOptNilUUID(*order.TransactionUUID)
	}

	var paymentMethod orderv1.OptNilPaymentMethod
	if order.PaymentMethod != nil {
		paymentMethod = orderv1.NewOptNilPaymentMethod(orderv1.PaymentMethod(*order.PaymentMethod))
	}

	return &orderv1.OrderDto{
		OrderUUID:       order.OrderUUID,
		HullUUID:        order.HullUUID,
		EngineUUID:      order.EngineUUID,
		ShieldUUID:      shieldUUID,
		WeaponUUID:      weaponUUID,
		TotalPrice:      order.TotalPrice,
		TransactionUUID: transactionUUID,
		PaymentMethod:   paymentMethod,
		Status:          orderv1.OrderStatus(order.Status),
		CreatedAt:       order.CreatedAt,
	}, nil
}

// CreateOrder реализует операцию createOrder
// POST /api/v1/orders
func (h *handler) CreateOrder(
	ctx context.Context,
	req *orderv1.CreateOrderRequest,
) (orderv1.CreateOrderRes, error) {
	//     // 1. Валидация: hull_uuid и engine_uuid обязательны
	//     // 2. Получить детали через InventoryService.ListParts
	//     // 3. Проверить stock_quantity > 0
	//     // 4. Вычислить total_price
	//     // 5. Сгенерировать order_uuid (UUID v4)
	//     // 6. Создать заказ со статусом PENDING_PAYMENT
	//     // 7. Сохранить в store
	//     // 8. Вернуть order_uuid и total_price
	if req.GetEngineUUID() == uuid.Nil {
		return &orderv1.CreateOrderBadRequest{
			Code:    http.StatusBadRequest,
			Message: "engine_uuid обязателен",
		}, nil
	}

	if req.GetHullUUID() == uuid.Nil {
		return &orderv1.CreateOrderBadRequest{
			Code:    http.StatusBadRequest,
			Message: "hull_uuid обязателен",
		}, nil
	}
	listParts, err := h.inventoryClient.ListParts(ctx, &inventoryv1.ListPartsRequest{Uuids: []string{req.GetHullUUID().String(), req.GetEngineUUID().String()}})
	if err != nil {
		st, ok := status.FromError(err)
		if !ok {
			return nil, err
		}
		if st.Code() == codes.NotFound {
			return &orderv1.CreateOrderNotFound{
				Code:    http.StatusNotFound,
				Message: "не найдено",
			}, nil
		}
		if st.Code() == codes.InvalidArgument {
			return &orderv1.CreateOrderBadRequest{
				Code:    http.StatusBadRequest,
				Message: "не верный аргумент",
			}, nil
		}
		return nil, st.Err()
	}

	var total_price int64 = 0
	for _, el := range listParts.Parts {
		if el.StockQuantity == 0 {
			return &orderv1.CreateOrderConflict{
				Code:    http.StatusConflict,
				Message: "нет на складе",
			}, nil
		}
		total_price += el.Price
	}

	order_uuid := uuid.New()

	newOrder := &Order{
		OrderUUID:       order_uuid,
		HullUUID:        req.GetHullUUID(),
		EngineUUID:      req.GetEngineUUID(),
		ShieldUUID:      nil,
		WeaponUUID:      nil,
		TotalPrice:      total_price,
		TransactionUUID: nil,
		PaymentMethod:   nil,
		Status:          OrderStatusPendingPayment,
		CreatedAt:       time.Now(),
	}

	h.store.mu.Lock()
	h.store.orders[order_uuid] = *newOrder
	h.store.mu.Unlock()

	return &orderv1.CreateOrderResponse{
		OrderUUID:  order_uuid,
		TotalPrice: total_price,
	}, nil
}

func httpToGRPCMethod(method orderv1.PaymentMethod) paymentv1.PaymentMethod {
	res := 0
	// убрать потом магические числа
	switch method {
	case "CARD":
		res = 1
	case "SBP":
		res = 2
	case "CREDIT_CARD":
		res = 3
	case "INVESTOR_MONEY":
		res = 4
	default:
		res = 0
	}

	return paymentv1.PaymentMethod(res)
}

// PayOrder реализует операцию payOrder
// POST /api/v1/orders/{order_uuid}/pay
func (h *handler) PayOrder(ctx context.Context, req *orderv1.PayOrderRequest, params orderv1.PayOrderParams) (orderv1.PayOrderRes, error) {
	//     // 1. Найти заказ в store
	//     // 2. Проверить статус == PENDING_PAYMENT
	//     // 3. Вызвать h.paymentClient.PayOrder для обработки платежа
	//     // 4. Обновить статус на PAID и сохранить transaction_uuid
	//     // 5. Вернуть transaction_uuid
	h.store.mu.RLock()
	o, ok := h.store.orders[params.OrderUUID]
	h.store.mu.RUnlock()
	if !ok {
		return &orderv1.PayOrderNotFound{
			Code:    http.StatusNotFound,
			Message: "не найден",
		}, nil
	}
	if o.Status != OrderStatusPendingPayment {
		return &orderv1.PayOrderConflict{
			Code:    http.StatusConflict,
			Message: "неверный статус",
		}, nil
	}
	method := httpToGRPCMethod(req.GetPaymentMethod())
	arg := &paymentv1.PayOrderRequest{
		OrderUuid:     params.OrderUUID.String(),
		PaymentMethod: method,
	}
	resp, err := h.paymentClient.PayOrder(ctx, arg)
	if err != nil {
		st, ok := status.FromError(err)
		if !ok {
			return nil, err
		}
		if st.Code() == codes.NotFound {
			return &orderv1.PayOrderNotFound{
				Code:    http.StatusNotFound,
				Message: "не найдено",
			}, nil
		}
		if st.Code() == codes.InvalidArgument {
			return &orderv1.PayOrderBadRequest{
				Code:    http.StatusBadRequest,
				Message: "не верный аргумент",
			}, nil
		}
		return nil, st.Err()
	}

	o.Status = OrderStatusPaid
	s := resp.GetTransactionUuid()
	id, err := uuid.Parse(s)
	if err != nil {
		return &orderv1.PayOrderInternalServerError{
			Code:    http.StatusInternalServerError,
			Message: "ошибка парсинга айди",
		}, nil
	}

	o.TransactionUUID = &id
	m := req.GetPaymentMethod()
	pm := PaymentMethod(m)
	o.PaymentMethod = &pm

	h.store.mu.Lock()
	h.store.orders[params.OrderUUID] = o
	h.store.mu.Unlock()

	return &orderv1.PayOrderResponse{
		TransactionUUID: id,
	}, nil // в конце поменять
}

// CancelOrder реализует операцию cancelOrder
// POST /api/v1/orders/{order_uuid}/cancel
func (h *handler) CancelOrder(ctx context.Context, params orderv1.CancelOrderParams) (orderv1.CancelOrderRes, error) {
	//     // 1. Найти заказ в store
	//     // 2. Проверить статус == PENDING_PAYMENT
	//     // 3. Обновить статус на CANCELLED
	//     // 4. Вернуть success
	h.store.mu.RLock()
	o, ok := h.store.orders[params.OrderUUID]
	h.store.mu.RUnlock()
	if !ok {
		return &orderv1.CancelOrderNotFound{
			Code:    http.StatusNotFound,
			Message: "не найден",
		}, nil
	}

	if o.Status != OrderStatusPendingPayment {
		return &orderv1.CancelOrderConflict{
			Code:    http.StatusConflict,
			Message: "неверный статус",
		}, nil
	}
	o.Status = OrderStatusCancelled

	h.store.mu.Lock()
	h.store.orders[params.OrderUUID] = o
	h.store.mu.Unlock()

	return &orderv1.CancelOrderResponse{}, nil
}
