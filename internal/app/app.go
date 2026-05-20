package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/martketplace-vkr/mock-payment-provider/config"
	qrcode "github.com/skip2/go-qrcode"
)

type confirmRequest struct {
	ProviderName string `json:"provider_name"`
	Amount       string `json:"amount"`
	CurrencyCode int64  `json:"currency_code"`
}

type webhookPayload struct {
	ExternalID     string `json:"external_id"`
	ProviderName   string `json:"provider_name"`
	Status         string `json:"status"`
	Amount         string `json:"amount"`
	CurrencyCode   int64  `json:"currency_code"`
	WebhookEventID string `json:"webhook_event_id"`
	OccurredAt     string `json:"occurred_at"`
}

func Run(ctx context.Context, cfg *config.Config) error {
	mux := http.NewServeMux()
	client := &http.Client{Timeout: 5 * time.Second}

	mux.HandleFunc("/health_check", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/pay/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/pay/")
		externalID := strings.TrimSuffix(path, "/qr.png")
		externalID = strings.Trim(externalID, "/")
		if externalID == "" {
			http.NotFound(w, r)
			return
		}

		if strings.HasSuffix(r.URL.Path, "/qr.png") {
			writeQR(w, "mockpay://top-up/"+externalID)
			return
		}

		writePaymentPage(w, r, cfg, externalID)
	})
	mux.HandleFunc("/admin/top-ups/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/confirm") {
			http.NotFound(w, r)
			return
		}

		externalID := strings.TrimPrefix(r.URL.Path, "/admin/top-ups/")
		externalID = strings.TrimSuffix(externalID, "/confirm")
		externalID = strings.Trim(externalID, "/")
		if externalID == "" {
			http.Error(w, "external_id is required", http.StatusBadRequest)
			return
		}

		var req confirmRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(req.ProviderName) == "" || strings.TrimSpace(req.Amount) == "" || req.CurrencyCode == 0 {
			http.Error(w, "provider_name, amount and currency_code are required", http.StatusBadRequest)
			return
		}

		payload := webhookPayload{
			ExternalID:     externalID,
			ProviderName:   strings.TrimSpace(req.ProviderName),
			Status:         "confirmed",
			Amount:         strings.TrimSpace(req.Amount),
			CurrencyCode:   req.CurrencyCode,
			WebhookEventID: fmt.Sprintf("mock-%s-%d", externalID, time.Now().UnixNano()),
			OccurredAt:     time.Now().UTC().Format(time.RFC3339),
		}
		body, err := json.Marshal(payload)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		webhookReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.GatewayWebhookURL, bytes.NewReader(body))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		webhookReq.Header.Set("Content-Type", "application/json")
		webhookReq.Header.Set("X-Mock-Pay-Signature", sign(body, cfg.WebhookSecret))

		resp, err := client.Do(webhookReq)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			http.Error(w, "gateway webhook failed", http.StatusBadGateway)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "confirmed", "external_id": externalID})
	})

	server := &http.Server{Addr: cfg.HTTP.Host, Handler: mux}
	return server.ListenAndServe()
}

func sign(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func writePaymentPage(w http.ResponseWriter, r *http.Request, cfg *config.Config, externalID string) {
	amount := strings.TrimSpace(r.URL.Query().Get("amount"))
	if amount == "" {
		amount = "0.00"
	}
	method := strings.TrimSpace(r.URL.Query().Get("method"))
	if method == "" {
		method = "sbp"
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = paymentTemplate.Execute(w, map[string]string{
		"ExternalID": externalID,
		"Amount":     amount,
		"Method":     strings.ToUpper(method),
		"ReturnURL":  cfg.StoreReturnURL,
		"QRURL":      "/pay/" + externalID + "/qr.png",
	})
}

func writeQR(w http.ResponseWriter, value string) {
	pngBytes, err := qrcode.Encode(value, qrcode.Medium, 220)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(pngBytes)
}

var paymentTemplate = template.Must(template.New("payment").Parse(`<!doctype html>
<html lang="ru">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>MockPay</title>
  <style>
    *{box-sizing:border-box}body{margin:0;min-height:100vh;background:#f7f7f7;font-family:Arial,sans-serif;color:#111;display:grid;place-items:center}.receipt{width:min(384px,calc(100vw - 32px));background:#fff;box-shadow:0 0 16px #0002}.receipt-main{padding:48px 22px 40px;display:grid;gap:28px}.qr{width:154px;height:154px;margin:0 auto}.amount-row{display:flex;justify-content:space-between;gap:16px;background:#f7f7f7;border-radius:6px;padding:24px;font-weight:700}.hint{color:#666;line-height:1.45;padding:0 24px}.receipt-footer{border-top:1px solid #ddd;padding:40px 44px;display:flex;align-items:center;justify-content:space-between;position:relative}.receipt-footer:before{content:"";position:absolute;top:-10px;left:45px;width:20px;height:20px;border:1px solid #ddd;border-left:0;border-top:0;background:#fff;transform:rotate(45deg)}.help{font-size:13px;font-weight:700}.return{border:0;border-radius:5px;background:#f0f0f0;color:#777;padding:13px 24px;text-decoration:none}.brand{font-weight:800}.method{color:#666;font-size:12px;margin-top:4px}
  </style>
</head>
<body>
  <main class="receipt">
    <section class="receipt-main">
      <img class="qr" src="{{.QRURL}}" alt="QR-код оплаты">
      <div class="amount-row"><span>FUNPAY.COM<div class="method">{{.Method}}</div></span><span>{{.Amount}} р.</span></div>
      <p class="hint">Запустите мобильное приложение вашего банка, отсканируйте QR-код и подтвердите платёж.</p>
    </section>
    <footer class="receipt-footer">
      <div class="help"><span class="brand">●</span> Всегда<br>поможем!</div>
      <a class="return" href="{{.ReturnURL}}">В магазин</a>
    </footer>
  </main>
</body>
</html>`))
