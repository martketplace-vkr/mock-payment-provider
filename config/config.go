package config

type Config struct {
	HTTP              HTTPConfig `validate:"required"`
	GatewayWebhookURL string     `validate:"required" default:"http://gateway:8000/api/v1/balance/webhooks/mock-provider"`
	StoreReturnURL    string     `validate:"required" default:"http://127.0.0.1:5173/wallet/rub"`
	WebhookSecret     string     `validate:"required" default:"dev-mock-provider-secret"`
}

type HTTPConfig struct {
	Host string `validate:"required" default:"0.0.0.0:8010"`
}
