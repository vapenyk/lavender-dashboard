package dashboard

import (
	"os"
)

type config struct {
	ArcaneURL, ArcaneKey, AgentID, Name, LANHost, TailscaleHost string
	CFAccount, CFTunnel, CFToken, CloudflaredURL                string
	NUTAddress, NUTUPS                                          string
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func loadConfig() config {
	return config{
		ArcaneURL: env("ARCANE_URL", "http://host.docker.internal:3552"), ArcaneKey: os.Getenv("ARCANE_API_KEY"), AgentID: os.Getenv("ARCANE_AGENT_ID"),
		Name: env("DASHBOARD_NAME", "Lavender"), LANHost: env("LAN_HOST", "lavender.local"), TailscaleHost: os.Getenv("TAILSCALE_HOST"),
		CFAccount: os.Getenv("CLOUDFLARE_ACCOUNT_ID"), CFTunnel: os.Getenv("CLOUDFLARE_TUNNEL_ID"), CFToken: os.Getenv("CLOUDFLARE_API_TOKEN"), CloudflaredURL: os.Getenv("CLOUDFLARED_URL"),
		NUTAddress: os.Getenv("NUT_ADDRESS"), NUTUPS: os.Getenv("NUT_UPS"),
	}
}
