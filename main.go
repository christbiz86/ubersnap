package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/gorilla/mux"
	_ "github.com/lib/pq"
)

type Coupon struct {
	Name           string   `json:"name"`
	Amount         int      `json:"amount"`
	RemainingAmount int     `json:"remaining_amount"`
	ClaimedBy      []string `json:"claimed_by"`
}

type CreateCouponRequest struct {
	Name   string `json:"name"`
	Amount int    `json:"amount"`
}

type ClaimCouponRequest struct {
	UserID     string `json:"user_id"`
	CouponName string `json:"coupon_name"`
}

type App struct {
	DB *DB
}

func main() {
	dbHost := getEnv("DB_HOST", "localhost")
	dbPort := getEnv("DB_PORT", "5432")
	dbUser := getEnv("DB_USER", "postgres")
	dbPassword := getEnv("DB_PASSWORD", "postgres")
	dbName := getEnv("DB_NAME", "flashsale")

	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		dbHost, dbPort, dbUser, dbPassword, dbName)

	db, err := NewDB(dsn)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	if err := db.InitSchema(); err != nil {
		log.Fatalf("Failed to initialize database schema: %v", err)
	}

	app := &App{DB: db}

	r := mux.NewRouter()
	api := r.PathPrefix("/api").Subrouter()
	
	api.HandleFunc("/coupons", app.CreateCoupon).Methods("POST")
	api.HandleFunc("/coupons/claim", app.ClaimCoupon).Methods("POST")
	api.HandleFunc("/coupons/{name}", app.GetCoupon).Methods("GET")

	r.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}).Methods("GET")

	port := getEnv("PORT", "8080")
	log.Printf("Server starting on port %s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func (app *App) CreateCoupon(w http.ResponseWriter, r *http.Request) {
	var req CreateCouponRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Name == "" || req.Amount <= 0 {
		http.Error(w, "Invalid coupon data: name and amount (positive) are required", http.StatusBadRequest)
		return
	}

	if err := app.DB.CreateCoupon(req.Name, req.Amount); err != nil {
		if err.Error() == "coupon already exists" {
			http.Error(w, "Coupon already exists", http.StatusConflict)
			return
		}
		http.Error(w, fmt.Sprintf("Failed to create coupon: %v", err), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": "Coupon created successfully"})
}

func (app *App) ClaimCoupon(w http.ResponseWriter, r *http.Request) {
	var req ClaimCouponRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.UserID == "" || req.CouponName == "" {
		http.Error(w, "user_id and coupon_name are required", http.StatusBadRequest)
		return
	}

	err := app.DB.ClaimCoupon(req.UserID, req.CouponName)
	if err != nil {
		if err.Error() == "already claimed" {
			http.Error(w, "User has already claimed this coupon", http.StatusConflict)
			return
		}
		if err.Error() == "no stock" {
			http.Error(w, "Coupon is out of stock", http.StatusBadRequest)
			return
		}
		if err.Error() == "coupon not found" {
			http.Error(w, "Coupon not found", http.StatusNotFound)
			return
		}
		http.Error(w, fmt.Sprintf("Failed to claim coupon: %v", err), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "Coupon claimed successfully"})
}

func (app *App) GetCoupon(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	couponName := vars["name"]

	coupon, err := app.DB.GetCoupon(couponName)
	if err != nil {
		if err.Error() == "coupon not found" {
			http.Error(w, "Coupon not found", http.StatusNotFound)
			return
		}
		http.Error(w, fmt.Sprintf("Failed to get coupon: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(coupon)
}

