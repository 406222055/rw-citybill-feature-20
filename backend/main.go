package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type OrderStatus string

const (
	StatusDraft     OrderStatus = "draft"
	StatusSettled   OrderStatus = "settled"
	StatusPaid      OrderStatus = "paid"
	StatusCancelled OrderStatus = "cancelled"
)

type Order struct {
	ID               string      `json:"id"`
	OrderNo          string      `json:"orderNo"`
	CustomerName     string      `json:"customerName"`
	Origin           string      `json:"origin"`
	Destination      string      `json:"destination"`
	VehicleType      string      `json:"vehicleType"`
	DistanceKM       float64     `json:"distanceKm"`
	WeightKG         float64     `json:"weightKg"`
	Urgent           bool        `json:"urgent"`
	Remark           string      `json:"remark"`
	BaseFee          int         `json:"baseFee"`
	DistanceFee      int         `json:"distanceFee"`
	WeightFee        int         `json:"weightFee"`
	UrgentFee        int         `json:"urgentFee"`
	TotalFee         int         `json:"totalFee"`
	Status           OrderStatus `json:"status"`
	SettlementID     string      `json:"settlementId,omitempty"`
	CreatedAt        time.Time   `json:"createdAt"`
	SettledAt        *time.Time  `json:"settledAt,omitempty"`
	PaidAt           *time.Time  `json:"paidAt,omitempty"`
	CancelledAt      *time.Time  `json:"cancelledAt,omitempty"`
	PaymentMethod    string      `json:"paymentMethod,omitempty"`
	SettlementRemark string      `json:"settlementRemark,omitempty"`
}

type Settlement struct {
	ID            string     `json:"id"`
	SettlementNo  string     `json:"settlementNo"`
	OrderID       string     `json:"orderId"`
	OrderNo       string     `json:"orderNo"`
	CustomerName  string     `json:"customerName"`
	ReceivableFee int        `json:"receivableFee"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"createdAt"`
	PaidAt        *time.Time `json:"paidAt,omitempty"`
	PaymentMethod string     `json:"paymentMethod,omitempty"`
	Remark        string     `json:"remark,omitempty"`
}

type AttachmentCategory string

const (
	CategoryDamageProof   AttachmentCategory = "damage_proof"
	CategorySignedReceipt AttachmentCategory = "signed_receipt"
	CategoryPaymentProof  AttachmentCategory = "payment_proof"
	CategoryOther         AttachmentCategory = "other"
)

type Attachment struct {
	ID           string             `json:"id"`
	FileName     string             `json:"fileName"`
	FilePath     string             `json:"filePath"`
	FileSize     int64              `json:"fileSize"`
	FileType     string             `json:"fileType"`
	FileHash     string             `json:"fileHash"`
	Category     AttachmentCategory `json:"category"`
	OrderID      string             `json:"orderId,omitempty"`
	SettlementID string             `json:"settlementId,omitempty"`
	CreatedAt    time.Time          `json:"createdAt"`
	DeletedAt    *time.Time         `json:"deletedAt,omitempty"`
}

type AttachmentDeletionLog struct {
	ID           string    `json:"id"`
	AttachmentID string    `json:"attachmentId"`
	FileName     string    `json:"fileName"`
	Category     string    `json:"category"`
	OrderID      string    `json:"orderId,omitempty"`
	SettlementID string    `json:"settlementId,omitempty"`
	DeletedAt    time.Time `json:"deletedAt"`
}

type AuditLog struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"orderId"`
	Action    string    `json:"action"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type StoreData struct {
	Orders              []Order                 `json:"orders"`
	Settlements         []Settlement            `json:"settlements"`
	AuditLogs           []AuditLog              `json:"auditLogs"`
	Attachments         []Attachment            `json:"attachments"`
	AttachmentDeletions []AttachmentDeletionLog `json:"attachmentDeletions"`
}

type App struct {
	mu        sync.Mutex
	dataFile  string
	uploadDir string
	data      StoreData
}

type createOrderRequest struct {
	CustomerName string  `json:"customerName"`
	Origin       string  `json:"origin"`
	Destination  string  `json:"destination"`
	VehicleType  string  `json:"vehicleType"`
	DistanceKM   float64 `json:"distanceKm"`
	WeightKG     float64 `json:"weightKg"`
	Urgent       bool    `json:"urgent"`
	Remark       string  `json:"remark"`
}

type settleRequest struct {
	Remark string `json:"remark"`
}

type payRequest struct {
	PaymentMethod string `json:"paymentMethod"`
}

func main() {
	dataFile := os.Getenv("CITY_BILLING_DATA")
	if dataFile == "" {
		dataFile = filepath.Join(".", "data.json")
	}

	uploadDir := os.Getenv("CITY_BILLING_UPLOADS")
	if uploadDir == "" {
		uploadDir = filepath.Join(".", "uploads")
	}
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		log.Fatalf("create upload directory: %v", err)
	}

	app := &App{dataFile: dataFile, uploadDir: uploadDir}
	if err := app.load(); err != nil {
		log.Fatalf("load data: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/overview", app.handleOverview)
	mux.HandleFunc("/api/orders", app.handleOrders)
	mux.HandleFunc("/api/orders/", app.handleOrderAction)
	mux.HandleFunc("/api/settlements", app.handleSettlements)
	mux.HandleFunc("/api/audit-logs", app.handleAuditLogs)
	mux.HandleFunc("/api/attachments/upload", app.handleAttachmentUpload)
	mux.HandleFunc("/api/attachments/", app.handleAttachmentAction)
	mux.HandleFunc("/api/attachments", app.handleAttachmentList)
	mux.HandleFunc("/api/export", app.handleExport)

	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	frontendDir := filepath.Clean(filepath.Join(filepath.Dir(exePath), "..", "frontend"))
	mux.Handle("/", http.FileServer(http.Dir(frontendDir)))

	addr := "127.0.0.1:8327"
	log.Printf("city billing service listening on http://%s", addr)
	if err := http.ListenAndServe(addr, withCORS(mux)); err != nil {
		log.Fatal(err)
	}
}

func (a *App) load() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	content, err := os.ReadFile(a.dataFile)
	if errors.Is(err, os.ErrNotExist) {
		now := time.Now()
		a.data = StoreData{
			Orders: []Order{
				newSeedOrder("ORD-20260619-001", "星河便利店", "成都高新区仓", "天府三街门店", "van", 18.4, 320, false, now.Add(-3*time.Hour)),
				newSeedOrder("ORD-20260619-002", "锦城生鲜", "龙泉分拨中心", "春熙路前置仓", "truck", 31.2, 860, true, now.Add(-90*time.Minute)),
			},
			Settlements:         []Settlement{},
			AuditLogs:           []AuditLog{},
			Attachments:         []Attachment{},
			AttachmentDeletions: []AttachmentDeletionLog{},
		}
		for i := range a.data.Orders {
			a.data.Orders[i].ID = newID("ord")
			a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
				ID:        newID("log"),
				OrderID:   a.data.Orders[i].ID,
				Action:    "seed",
				Message:   "初始化演示订单",
				CreatedAt: a.data.Orders[i].CreatedAt,
			})
		}
		return a.saveLocked()
	}
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(content))) == 0 {
		a.data = StoreData{}
		return nil
	}
	return json.Unmarshal(content, &a.data)
}

func newSeedOrder(orderNo, customer, origin, destination, vehicle string, distance, weight float64, urgent bool, createdAt time.Time) Order {
	order := Order{
		OrderNo:      orderNo,
		CustomerName: customer,
		Origin:       origin,
		Destination:  destination,
		VehicleType:  vehicle,
		DistanceKM:   distance,
		WeightKG:     weight,
		Urgent:       urgent,
		Status:       StatusDraft,
		CreatedAt:    createdAt,
		Remark:       "种子演示数据",
	}
	applyPricing(&order)
	return order
}

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	var totalOrders, draftOrders, settledOrders, paidOrders, cancelledOrders int
	var receivable, paid int
	for _, order := range a.data.Orders {
		totalOrders++
		switch order.Status {
		case StatusDraft:
			draftOrders++
			receivable += order.TotalFee
		case StatusSettled:
			settledOrders++
			receivable += order.TotalFee
		case StatusPaid:
			paidOrders++
			paid += order.TotalFee
		case StatusCancelled:
			cancelledOrders++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"totalOrders":     totalOrders,
		"draftOrders":     draftOrders,
		"settledOrders":   settledOrders,
		"paidOrders":      paidOrders,
		"cancelledOrders": cancelledOrders,
		"receivableFee":   receivable,
		"paidFee":         paid,
	})
}

func (a *App) handleOrders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		orders := append([]Order(nil), a.data.Orders...)
		a.mu.Unlock()
		sort.Slice(orders, func(i, j int) bool {
			return orders[i].CreatedAt.After(orders[j].CreatedAt)
		})
		writeJSON(w, http.StatusOK, orders)
	case http.MethodPost:
		var req createOrderRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		order, err := buildOrder(req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		a.mu.Lock()
		a.data.Orders = append(a.data.Orders, order)
		a.appendAuditLocked(order.ID, "create", "创建订单并完成自动计费")
		err = a.saveLocked()
		a.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存订单失败")
			return
		}
		writeJSON(w, http.StatusCreated, order)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleOrderAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/orders/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	id, action := parts[0], parts[1]
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch action {
	case "settle":
		var req settleRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.settleOrder(w, id, req.Remark)
	case "pay":
		var req payRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.payOrder(w, id, req.PaymentMethod)
	case "cancel":
		a.cancelOrder(w, id)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) settleOrder(w http.ResponseWriter, orderID, remark string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusDraft {
		writeError(w, http.StatusConflict, "只有待结算订单可以生成结算单")
		return
	}
	now := time.Now()
	settlement := Settlement{
		ID:            newID("set"),
		SettlementNo:  nextBizNo("SET"),
		OrderID:       order.ID,
		OrderNo:       order.OrderNo,
		CustomerName:  order.CustomerName,
		ReceivableFee: order.TotalFee,
		Status:        "unpaid",
		CreatedAt:     now,
		Remark:        strings.TrimSpace(remark),
	}
	order.Status = StatusSettled
	order.SettlementID = settlement.ID
	order.SettledAt = &now
	order.SettlementRemark = settlement.Remark
	a.data.Settlements = append(a.data.Settlements, settlement)
	a.appendAuditLocked(order.ID, "settle", "生成结算单 "+settlement.SettlementNo)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存结算单失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": order, "settlement": settlement})
}

func (a *App) payOrder(w http.ResponseWriter, orderID, paymentMethod string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusSettled {
		writeError(w, http.StatusConflict, "只有已出结算单的订单可以确认收款")
		return
	}
	paymentMethod = strings.TrimSpace(paymentMethod)
	if paymentMethod == "" {
		writeError(w, http.StatusBadRequest, "请选择收款方式")
		return
	}

	now := time.Now()
	order.Status = StatusPaid
	order.PaidAt = &now
	order.PaymentMethod = paymentMethod

	for i := range a.data.Settlements {
		if a.data.Settlements[i].ID == order.SettlementID {
			a.data.Settlements[i].Status = "paid"
			a.data.Settlements[i].PaidAt = &now
			a.data.Settlements[i].PaymentMethod = paymentMethod
			break
		}
	}
	a.appendAuditLocked(order.ID, "pay", "确认收款："+paymentMethod)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存收款状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) cancelOrder(w http.ResponseWriter, orderID string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status == StatusPaid {
		writeError(w, http.StatusConflict, "已收款订单不能取消")
		return
	}
	if order.Status == StatusCancelled {
		writeError(w, http.StatusConflict, "订单已取消")
		return
	}
	now := time.Now()
	order.Status = StatusCancelled
	order.CancelledAt = &now
	a.appendAuditLocked(order.ID, "cancel", "取消订单")

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存取消状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) handleSettlements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	settlements := append([]Settlement(nil), a.data.Settlements...)
	a.mu.Unlock()
	sort.Slice(settlements, func(i, j int) bool {
		return settlements[i].CreatedAt.After(settlements[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, settlements)
}

func (a *App) handleAuditLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	logs := append([]AuditLog(nil), a.data.AuditLogs...)
	a.mu.Unlock()
	sort.Slice(logs, func(i, j int) bool {
		return logs[i].CreatedAt.After(logs[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, logs)
}

func buildOrder(req createOrderRequest) (Order, error) {
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	req.Origin = strings.TrimSpace(req.Origin)
	req.Destination = strings.TrimSpace(req.Destination)
	req.VehicleType = strings.TrimSpace(req.VehicleType)
	if req.CustomerName == "" || req.Origin == "" || req.Destination == "" {
		return Order{}, errors.New("客户、起点和终点都不能为空")
	}
	if req.VehicleType == "" {
		req.VehicleType = "van"
	}
	if req.DistanceKM <= 0 {
		return Order{}, errors.New("配送公里数必须大于 0")
	}
	if req.WeightKG <= 0 {
		return Order{}, errors.New("货物重量必须大于 0")
	}
	order := Order{
		ID:           newID("ord"),
		OrderNo:      nextBizNo("ORD"),
		CustomerName: req.CustomerName,
		Origin:       req.Origin,
		Destination:  req.Destination,
		VehicleType:  req.VehicleType,
		DistanceKM:   req.DistanceKM,
		WeightKG:     req.WeightKG,
		Urgent:       req.Urgent,
		Remark:       strings.TrimSpace(req.Remark),
		Status:       StatusDraft,
		CreatedAt:    time.Now(),
	}
	applyPricing(&order)
	return order, nil
}

func applyPricing(order *Order) {
	baseFeeByVehicle := map[string]int{
		"bike":  1500,
		"van":   2800,
		"truck": 4600,
	}
	base, ok := baseFeeByVehicle[order.VehicleType]
	if !ok {
		base = baseFeeByVehicle["van"]
		order.VehicleType = "van"
	}
	order.BaseFee = base
	order.DistanceFee = int(math.Round(order.DistanceKM * 420))
	overWeight := math.Max(0, order.WeightKG-100)
	order.WeightFee = int(math.Round(overWeight * 8))
	if order.Urgent {
		order.UrgentFee = int(math.Round(float64(order.BaseFee+order.DistanceFee+order.WeightFee) * 0.18))
	}
	order.TotalFee = order.BaseFee + order.DistanceFee + order.WeightFee + order.UrgentFee
}

func (a *App) findOrderIndex(id string) int {
	for i := range a.data.Orders {
		if a.data.Orders[i].ID == id {
			return i
		}
	}
	return -1
}

func (a *App) appendAuditLocked(orderID, action, message string) {
	a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
		ID:        newID("log"),
		OrderID:   orderID,
		Action:    action,
		Message:   message,
		CreatedAt: time.Now(),
	})
}

func (a *App) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(a.dataFile), 0755); err != nil {
		return err
	}
	content, err := json.MarshalIndent(a.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.dataFile, content, 0644)
}

func nextBizNo(prefix string) string {
	return fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("20060102-150405"), time.Now().Nanosecond()%10000)
}

func newID(prefix string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return prefix + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func (a *App) handleAttachmentUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "解析上传表单失败")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "未找到上传文件")
		return
	}
	defer file.Close()

	category := AttachmentCategory(r.FormValue("category"))
	if !isValidCategory(category) {
		writeError(w, http.StatusBadRequest, "附件分类无效，可选：damage_proof / signed_receipt / payment_proof / other")
		return
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	fileType := "other"
	if ext == ".pdf" {
		fileType = "pdf"
	} else if ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".gif" || ext == ".webp" || ext == ".bmp" {
		fileType = "image"
	} else {
		writeError(w, http.StatusBadRequest, "仅支持上传图片（jpg/png/gif/webp/bmp）和 PDF 文件")
		return
	}

	h := sha256.New()
	tmpPath := filepath.Join(a.uploadDir, newID("tmp"))
	tmpFile, err := os.Create(tmpPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存临时文件失败")
		return
	}

	size, err := io.Copy(io.MultiWriter(tmpFile, h), file)
	tmpFile.Close()
	if err != nil {
		os.Remove(tmpPath)
		writeError(w, http.StatusInternalServerError, "保存文件失败")
		return
	}

	fileHash := hex.EncodeToString(h.Sum(nil))
	finalName := newID("att") + ext
	finalPath := filepath.Join(a.uploadDir, finalName)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		os.Remove(tmpPath)
		writeError(w, http.StatusInternalServerError, "保存文件失败")
		return
	}

	orderID := strings.TrimSpace(r.FormValue("orderId"))
	settlementID := strings.TrimSpace(r.FormValue("settlementId"))

	a.mu.Lock()
	defer a.mu.Unlock()

	if orderID != "" {
		if a.findOrderIndex(orderID) < 0 {
			os.Remove(finalPath)
			writeError(w, http.StatusBadRequest, "关联的订单不存在")
			return
		}
	}

	if settlementID != "" {
		found := false
		for i := range a.data.Settlements {
			if a.data.Settlements[i].ID == settlementID {
				found = true
				break
			}
		}
		if !found {
			os.Remove(finalPath)
			writeError(w, http.StatusBadRequest, "关联的结算单不存在")
			return
		}
	}

	if category == CategoryPaymentProof {
		targetOrderID := orderID
		if targetOrderID == "" && settlementID != "" {
			for _, s := range a.data.Settlements {
				if s.ID == settlementID {
					targetOrderID = s.OrderID
					break
				}
			}
		}

		if targetOrderID != "" {
			for _, att := range a.data.Attachments {
				if att.DeletedAt == nil && att.Category == CategoryPaymentProof && att.FileHash == fileHash {
					otherOrderID := att.OrderID
					if otherOrderID == "" && att.SettlementID != "" {
						for _, s := range a.data.Settlements {
							if s.ID == att.SettlementID {
								otherOrderID = s.OrderID
								break
							}
						}
					}
					if otherOrderID != "" && otherOrderID != targetOrderID {
						os.Remove(finalPath)
						writeError(w, http.StatusConflict, "该付款凭证已被其他订单关联，同一付款凭证不允许关联多笔不同订单")
						return
					}
				}
			}
		}
	}

	att := Attachment{
		ID:           newID("att"),
		FileName:     header.Filename,
		FilePath:     finalName,
		FileSize:     size,
		FileType:     fileType,
		FileHash:     fileHash,
		Category:     category,
		OrderID:      orderID,
		SettlementID: settlementID,
		CreatedAt:    time.Now(),
	}
	a.data.Attachments = append(a.data.Attachments, att)

	if orderID != "" {
		a.appendAuditLocked(orderID, "attach_upload", fmt.Sprintf("上传附件 %s（%s）", att.FileName, categoryText(att.Category)))
	}

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存附件信息失败")
		return
	}

	writeJSON(w, http.StatusCreated, att)
}

func (a *App) handleAttachmentList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	orderID := r.URL.Query().Get("orderId")
	settlementID := r.URL.Query().Get("settlementId")

	a.mu.Lock()

	var relatedOrderIDs []string
	var relatedSettlementIDs []string

	if settlementID != "" {
		relatedSettlementIDs = append(relatedSettlementIDs, settlementID)
		for _, s := range a.data.Settlements {
			if s.ID == settlementID {
				relatedOrderIDs = append(relatedOrderIDs, s.OrderID)
				break
			}
		}
	}

	if orderID != "" {
		relatedOrderIDs = append(relatedOrderIDs, orderID)
		for _, s := range a.data.Settlements {
			if s.OrderID == orderID {
				relatedSettlementIDs = append(relatedSettlementIDs, s.ID)
			}
		}
	}

	type AttachmentWithSource struct {
		Attachment
		Source string `json:"source"`
	}

	var result []AttachmentWithSource
	seen := make(map[string]bool)

	for _, att := range a.data.Attachments {
		if att.DeletedAt != nil {
			continue
		}
		if seen[att.ID] {
			continue
		}

		sources := []string{}
		for _, oid := range relatedOrderIDs {
			if att.OrderID == oid {
				sources = append(sources, "order")
				break
			}
		}
		for _, sid := range relatedSettlementIDs {
			if att.SettlementID == sid {
				sources = append(sources, "settlement")
				break
			}
		}

		if len(sources) > 0 {
			seen[att.ID] = true
			result = append(result, AttachmentWithSource{
				Attachment: att,
				Source:     strings.Join(sources, ","),
			})
		}
	}
	a.mu.Unlock()

	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	if result == nil {
		result = []AttachmentWithSource{}
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *App) handleAttachmentAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/attachments/"), "/")

	if len(parts) == 2 && parts[1] == "download" {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		a.downloadAttachment(w, r, parts[0])
		return
	}

	if len(parts) == 1 {
		id := parts[0]
		if r.Method == http.MethodGet {
			a.getAttachment(w, id)
			return
		}
		if r.Method == http.MethodDelete {
			a.deleteAttachment(w, id)
			return
		}
	}

	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) getAttachment(w http.ResponseWriter, id string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	for _, att := range a.data.Attachments {
		if att.ID == id {
			writeJSON(w, http.StatusOK, att)
			return
		}
	}
	writeError(w, http.StatusNotFound, "附件不存在")
}

func (a *App) downloadAttachment(w http.ResponseWriter, r *http.Request, id string) {
	a.mu.Lock()
	var att *Attachment
	for i := range a.data.Attachments {
		if a.data.Attachments[i].ID == id {
			att = &a.data.Attachments[i]
			break
		}
	}
	a.mu.Unlock()

	if att == nil || att.DeletedAt != nil {
		writeError(w, http.StatusNotFound, "附件不存在")
		return
	}

	fullPath := filepath.Join(a.uploadDir, att.FilePath)
	f, err := os.Open(fullPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "文件不存在")
		return
	}
	defer f.Close()

	contentType := mime.TypeByExtension(filepath.Ext(att.FileName))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, url.PathEscape(att.FileName)))
	w.Header().Set("Content-Length", strconv.FormatInt(att.FileSize, 10))
	io.Copy(w, f)
}

func (a *App) deleteAttachment(w http.ResponseWriter, id string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := -1
	for i := range a.data.Attachments {
		if a.data.Attachments[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeError(w, http.StatusNotFound, "附件不存在")
		return
	}

	att := &a.data.Attachments[idx]
	if att.DeletedAt != nil {
		writeError(w, http.StatusConflict, "附件已删除")
		return
	}

	now := time.Now()
	att.DeletedAt = &now

	delLog := AttachmentDeletionLog{
		ID:           newID("del"),
		AttachmentID: att.ID,
		FileName:     att.FileName,
		Category:     string(att.Category),
		OrderID:      att.OrderID,
		SettlementID: att.SettlementID,
		DeletedAt:    now,
	}
	a.data.AttachmentDeletions = append(a.data.AttachmentDeletions, delLog)

	if att.OrderID != "" {
		a.appendAuditLocked(att.OrderID, "attach_delete", fmt.Sprintf("删除附件 %s（%s）", att.FileName, categoryText(att.Category)))
	}

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存删除记录失败")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"attachment": att, "deletionLog": delLog})
}

func (a *App) handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	a.mu.Lock()

	type exportRow struct {
		OrderNo          string
		CustomerName     string
		Origin           string
		Destination      string
		TotalFee         int
		Status           string
		PaymentMethod    string
		CreatedAt        string
		SettlementNo     string
		SettlementFee    int
		SettlementStatus string
		DamageCount      int
		ReceiptCount     int
		PaymentCount     int
		OtherCount       int
		AttachSummary    string
	}

	settlementIDToOrderID := make(map[string]string)
	for i := range a.data.Settlements {
		settlementIDToOrderID[a.data.Settlements[i].ID] = a.data.Settlements[i].OrderID
	}

	attachmentCountsByOrder := make(map[string]map[AttachmentCategory]int)
	seenAttachment := make(map[string]bool)
	for _, att := range a.data.Attachments {
		if att.DeletedAt != nil {
			continue
		}

		targetOrderID := ""
		if att.OrderID != "" {
			targetOrderID = att.OrderID
		} else if att.SettlementID != "" {
			if oid, ok := settlementIDToOrderID[att.SettlementID]; ok {
				targetOrderID = oid
			}
		}
		if targetOrderID == "" {
			continue
		}

		key := targetOrderID + "|" + att.ID
		if seenAttachment[key] {
			continue
		}
		seenAttachment[key] = true

		if attachmentCountsByOrder[targetOrderID] == nil {
			attachmentCountsByOrder[targetOrderID] = make(map[AttachmentCategory]int)
		}
		attachmentCountsByOrder[targetOrderID][att.Category]++
	}

	settlementByOrder := make(map[string]*Settlement)
	for i := range a.data.Settlements {
		settlementByOrder[a.data.Settlements[i].OrderID] = &a.data.Settlements[i]
	}

	var rows []exportRow
	for _, order := range a.data.Orders {
		row := exportRow{
			OrderNo:       order.OrderNo,
			CustomerName:  order.CustomerName,
			Origin:        order.Origin,
			Destination:   order.Destination,
			TotalFee:      order.TotalFee,
			Status:        string(order.Status),
			PaymentMethod: order.PaymentMethod,
			CreatedAt:     order.CreatedAt.Format("2006-01-02 15:04:05"),
		}

		if s, ok := settlementByOrder[order.ID]; ok {
			row.SettlementNo = s.SettlementNo
			row.SettlementFee = s.ReceivableFee
			row.SettlementStatus = s.Status
		}

		counts := attachmentCountsByOrder[order.ID]
		row.DamageCount = counts[CategoryDamageProof]
		row.ReceiptCount = counts[CategorySignedReceipt]
		row.PaymentCount = counts[CategoryPaymentProof]
		row.OtherCount = counts[CategoryOther]

		total := row.DamageCount + row.ReceiptCount + row.PaymentCount + row.OtherCount
		if total > 0 {
			var parts []string
			if row.DamageCount > 0 {
				parts = append(parts, fmt.Sprintf("货损凭证×%d", row.DamageCount))
			}
			if row.ReceiptCount > 0 {
				parts = append(parts, fmt.Sprintf("签收回单×%d", row.ReceiptCount))
			}
			if row.PaymentCount > 0 {
				parts = append(parts, fmt.Sprintf("付款凭证×%d", row.PaymentCount))
			}
			if row.OtherCount > 0 {
				parts = append(parts, fmt.Sprintf("其他×%d", row.OtherCount))
			}
			row.AttachSummary = strings.Join(parts, "、")
		} else {
			row.AttachSummary = "无"
		}

		rows = append(rows, row)
	}
	a.mu.Unlock()

	w.Header().Set("Content-Type", "application/vnd.ms-excel; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="reconciliation_%s.xls"`, time.Now().Format("20060102_150405")))

	esc := func(s string) string {
		s = strings.ReplaceAll(s, "&", "&amp;")
		s = strings.ReplaceAll(s, "<", "&lt;")
		s = strings.ReplaceAll(s, ">", "&gt;")
		s = strings.ReplaceAll(s, "\"", "&quot;")
		return s
	}

	var sb strings.Builder
	sb.WriteString("<html xmlns:o=\"urn:schemas-microsoft-com:office:office\" xmlns:x=\"urn:schemas-microsoft-com:office:excel\" xmlns=\"http://www.w3.org/TR/REC-html40\">\n")
	sb.WriteString("<head>\n<meta charset=\"UTF-8\">\n")
	sb.WriteString("<!--[if gte mso 9]><xml>\n<x:ExcelWorkbook><x:ExcelWorksheets><x:ExcelWorksheet><x:Name>对账单</x:Name>\n")
	sb.WriteString("<x:WorksheetOptions><x:DisplayGridlines/></x:WorksheetOptions></x:ExcelWorksheet></x:ExcelWorksheets></x:ExcelWorkbook>\n")
	sb.WriteString("</xml><![endif]-->\n</head>\n<body>\n<table border=\"1\">\n")

	headers := []string{"订单号", "客户名称", "起点", "终点", "应收金额(分)", "订单状态", "收款方式", "创建时间", "结算单号", "结算金额(分)", "结算状态", "货损凭证数", "签收回单数", "付款凭证数", "其他附件数", "附件说明"}
	sb.WriteString("<tr style=\"font-weight:bold;background:#f0f0f0;\">\n")
	for _, h := range headers {
		sb.WriteString("<td>" + esc(h) + "</td>")
	}
	sb.WriteString("</tr>\n")

	for _, row := range rows {
		cells := []string{
			row.OrderNo,
			row.CustomerName,
			row.Origin,
			row.Destination,
			strconv.Itoa(row.TotalFee),
			stateTextCN(row.Status),
			row.PaymentMethod,
			row.CreatedAt,
			row.SettlementNo,
			strconv.Itoa(row.SettlementFee),
			settlementStatusCN(row.SettlementStatus),
			strconv.Itoa(row.DamageCount),
			strconv.Itoa(row.ReceiptCount),
			strconv.Itoa(row.PaymentCount),
			strconv.Itoa(row.OtherCount),
			row.AttachSummary,
		}
		sb.WriteString("<tr>\n")
		for _, c := range cells {
			sb.WriteString("<td>" + esc(c) + "</td>")
		}
		sb.WriteString("</tr>\n")
	}

	sb.WriteString("</table>\n</body>\n</html>")

	io.WriteString(w, sb.String())
}

func stateTextCN(status string) string {
	switch status {
	case "draft":
		return "待结算"
	case "settled":
		return "待收款"
	case "paid":
		return "已收款"
	case "cancelled":
		return "已取消"
	default:
		return status
	}
}

func settlementStatusCN(status string) string {
	switch status {
	case "unpaid":
		return "待收款"
	case "paid":
		return "已收款"
	default:
		return status
	}
}

func isValidCategory(c AttachmentCategory) bool {
	switch c {
	case CategoryDamageProof, CategorySignedReceipt, CategoryPaymentProof, CategoryOther:
		return true
	default:
		return false
	}
}

func categoryText(c AttachmentCategory) string {
	switch c {
	case CategoryDamageProof:
		return "货损凭证"
	case CategorySignedReceipt:
		return "签收回单"
	case CategoryPaymentProof:
		return "付款凭证"
	case CategoryOther:
		return "其他"
	default:
		return string(c)
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
