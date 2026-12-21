package dashboard

import (
	"os"
)

type config struct {
	Name, LANHost, TailscaleHost, HistoryPath    string
	CFAccount, CFTunnel, CFToken, CloudflaredURL string
	NUTAddress, NUTUPS                           string
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func loadConfig() config {
	return config{
		HistoryPath: env("HISTORY_PATH", "/data/history.db"),
		Name:        env("DASHBOARD_NAME", "Lavender"), LANHost: os.Getenv("LAN_HOST"), TailscaleHost: os.Getenv("TAILSCALE_HOST"),
		CFAccount: os.Getenv("CLOUDFLARE_ACCOUNT_ID"), CFTunnel: os.Getenv("CLOUDFLARE_TUNNEL_ID"), CFToken: os.Getenv("CLOUDFLARE_API_TOKEN"), CloudflaredURL: os.Getenv("CLOUDFLARED_URL"),
		NUTAddress: os.Getenv("NUT_ADDRESS"), NUTUPS: os.Getenv("NUT_UPS"),
	}
}
