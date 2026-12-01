package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"pmo-backend/internal/config"
	"pmo-backend/internal/crypto"
	"pmo-backend/internal/model"
	"pmo-backend/internal/repository"
)

func setupLoanStockTestEnv(t *testing.T) (*gin.Engine, *OrgHandler, *LoanHandler, *repository.OrgRepository, *repository.LoanRepository, model.User, model.User, model.Organization) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gagal membuka sqlite in-memory: %v", err)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Organization{},
		&model.OrganizationMember{},
		&model.Equipment{},
		&model.Loan{},
	); err != nil {
		t.Fatalf("gagal automigrate: %v", err)
	}

	cfg := &config.Config{
		CryptoKeyAES:    "12345678901234567890123456789012",
		CryptoKeyDES:    "12345678",
		CryptoKeyRC4:    "1234567890123456",
		CryptoMasterKey: "master_kek_32_byte_untuk_testing",
		StoragePath:     t.TempDir(),
	}

	orgRepo := repository.NewOrgRepository(db)
	loanRepo := repository.NewLoanRepository(db)
	cryptoSvc := crypto.NewCryptoService()

	orgHandler := NewOrgHandler(orgRepo, cryptoSvc, cfg)
	loanHandler := NewLoanHandler(loanRepo, orgRepo, cryptoSvc, cfg)

	admin := model.User{Username: "admin_stok@its.ac.id", Password: "x", Role: "admin"}
	borrower := model.User{Username: "peminjam_stok@its.ac.id", Password: "x", Role: "user"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("gagal membuat admin: %v", err)
	}
	if err := db.Create(&borrower).Error; err != nil {
		t.Fatalf("gagal membuat borrower: %v", err)
	}

	org := model.Organization{Name: "Lab Stok", RedeemCode: "STOK01", OwnerID: admin.ID}
	if err := db.Create(&org).Error; err != nil {
		t.Fatalf("gagal membuat org: %v", err)
	}
	member := model.OrganizationMember{
		UserID:         borrower.ID,
		OrganizationID: org.ID,
		Fullname:       "Peminjam Stok",
		Status:         "APPROVED",
	}
	if err := db.Create(&member).Error; err != nil {
		t.Fatalf("gagal membuat member: %v", err)
	}

	r := gin.New()
	withRole := func(uid uint, role string, h gin.HandlerFunc) gin.HandlerFunc {
		return func(c *gin.Context) {
			c.Set("user_id", uid)
			c.Set("role", role)
			h(c)
		}
	}

	r.POST("/admin/org/equipments", withRole(admin.ID, "admin", orgHandler.AddEquipment))
	r.PATCH("/admin/org/equipments/:id", withRole(admin.ID, "admin", orgHandler.UpdateEquipment))
	r.DELETE("/admin/org/equipments/:id", withRole(admin.ID, "admin", orgHandler.DeleteEquipment))
	r.GET("/equipments", withRole(borrower.ID, "user", orgHandler.GetEquipments))
	r.POST("/loans", withRole(borrower.ID, "user", loanHandler.CreateLoan))
	r.PATCH("/admin/org/loans/:id/approve", withRole(admin.ID, "admin", loanHandler.ApproveLoan))
	r.POST("/loans/:id/return-request", withRole(borrower.ID, "user", loanHandler.RequestReturn))
	r.POST("/admin/org/loans/:id/return-confirm", withRole(admin.ID, "admin", loanHandler.ConfirmReturn))

	return r, orgHandler, loanHandler, orgRepo, loanRepo, admin, borrower, org
}

func addTestEquipment(t *testing.T, r *gin.Engine, code, name string, qty int) model.Equipment {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{
		"code":     code,
		"name":     name,
		"quantity": qty,
	})
	req := httptest.NewRequest(http.MethodPost, "/admin/org/equipments", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("AddEquipment gagal: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Equipment model.Equipment `json:"equipment"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return resp.Equipment
}

func createTestLoan(t *testing.T, r *gin.Engine, eqID uint, qty int) model.Loan {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	_ = writer.WriteField("equipment_id", fmt.Sprintf("%d", eqID))
	_ = writer.WriteField("quantity", fmt.Sprintf("%d", qty))
	_ = writer.WriteField("purpose", "Praktikum")
	_ = writer.WriteField("start_date", time.Now().Format("2006-01-02"))
	_ = writer.WriteField("due_date", time.Now().AddDate(0, 0, 2).Format("2006-01-02"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/loans", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("CreateLoan gagal: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Loan model.Loan `json:"loan"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return resp.Loan
}

func TestLoanReturnStock_BaikNormalAndNormalization(t *testing.T) {
	r, _, _, orgRepo, _, _, _, _ := setupLoanStockTestEnv(t)
	eq := addTestEquipment(t, r, "OSC-01", "Oscilloscope", 5)

	// 1. CreateLoan qty 2 -> stok tetap 5/5
	loan := createTestLoan(t, r, eq.ID, 2)
	gotEq, _ := orgRepo.GetEquipmentByID(eq.ID)
	if gotEq.AvailableQuantity != 5 || gotEq.TotalQuantity != 5 {
		t.Fatalf("stok setelah CreateLoan harus 5/5, dapat %d/%d", gotEq.AvailableQuantity, gotEq.TotalQuantity)
	}

	// 2. Approve -> stok 3/5
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/admin/org/loans/%d/approve", loan.ID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ApproveLoan gagal: %d %s", w.Code, w.Body.String())
	}
	gotEq, _ = orgRepo.GetEquipmentByID(eq.ID)
	if gotEq.AvailableQuantity != 3 || gotEq.TotalQuantity != 5 {
		t.Fatalf("stok setelah Approve harus 3/5, dapat %d/%d", gotEq.AvailableQuantity, gotEq.TotalQuantity)
	}

	// 3. RequestReturn -> stok tetap 3/5
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/loans/%d/return-request", loan.ID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("RequestReturn gagal: %d %s", w.Code, w.Body.String())
	}
	gotEq, _ = orgRepo.GetEquipmentByID(eq.ID)
	if gotEq.AvailableQuantity != 3 {
		t.Fatalf("stok setelah RequestReturn harus tetap 3, dapat %d", gotEq.AvailableQuantity)
	}

	// 4. ConfirmReturn dengan normalisasi " baik " -> stok kembali 5/5 & status AVAILABLE
	confirmBody, _ := json.Marshal(map[string]string{
		"condition": " baik ",
		"notes":     "kembali mulus",
	})
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/admin/org/loans/%d/return-confirm", loan.ID), bytes.NewReader(confirmBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("ConfirmReturn gagal: %d %s", w.Code, w.Body.String())
	}
	var confirmResp struct {
		Equipment model.Equipment `json:"equipment"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &confirmResp)
	if confirmResp.Equipment.AvailableQuantity != 5 || confirmResp.Equipment.TotalQuantity != 5 || confirmResp.Equipment.Status != "AVAILABLE" {
		t.Fatalf("response equipment harus 5/5 AVAILABLE, dapat %+v", confirmResp.Equipment)
	}

	// 5. Double ConfirmReturn ditolak 400 dan stok tidak bertambah ganda
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/admin/org/loans/%d/return-confirm", loan.ID), bytes.NewReader(confirmBody)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 untuk double ConfirmReturn, got %d", w.Code)
	}
	gotEq, _ = orgRepo.GetEquipmentByID(eq.ID)
	if gotEq.AvailableQuantity != 5 {
		t.Fatalf("stok tidak boleh bertambah ganda, dapat %d", gotEq.AvailableQuantity)
	}
}

func TestLoanReturnStock_RusakHilangAndEditDelete(t *testing.T) {
	r, _, _, orgRepo, _, _, _, _ := setupLoanStockTestEnv(t)
	eq := addTestEquipment(t, r, "PRJ-01", "Projector", 5)

	loan := createTestLoan(t, r, eq.ID, 2)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/admin/org/loans/%d/approve", loan.ID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ApproveLoan gagal: %d", w.Code)
	}

	// ConfirmReturn RUSAK -> total_quantity berkurang menjadi 3, available_quantity = 3 (3/3)
	confirmBody, _ := json.Marshal(map[string]string{"condition": "RUSAK", "notes": "lensa pecah"})
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/admin/org/loans/%d/return-confirm", loan.ID), bytes.NewReader(confirmBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("ConfirmReturn RUSAK gagal: %d %s", w.Code, w.Body.String())
	}

	gotEq, _ := orgRepo.GetEquipmentByID(eq.ID)
	if gotEq.AvailableQuantity != 3 || gotEq.TotalQuantity != 3 || gotEq.Status != "AVAILABLE" {
		t.Fatalf("expected stok 3/3 AVAILABLE setelah RUSAK, dapat %d/%d (%s)", gotEq.AvailableQuantity, gotEq.TotalQuantity, gotEq.Status)
	}

	// Edit stok menjadi 2 dan Delete harus diizinkan karena tidak ada pinjaman aktif/hantu
	patchBody, _ := json.Marshal(map[string]int{"total_quantity": 2})
	pReq := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/admin/org/equipments/%d", eq.ID), bytes.NewReader(patchBody))
	pReq.Header.Set("Content-Type", "application/json")
	pw := httptest.NewRecorder()
	r.ServeHTTP(pw, pReq)
	if pw.Code != http.StatusOK {
		t.Fatalf("PATCH stok setelah RUSAK gagal: %d %s", pw.Code, pw.Body.String())
	}

	dw := httptest.NewRecorder()
	r.ServeHTTP(dw, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/admin/org/equipments/%d", eq.ID), nil))
	if dw.Code != http.StatusOK {
		t.Fatalf("DELETE barang setelah RUSAK gagal: %d %s", dw.Code, dw.Body.String())
	}
}

func TestLoanReturnStock_OutOfStockThenAvailableAndInvalidRequestReturn(t *testing.T) {
	r, _, _, orgRepo, _, _, _, _ := setupLoanStockTestEnv(t)
	eq := addTestEquipment(t, r, "CAM-01", "Kamera", 2)

	// Pinjam seluruh stok (2/2)
	loan := createTestLoan(t, r, eq.ID, 2)

	// RequestReturn saat masih PENDING harus ditolak 400
	rw := httptest.NewRecorder()
	r.ServeHTTP(rw, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/loans/%d/return-request", loan.ID), nil))
	if rw.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 untuk RequestReturn pada status PENDING, got %d", rw.Code)
	}

	// Approve -> stok 0/2 BORROWED
	aw := httptest.NewRecorder()
	r.ServeHTTP(aw, httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/admin/org/loans/%d/approve", loan.ID), nil))
	if aw.Code != http.StatusOK {
		t.Fatalf("ApproveLoan gagal: %d", aw.Code)
	}
	gotEq, _ := orgRepo.GetEquipmentByID(eq.ID)
	if gotEq.AvailableQuantity != 0 || gotEq.Status != "BORROWED" {
		t.Fatalf("expected 0 BORROWED, got %d %s", gotEq.AvailableQuantity, gotEq.Status)
	}

	// ConfirmReturn BAIK -> kembali 2/2 AVAILABLE
	confirmBody, _ := json.Marshal(map[string]string{"condition": "BAIK"})
	cw := httptest.NewRecorder()
	creq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/admin/org/loans/%d/return-confirm", loan.ID), bytes.NewReader(confirmBody))
	creq.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(cw, creq)
	if cw.Code != http.StatusOK {
		t.Fatalf("ConfirmReturn gagal: %d %s", cw.Code, cw.Body.String())
	}
	gotEq, _ = orgRepo.GetEquipmentByID(eq.ID)
	if gotEq.AvailableQuantity != 2 || gotEq.Status != "AVAILABLE" {
		t.Fatalf("expected 2 AVAILABLE, got %d %s", gotEq.AvailableQuantity, gotEq.Status)
	}

	// Pinjam lagi 1 unit harus berhasil
	_ = createTestLoan(t, r, eq.ID, 1)
}
